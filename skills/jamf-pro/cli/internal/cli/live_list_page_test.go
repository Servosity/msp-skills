// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"jamf-pro-pp-cli/internal/cliutil/testenv"
)

func TestLiveListContinuation(t *testing.T) {
	t.Setenv("JAMF_PRO_HOME", testenv.Isolate(t))
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/oauth/token" {
			_, _ = io.WriteString(w, `{"access_token":"test-token","expires_in":3600}`)
			return
		}
		calls++
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/buildings" || q.Get("page-size") != "2" || q.Get("filter") != "city==London" {
			t.Errorf("unexpected list request %s", r.URL)
		}
		switch q.Get("page") {
		case "":
			_, _ = io.WriteString(w, `{"results":[{"id":"one"},{"id":"extra"}],"totalCount":3}`)
		case "1":
			_, _ = io.WriteString(w, `{"results":[{"id":"two"}],"totalCount":3}`)
		default:
			t.Errorf("unexpected cursor %q", q.Get("page"))
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	pointAt(t, srv, "cid", "csecret")
	args := []string{"buildings", "list", "--page-size", "2", "--filter", "city==London", "--json", "--no-cache", "--data-source", "live"}
	read := func(args []string) map[string]any {
		t.Helper()
		out, errOut, err := runRootArgs(t, args...)
		var page struct {
			Meta    map[string]any  `json:"meta"`
			Results json.RawMessage `json:"results"`
		}
		if err != nil || json.Unmarshal([]byte(out), &page) != nil || page.Meta["source"] != "live" {
			t.Fatalf("list: %v, stdout %q, stderr %q", err, out, errOut)
		}
		return page.Meta
	}
	first := read(args)
	if first["has_more"] != true || first["next_cursor"] != "1" || first["next_cursor_flag"] != "--page" || first["count"] != float64(3) {
		t.Fatalf("first page: %v", first)
	}
	last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
	if last["has_more"] != false || last["next_cursor"] != nil || last["next_cursor_flag"] != nil || calls != 2 {
		t.Fatalf("final page after %d requests: %v", calls, last)
	}
}

func TestComputersPreviewAllPreservesPageSize(t *testing.T) {
	t.Setenv("JAMF_PRO_HOME", testenv.Isolate(t))
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/oauth/token" {
			_, _ = io.WriteString(w, `{"access_token":"test-token","expires_in":3600}`)
			return
		}
		q := r.URL.Query()
		if r.URL.Path != "/api/preview/computers" || q.Get("page-size") != "2" || q.Has("pagesize") {
			t.Errorf("unexpected request %s", r.URL)
		}
		page := q.Get("page")
		pages = append(pages, page)
		rows := []int{}
		switch page {
		case "", "0":
			rows = []int{1, 2}
		case "1":
			rows = []int{3}
		default:
			t.Errorf("unexpected page %s", page)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": rows, "totalCount": 3})
	}))
	defer srv.Close()
	pointAt(t, srv, "cid", "csecret")
	out, stderr, err := runRootArgs(t, "computers-preview", "--page-size", "2", "--all", "--json", "--no-cache", "--data-source", "live")
	var result struct{ Results []int }
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || !slices.Equal(result.Results, []int{1, 2, 3}) || len(pages) != 2 {
		t.Fatalf("pages %v, err %v, stdout %s, stderr %s", pages, err, out, stderr)
	}
}
