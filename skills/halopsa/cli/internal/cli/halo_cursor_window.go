// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"halopsa-pp-cli/internal/client"
	"halopsa-pp-cli/internal/store"
)

// The cursor references the exact storage keys covered in its result window.
// SQLite keeps one delta per page so saving page N never rewrites its prefix.
type haloCursorWindow struct {
	StartedAt      time.Time         `json:"started_at"`
	ExplicitSince  bool              `json:"explicit_since,omitempty"`
	LegacyRows     bool              `json:"legacy_rows,omitempty"`
	UnfilteredFull bool              `json:"unfiltered_full,omitempty"`
	Token          string            `json:"token"`
	Since          string            `json:"since"`
	Walk           string            `json:"walk"`
	Pages          int               `json:"pages"`
	Count          int               `json:"count"`
	Expected       int               `json:"expected"`
	Declared       int               `json:"declared"`
	Overlap        bool              `json:"overlap,omitempty"`
	Rows           int               `json:"rows,omitempty"`       // rows read, repeats included: the position in the list
	LastTotal      int               `json:"last_total,omitempty"` // the size of the list on the last page read
	Dropped        bool              `json:"dropped,omitempty"`    // the list shrank during this walk
	Moved          bool              `json:"moved,omitempty"`      // new rows at the top do not explain every repeat
	pageStart      int               // distinct rows before the current page
	position       int               // the list position of the next row observed
	distinct       map[[2]string]int // in the order they were read, from 0
	pending        map[string][]string
}

// Version only this query. A successful start-only request in 0.2.30
// could cover just a week. A new scope discards that watermark atomically
// with saving the first bounded retry, without changing cached rows.
const haloEventDateScope = "\nquery:timesheet-event-both-dates"

// The hostname is DNS case-insensitive. Path segments and opaque tenant IDs
// remain case-sensitive. Store a digest of the resolved route to avoid
// persisting a private base URL and to distinguish two literal base URLs.
func haloRequestScope(resource string, params *syncUserParams, c any) string {
	vars := syncClientTemplateVars(c)
	endpoint := ""
	if source, ok := c.(interface{ RequestBaseURL() string }); ok {
		path, _ := syncResourcePath(resource)
		template := source.RequestBaseURL() + path
		resolved := client.ResolvedBaseURL(template, vars)
		if u, err := url.Parse(resolved); err == nil && u.Host != "" && !strings.ContainsAny(resolved, "{}") {
			if !strings.Contains(u.Hostname(), ":") {
				u.Host = strings.ToLower(u.Host)
			}
			if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
				u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
			}
			u.Fragment = ""
			resolved = u.String()
			vars = maps.Clone(vars)
			for name, value := range vars {
				if value != "" && strings.Contains(template, "{"+name+"}") {
					vars[name] = "{" + name + "}" // The digest captures its actual position and value.
				}
			}
		}
		endpoint = fmt.Sprintf("endpoint:%x\n", sha256.Sum256([]byte(resolved)))
	}
	scope := endpoint + syncCheckpointScope(resource, false, params, vars, syncActivePathContext())
	if resource == "timesheet-event" {
		scope += haloEventDateScope
	}
	return scope
}

// A legacy scope contains no effective route. Even different raw tenant
// strings can have named the same DNS host or been unused by a base override.
func legacyHaloScope(state store.HaloSyncState, selected string) bool {
	if !state.Exists || (state.Cursor == "" && state.Watermark.IsZero() && state.Count == 0 && !state.Complete) {
		return false
	}
	if strings.HasPrefix(selected, "endpoint:") && !strings.HasPrefix(state.Scope, "endpoint:") {
		return true
	}
	for line := range strings.SplitSeq(state.Scope, "\n") {
		if strings.HasPrefix(line, "query:") {
			return false
		}
	}
	return true
}

// Conflicting opaque tenant IDs at one recorded endpoint cannot establish
// whether it is safe to resume the old tenant or start a wider walk.
func haloAmbiguousTenant(previous, selected string) bool {
	if previous == selected {
		return false
	}
	prevEndpoint, prevScope, ok := strings.Cut(previous, "\n")
	endpoint, scope, _ := strings.Cut(selected, "\n")
	if !ok || !strings.HasPrefix(endpoint, "endpoint:") || prevEndpoint != endpoint {
		return false
	}
	tenantLines := func(s string) []string {
		var result []string
		for line := range strings.SplitSeq(s, "\n") {
			if !strings.HasPrefix(line, "query:") {
				result = append(result, line)
			}
		}
		return result
	}
	return !slices.Equal(tenantLines(prevScope), tenantLines(scope))
}

type haloLegacyScopeError struct {
	resource, sinceParam, savedDate string
	ambiguousTenant                 bool
}

func newHaloLegacyScopeError(resource, sinceParam string, state store.HaloSyncState) *haloLegacyScopeError {
	e := &haloLegacyScopeError{resource: resource, sinceParam: sinceParam}
	if window, ok := readHaloCursor(state.Cursor); ok && sinceParam != "" {
		for _, layout := range []string{time.RFC3339, time.DateOnly} {
			if _, err := time.Parse(layout, window.Since); err == nil {
				e.savedDate = window.Since
				break
			}
		}
	}
	return e
}

func (e *haloLegacyScopeError) Error() string {
	return e.recovery(nil, "")
}

var haloSafeCommandArg = regexp.MustCompile(`^[a-zA-Z0-9_./:+-][a-zA-Z0-9_./:=@+-]*$`)

var haloPowerShellQuotes = strings.NewReplacer("'", "''", "‘", "'‘", "’", "'’", "‚", "'‚", "‛", "'‛")

