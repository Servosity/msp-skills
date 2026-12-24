// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"microsoft-graph-pp-cli/internal/cliutil/testenv"
)

// nextLinkFake answers every collection the way Graph pages it: the first
// page carries an @odata.nextLink, the second ends the collection.
func nextLinkFake(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("$skiptoken") == "page2-7d1c9e" {
			_, _ = w.Write([]byte(`{"value":[{"id":"second-page-item","displayName":"second-page-item"}]}`))
			return
		}
		next := "http://" + r.Host + r.URL.Path + "?$skiptoken=page2-7d1c9e"
		_, _ = fmt.Fprintf(w, `{"@odata.context":"ctx","@odata.nextLink":%q,"value":[{"id":"first-page-item","displayName":"first-page-item"}]}`, next)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// microsoft-graph handfix (list-reads-every-page), class
// incomplete-read-as-complete: every list command and export read the
// collection to its end, never only the first page.
func TestEveryListCommandReadsEveryPage(t *testing.T) {
	testenv.Isolate(t)
	srv := nextLinkFake(t)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "listPagesToken-4d1e")

	for _, args := range [][]string{
		{"users", "list"}, {"groups", "list"}, {"devices", "list"}, {"directory-roles", "list"},
		{"managed-devices", "list"}, {"security", "alerts"}, {"security", "incidents"},
		{"licenses", "skus"}, {"users", "messages", "u1"}, {"users", "licenses", "u1"},
		{"groups", "members", "g1"}, {"groups", "owners", "g1"}, {"directory-roles", "members", "r1"},
		{"teams-users", "list"}, {"export", "users", "--format", "json"},
	} {
		out, err := runTranscripts(t, append(args, "--json", "--data-source", "live")...)
		if err != nil || !strings.Contains(out, "first-page-item") || !strings.Contains(out, "second-page-item") {
			t.Errorf("%s: %v, want both pages\n%s", strings.Join(args, " "), err, out)
		}
	}
}

// bigFake is a tenant whose every collection holds total items, paged the way
// Graph pages it: $top items (at most 999) and a nextLink, or $skip windows
// and no nextLink for numberAssignments. The two security collections drop
// the nextLink when $top is sent, and incidents refuses a $top above 50. extra
// makes a page longer than $top. links makes numberAssignments split every
// window into two pages joined by a nextLink.
type bigFake struct {
	total, extra, requests int
	links                  bool
	emptyTail              bool   // the last full page links to an empty one
	ignoreSkip             bool   // every page is the first
	badTop                 string // a $top that was not a positive number
}

func (f *bigFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests++
	w.Header().Set("Content-Type", "application/json")
	q := r.URL.Query()
	top, skip := 10, 0
	if v := q.Get("$top"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			f.badTop = v
		}
		top = n
	}
	maxTop := 999
	if strings.HasSuffix(r.URL.Path, "/security/incidents") {
		maxTop = 50
	}
	if top > maxTop {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if skip, _ = strconv.Atoi(q.Get("$skip")); f.ignoreSkip {
		skip = 0
	}
	top += f.extra
	value := []map[string]any{}
	for i := skip; i < f.total && i < skip+top; i++ {
		value = append(value, map[string]any{"id": fmt.Sprintf("item-%d", i)})
	}
	if sel := strings.ToLower(q.Get("$select")); sel == "*" || strings.Contains(sel, "status") {
		for i := range value {
			if value[i]["status"] = "active"; sel != "*" && !strings.Contains(sel, "id") {
				delete(value[i], "id") // the projected rows are all alike
			}
		}
	}
	page := map[string]any{"value": value}
	dropsLink := strings.HasSuffix(r.URL.Path, "/numberAssignments") || strings.Contains(r.URL.Path, "/security/") && q.Get("$top") != ""
	if f.links && strings.HasSuffix(r.URL.Path, "/numberAssignments") {
		dropsLink = q.Get("second") != "" // the second half ends the window
		if !dropsLink && len(value) > 1 {
			top = len(value) / 2
			page["value"] = value[:top]
			q.Set("second", "1")
			q.Set("$top", strconv.Itoa(len(value)-top))
		}
	}
	if (skip+top < f.total || f.emptyTail && skip+top == f.total) && !dropsLink {
		q.Set("$skip", strconv.Itoa(skip+top))
		page["@odata.nextLink"] = "http://" + r.Host + r.URL.Path + "?" + q.Encode()
	}
	_ = json.NewEncoder(w).Encode(page)
}

