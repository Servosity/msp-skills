// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"halopsa-pp-cli/internal/store"
)

// The cursor references the exact storage keys covered in its result window.
// SQLite keeps one delta per page so saving page N never rewrites its prefix.
type haloCursorWindow struct {
	StartedAt      time.Time `json:"started_at"`
	ExplicitSince  bool      `json:"explicit_since,omitempty"`
	LegacyRows     bool      `json:"legacy_rows,omitempty"`
	UnfilteredFull bool      `json:"unfiltered_full,omitempty"`
	Token          string    `json:"token"`
	Since          string    `json:"since"`
	Walk           string    `json:"walk"`
	Pages          int       `json:"pages"`
	Count          int       `json:"count"`
	Expected       int       `json:"expected"`
	Declared       int       `json:"declared"`
	Overlap        bool      `json:"overlap,omitempty"`
	distinct       map[[2]string]struct{}
	pending        map[string][]string
}

// Older binaries stored a tenant or an empty scope for every result filter.
// The released CLI also stored bare page tokens. Neither proves the query.
func legacyHaloScope(state store.HaloSyncState) bool {
	if !state.Exists || (state.Cursor == "" && state.Watermark.IsZero() && state.Count == 0 && !state.Complete) {
		return false
	}
	for line := range strings.SplitSeq(state.Scope, "\n") {
		if strings.HasPrefix(line, "query:") {
			return false
		}
	}
	return true
}

// A conflicting known tenant or path selects a different partition. Missing
// tenant fields, including the released empty scope, cannot establish that.
func haloScopeChangedTenant(previous, selected string) bool {
	for oldLine := range strings.SplitSeq(previous, "\n") {
		key, _, ok := strings.Cut(oldLine, "=")
		if !ok {
			continue
		}
		for line := range strings.SplitSeq(selected, "\n") {
			if strings.HasPrefix(line, key+"=") && line != oldLine {
				return true
			}
		}
	}
	return false
}

func haloLegacyScopeError(resource, sinceParam string, state store.HaloSyncState) error {
	choice := "rerun with --full and the intended filters to start on page one"
	if sinceParam != "" {
		choice += ", or use --since to choose a date window"
		if window, ok := readHaloCursor(state.Cursor); ok {
			if _, err := time.Parse(time.RFC3339, window.Since); err == nil {
				choice += fmt.Sprintf(" (to use the saved start, pass --param %s=%s with the intended filters)", sinceParam, window.Since)
			}
		}
	}
	return fmt.Errorf("%s: the older checkpoint did not record its result filters; %s", resource, choice)
}

func (window *haloCursorWindow) observe(resource string, ids []string) {
	for _, id := range ids {
		key := [2]string{resource, id}
		if _, ok := window.distinct[key]; !ok {
			window.distinct[key] = struct{}{}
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
				window.distinct[[2]string{resource, id}] = struct{}{}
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
	window.Expected = max(window.Expected, n)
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
	}
	w.distinct = make(map[[2]string]struct{})
	w.pending = make(map[string][]string)
	return w
}