func (e *haloLegacyScopeError) recovery(flags *rootFlags, db string) string {
	args := []string{"halopsa-cli", "sync", "--resources", e.resource}
	if e.savedDate != "" {
		args = append(args, "--param", e.sinceParam+"="+e.savedDate)
	} else {
		args = append(args, "--full")
	}
	if db != "" {
		args = append(args, "--db", db)
	}
	if flags != nil {
		for _, option := range [][2]string{
			{"--home", flags.homePath},
			{"--config", flags.configPath},
			{"--profile", flags.runProfileName},
			{"--client-profile", flags.clientProfileName},
			{"--ca-cert", flags.caCert},
			{"--tls-server-name", flags.tlsServerName},
		} {
			if option[1] != "" {
				args = append(args, option[0], option[1])
			}
		}
	}
	shArgs, psArgs := slices.Clone(args), slices.Clone(args)
	for i, arg := range args {
		if haloSafeCommandArg.MatchString(arg) {
			continue
		}
		shArgs[i] = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		// PowerShell recognizes typographic single quotes as delimiters too.
		psArgs[i] = "'" + haloPowerShellQuotes.Replace(arg) + "'"
	}
	choice := "run sync with the intended filters"
	if e.savedDate != "" {
		choice += " to use the saved start, or replace the date parameter with --full to select all dates"
	} else if e.sinceParam != "" {
		choice += ", or replace --full with --since to select a date window"
	}
	reason := "the older checkpoint did not identify its endpoint and result filters"
	if e.ambiguousTenant {
		reason = "the stored tenant ID changed at the same endpoint"
	}
	message := e.resource + ": " + reason + "; " + choice
	sh := strings.Join(shArgs, " ")
	ps := strings.Join(psArgs, " ")
	if sh == ps {
		return message + "\n" + sh
	}
	return message + "\nPOSIX shell:\n" + sh + "\nPowerShell:\n" + ps
}

func (window *haloCursorWindow) observe(resource string, ids []string) {
	for _, id := range ids {
		key := [2]string{resource, id}
		window.checkPlace(key)
		if _, ok := window.distinct[key]; !ok {
			window.distinct[key] = len(window.distinct)
			window.pending[resource] = append(window.pending[resource], id)
		}
	}
}

func (window *haloCursorWindow) restore(db *store.Store, resource string) error {
	if window.Token == "" {
		return nil
	}
	err := db.ReadHaloSyncCoverage(resource, window.Walk, window.Pages, func(raw []byte) error {
		var keys map[string][]string
		if err := json.Unmarshal(raw, &keys); err != nil {
			return err
		}
		for resource, ids := range keys {
			for _, id := range ids {
				window.distinct[[2]string{resource, id}] = len(window.distinct)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(window.distinct) != window.Count {
		return fmt.Errorf("%s checkpoint covers %d distinct records, expected %d", resource, len(window.distinct), window.Count)
	}
	return nil
}

func (window *haloCursorWindow) observeDeclaredCount(data json.RawMessage) {
	n := declaredTotalCount(data)
	if window.Declared == -1 {
		window.Declared = n
	} else if window.Declared != n {
		window.Declared = 0
	}
}

func (window *haloCursorWindow) reachedDeclaredCount() bool {
	return window.Declared > 0 && len(window.distinct) >= window.Declared
}

func (window haloCursorWindow) checkpoint(token string) string {
	// An empty API token is the beginning of an active walk. The empty
	// database cursor is reserved for a finished or explicitly cleared walk.
	window.Token = token
	raw, _ := json.Marshal(window)
	return string(raw)
}

func (window *haloCursorWindow) savePage(db *store.Store, resource, scope, previous, token string, count int) (string, error) {
	window.Pages++
	window.Count = len(window.distinct)
	cursor := window.checkpoint(token)
	keys, err := json.Marshal(window.pending)
	if err != nil {
		return "", err
	}
	err = db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: scope, Previous: previous,
		Cursor: cursor, Count: count, Walk: window.Walk, Page: window.Pages, NewKeys: keys})
	clear(window.pending)
	return cursor, err
}

// readHaloCursor also recognizes historical checkpoints that lack a start.
// Their window and lower bound remain useful when rereading from page one.
func readHaloCursor(raw string) (haloCursorWindow, bool) {
	var w haloCursorWindow
	if json.Unmarshal([]byte(raw), &w) != nil || w.Walk == "" || w.Count < 0 || w.Expected < 0 {
		return w, false
	}
	pageOne := w.Pages == 0 && w.Count == 0 && w.Token == "" && !w.StartedAt.IsZero()
	return w, pageOne || (w.Pages > 0 && w.Token != "")
}

func (w haloCursorWindow) restart() haloCursorWindow {
	return haloCursorWindow{Since: w.Since, StartedAt: w.StartedAt, UnfilteredFull: w.UnfilteredFull, ExplicitSince: w.ExplicitSince, LegacyRows: w.LegacyRows,
		Expected: w.Expected, Declared: -1, Walk: rand.Text()}
}

func resumeHaloCursor(raw, since string) haloCursorWindow {
	w, ok := readHaloCursor(raw)
	if !ok || w.Since != since {
		w = haloCursorWindow{Since: since}.restart()
	} else if w.StartedAt.IsZero() {
		w = w.restart()
	} else if w.Pages > 0 && w.Rows == 0 {
		// 0.2.27 saved no position in the list, and could save a page past its
		// end that never has rows (issue #795).
		w = w.startOver()
	}
	w.distinct = make(map[[2]string]int)
	w.pending = make(map[string][]string)
	return w
}