// microsoft-graph handfix (top-is-a-limit), #799: --top 3 on a mailbox of
// 6,096 messages is one request and three messages, not the whole mailbox
// three at a time, and the answer says more exist.
func TestTopStopsTheRead(t *testing.T) {
	testenv.Isolate(t)
	f := &bigFake{total: 6096}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topLimitToken-8e2b")

	read := func(args ...string) (ids []string, more bool) {
		t.Helper()
		f.requests = 0
		out, err := runTranscripts(t, append(args, "--json")...)
		if err != nil {
			t.Fatalf("%v: %v\n%.400s", args, err, out)
		}
		var env struct {
			Results []struct{ ID string }
			Meta    struct {
				MoreAvailable bool `json:"more_available"`
			}
		}
		if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &env); err != nil {
			t.Fatalf("%v: %v\n%.400s", args, err, out)
		}
		for _, r := range env.Results {
			ids = append(ids, r.ID)
		}
		return ids, env.Meta.MoreAvailable
	}

	for _, cmd := range [][]string{
		{"users", "list"}, {"groups", "list"}, {"devices", "list"}, {"managed-devices", "list"},
		{"security", "alerts"}, {"security", "incidents"}, {"users", "messages", "u1"},
		{"groups", "members", "g1"}, {"groups", "owners", "g1"}, {"directory-roles", "members", "r1"},
		{"teams-users", "list"}, {"phone-numbers", "list"},
	} {
		for _, extra := range []int{0, 2} { // 2: a server that sends more than $top
			f.extra = extra
			ids, more := read(append(cmd, "--top", "3")...)
			if strings.Join(ids, " ") != "item-0 item-1 item-2" || !more || f.requests != 1 {
				t.Errorf("%v --top 3 (extra %d): %v, more %v, %d requests; want the first 3, more, 1 request", cmd, extra, ids, more, f.requests)
			}
		}
	}
	f.extra = 0
	for _, tc := range []struct {
		cmd      []string
		requests int // for --top 2500, in pages the collection accepts
	}{
		{[]string{"users", "messages", "u1"}, 3}, {[]string{"phone-numbers", "list"}, 3},
		{[]string{"security", "alerts"}, 3}, {[]string{"security", "incidents"}, 51},
	} {
		cmd := tc.cmd
		// A limit above one page is still met, in pages Graph accepts.
		if ids, more := read(append(cmd, "--top", "2500")...); len(ids) != 2500 || !more || f.requests != tc.requests {
			t.Errorf("%v --top 2500: %d items, more %v, %d requests; want 2500, more, %d", cmd, len(ids), more, f.requests, tc.requests)
		}
		// The largest limit there is reads everything and sends no broken $top.
		if ids, more := read(append(cmd, "--top", "9223372036854775807")...); len(ids) != 6096 || more || f.badTop != "" {
			t.Errorf("%v with the largest --top: %d items, more %v, bad $top %q; want all 6096", cmd, len(ids), more, f.badTop)
		}
		if ids, more := read(append(cmd, "--top", "3", "--skip", "6094")...); len(ids) != 2 || more {
			t.Errorf("%v --top 3 --skip 6094: %v, more %v; want the last 2 and no more", cmd, ids, more)
		}
		// Exactly the whole collection: nothing more.
		if ids, more := read(append(cmd, "--top", "6096")...); len(ids) != 6096 || more {
			t.Errorf("%v --top 6096: %d items, more %v; want all 6096 and no more", cmd, len(ids), more)
		}
	}
}

// A $skip window that itself carries a nextLink is counted whole: the next
// window starts after everything read, so no item is returned twice.
func TestTopCountsLinkedPagesInASkipWindow(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(&bigFake{total: 2100, links: true})
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topLinkedToken-3c55")
	out, err := runTranscripts(t, "phone-numbers", "list", "--top", "2000", "--json")
	if err != nil {
		t.Fatalf("%v\n%.300s", err, out)
	}
	if n := strings.Count(out, `"item-`); n != 2000 {
		t.Errorf("%d numbers, want 2000", n)
	}
	for _, id := range []string{`"item-0"`, `"item-999"`, `"item-1998"`, `"item-1999"`} {
		if n := strings.Count(out, id); n != 1 {
			t.Errorf("%s appears %d times, want once", id, n)
		}
	}
}

// --properties can leave the id out, so rows of two $skip windows look alike.
// That is not a repeated page: the read still answers, in both directions.
func TestTopReadsProjectedRowsThatLookAlike(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(&bigFake{total: 120})
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topProjectedToken-77be")
	for _, tc := range []struct {
		cmd, top string
		rows     int
		more     bool
	}{
		{"incidents", "50", 50, true}, {"incidents", "110", 110, true}, {"incidents", "500", 120, false},
		{"alerts", "100", 100, true}, {"alerts", "500", 120, false},
	} {
		out, err := runTranscripts(t, "security", tc.cmd, "--top", tc.top, "--properties", "status", "--json")
		if n := strings.Count(out, `"active"`); err != nil || n != tc.rows || strings.Contains(out, `"more_available": true`) != tc.more {
			t.Errorf("security %s --top %s --properties status: %v, %d rows, want %d, more %v\n%.300s", tc.cmd, tc.top, err, n, tc.rows, tc.more, out)
		}
	}
}

// A whole read of the security lists sends no $top: Graph drops the nextLink
// when it is there, and pull, sync and export then stored or wrote the first
// page as the whole list (or were refused, incidents taking at most 50).
func TestWholeSecurityReadsReachTheEnd(t *testing.T) {
	testenv.Isolate(t)
	const total = 1234
	srv := httptest.NewServer(&bigFake{total: total})
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "wholeSecurityToken-90ab")
	out, err := runTranscripts(t, "pull", "--only", "security", "--json")
	if err != nil || !strings.Contains(out, strconv.Itoa(2*total)) {
		t.Errorf("pull --only security: %v, want %d alerts and incidents\n%.400s", err, 2*total, out)
	}
	if out, err = runTranscripts(t, "sync", "--resources", "security,security-incidents", "--full"); err != nil || strings.Count(out, strconv.Itoa(total)) < 2 {
		t.Errorf("sync of the security lists: %v, want %d of each\n%.900s", err, total, out)
	}
	if out, err = runTranscripts(t, "export", "security", "--format", "json"); err != nil || strings.Count(out, `"item-`) != total {
		t.Errorf("export security: %v, %d rows, want %d\n%.300s", err, strings.Count(out, `"item-`), total, out)
	}
}

// A nextLink that leads to nothing is not more of the collection.
func TestTopFollowsAnEmptyLastPage(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(&bigFake{total: 999, emptyTail: true})
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topEmptyTailToken-2f18")
	for top, more := range map[string]bool{"998": true, "999": false, "1000": false} {
		out, err := runTranscripts(t, "users", "messages", "u1", "--top", top, "--json")
		if err != nil || strings.Contains(out, `"more_available": true`) != more {
			t.Errorf("users messages --top %s of 999: %v, want more %v\n%.300s", top, err, more, out)
		}
	}
}

// --dry-run shows the first request the read would send.
func TestTopDryRunShowsTheRealRequest(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", "http://127.0.0.1:1/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topDryRunToken-c04d")
	for _, tc := range [][3]string{{"incidents", "100", "50"}, {"incidents", "3", "4"}, {"alerts", "5000", "999"}} {
		// The preview goes to the process's stderr.
		f, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
		if err != nil {
			t.Fatal(err)
		}
		real := os.Stderr
		os.Stderr = f
		_, err = runTranscripts(t, "security", tc[0], "--top", tc[1], "--dry-run")
		os.Stderr = real
		_ = f.Close()
		b, _ := os.ReadFile(f.Name())
		out := string(b)
		if err != nil || !regexp.MustCompile(`(\$|%24)top\W+`+tc[2]+`\b`).MatchString(out) {
			t.Errorf("security %s --top %s --dry-run: %v, want $top %s\n%.400s", tc[0], tc[1], err, tc[2], out)
		}
	}
}

// A server that ignores $skip is caught when --properties leaves the id out,
// and the id asked for to catch it is not in the answer.
func TestTopRefusesARepeatedProjectedPage(t *testing.T) {
	testenv.Isolate(t)
	f := &bigFake{total: 20, ignoreSkip: true}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topRepeatProjToken-6b3e")
	if out, err := runTranscripts(t, "security", "alerts", "--top", "50", "--properties", "status", "--json"); err == nil {
		t.Errorf("a server that ignores $skip was read as more alerts:\n%.300s", out)
	}
	f.ignoreSkip = false
	for props, wantID := range map[string]bool{"status": false, "status,id": true, "status, ID": true, "*": true} {
		out, err := runTranscripts(t, "security", "alerts", "--top", "50", "--properties", props, "--json")
		if err != nil || strings.Contains(out, `"item-`) != wantID || strings.Count(out, `"active"`) != 20 {
			t.Errorf("--properties %s: %v, want 20 rows, id shown %v\n%.300s", props, err, wantID, out)
		}
	}
}

// A table or CSV has no meta block: stderr says that --top stopped the read.
func TestTopNotesMoreOnStderr(t *testing.T) {
	const note = "--top stopped the read and more are available"
	for _, tc := range []struct {
		flags rootFlags
		more  bool
		want  bool
	}{
		{rootFlags{csv: true}, true, true},
		{rootFlags{plain: true}, true, true},
		{rootFlags{quiet: true}, true, true},
		{rootFlags{csv: true}, false, false},
		{rootFlags{asJSON: true}, true, false}, // meta.more_available says it
	} {
		var b strings.Builder
		noteMoreAvailable(&tc.flags, &b, tc.more)
		if got := strings.Contains(b.String(), note); got != tc.want {
			t.Errorf("csv %v plain %v quiet %v json %v, more %v: note %v, want %v", tc.flags.csv, tc.flags.plain, tc.flags.quiet, tc.flags.asJSON, tc.more, got, tc.want)
		}
	}
}

// A server that ignores $skip repeats its first page: --top must fail on it,
// never fill the limit with the same numbers twice.
func TestTopRefusesARepeatedSkipPage(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(&teamsPagesFake{numbers: 1600, ignoreSkip: true})
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topRepeatToken-1f7a")
	if out, err := runTranscripts(t, "phone-numbers", "list", "--top", "1200", "--json"); err == nil {
		t.Errorf("phone-numbers list --top 1200 exited 0 against a server that ignores $skip:\n%.300s", out)
	}
}

// The same when every window starts with an empty page that links to its
// records: the first record of a window is what tells it from the last one.
func TestTopRefusesARepeatedWindowBehindAnEmptyPage(t *testing.T) {
	testenv.Isolate(t)
	ignoreSkip := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		if q.Get("second") == "" {
			q.Set("second", "1")
			_, _ = fmt.Fprintf(w, `{"value":[],"@odata.nextLink":%q}`, "http://"+r.Host+r.URL.Path+"?"+q.Encode())
			return
		}
		if n, _ := strconv.Atoi(q.Get("$skip")); n > 0 && !ignoreSkip {
			_, _ = w.Write([]byte(`{"value":[{"id":"item-C"},{"id":"item-D"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"value":[{"id":"item-A"},{"id":"item-B"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topEmptyHeadToken-8a41")
	if out, err := runTranscripts(t, "phone-numbers", "list", "--top", "3", "--json"); err == nil {
		t.Errorf("a repeated window behind an empty page was read as more:\n%.300s", out)
	}
	ignoreSkip = false
	out, err := runTranscripts(t, "phone-numbers", "list", "--top", "3", "--json")
	if err != nil || strings.Count(out, `"item-`) != 3 || !strings.Contains(out, "item-C") || !strings.Contains(out, `"more_available": true`) {
		t.Errorf("two windows behind empty pages: %v, want A, B, C and more\n%.300s", err, out)
	}
}

// A page that links to itself never ends: the read stops at the second visit,
// with or without --top, instead of asking for it thousands of times.
func TestListRefusesALinkAlreadyFollowed(t *testing.T) {
	testenv.Isolate(t)
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) > 50 { // enough to see it, without the wait
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"value":[],"@odata.nextLink":%q}`, "http://"+r.Host+r.URL.Path+"?$skiptoken=again")
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
	t.Setenv("MICROSOFT_GRAPH_TOKEN", "topSelfLinkToken-5e07")
	for _, args := range [][]string{{"users", "list", "--top", "3"}, {"users", "list"}, {"pull", "--only", "users"}} {
		requests.Store(0)
		out, _ := runTranscripts(t, append(args, "--json")...)
		if n := requests.Load(); n > 3 || !strings.Contains(out, "already read") {
			t.Errorf("%v: %d requests to a page that links to itself, want at most 3 and an error\n%.300s", args, n, out)
		}
	}
}

// A read that --top stopped, or that asked for a selection, is not the
// collection: a later local read must not answer with it. A whole read is
// still stored.
func TestTopDoesNotSeedTheLocalStore(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		local int // users a local read then has
	}{
		{[]string{"--top", "3"}, 0},
		{[]string{"--skip", "15"}, 0},
		{[]string{"--filter", "accountEnabled eq false"}, 0},
		{[]string{"--properties", "id"}, 0}, // rows without the fields left out
		{[]string{"--top", "50"}, 20},
		{nil, 20},
	} {
		t.Run("read"+strings.Join(tc.args, " "), func(t *testing.T) {
			testenv.Isolate(t)
			srv := httptest.NewServer(&bigFake{total: 20})
			t.Cleanup(srv.Close)
			t.Setenv("MICROSOFT_GRAPH_BASE_URL", srv.URL+"/v1.0")
			t.Setenv("MICROSOFT_GRAPH_TOKEN", "topLocalToken-6d90")
			if out, err := runTranscripts(t, append([]string{"users", "list", "--json"}, tc.args...)...); err != nil {
				t.Fatalf("live read: %v\n%.300s", err, out)
			}
			out, err := runTranscripts(t, "users", "list", "--data-source", "local", "--json")
			if n := strings.Count(out, `"item-`); n != tc.local || (err != nil) != (tc.local == 0) {
				t.Errorf("a local read after %v: %d users, err %v; want %d\n%.300s", tc.args, n, err, tc.local, out)
			}
		})
	}
}
