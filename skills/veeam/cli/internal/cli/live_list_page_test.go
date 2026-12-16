// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestLiveListContinuation(t *testing.T) {
	withTempLearnHome(t)
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v3/alarms/templates" || q.Get("limit") != "3" || q.Get("filter") != "42" {
			t.Errorf("bad request %s", r.URL)
		}
		off := q.Get("offset")
		offsets = append(offsets, off)
		// VSPC can return fewer than the requested limit.
		var rows []map[string]string
		switch off {
		case "", "0":
			rows = []map[string]string{{"id": "1"}, {"id": "2"}}
		case "2":
			rows = []map[string]string{{"id": "3"}}
		default:
			t.Errorf("incorrect continuation %q", off)
		}
		w.Header().Set("Content-Type", "application/json")
		offset, _ := strconv.Atoi(off)
		paging := map[string]int{"count": len(rows), "offset": offset, "total": 3}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": rows, "errors": []any{}, "meta": map[string]any{"pagingInfo": paging}})
	}))
	defer srv.Close()
	t.Setenv("VEEAM_BASE_URL", srv.URL+"/api/v3")
	t.Setenv("VEEAM_TOKEN", "fixture-token")

	args := []string{"alarms", "get", "--filter", "42", "--limit", "3", "--json", "--no-cache", "--data-source", "live"}
	read := func(a []string) map[string]any {
		t.Helper()
		out, stderr, err := runRootArgs(t, a...)
		var page map[string]any
		if err != nil || json.Unmarshal([]byte(out), &page) != nil {
			t.Fatalf("list: %v, %s %s", err, out, stderr)
		}
		return page
	}
	first := read(args)["meta"].(map[string]any)
	if first["count"] != float64(3) || first["next_cursor"] != "2" || first["next_cursor_flag"] != "--offset" || first["has_more"] != true {
		t.Fatal(first)
	}
	last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))["meta"].(map[string]any)
	if last["has_more"] != false || last["next_cursor"] != nil {
		t.Fatal(last)
	}
	all := read(append(args, "--all"))
	if len(offsets) != 4 || offsets[3] != "2" {
		t.Fatalf("walk: %v, response %v", offsets, all)
	}
}
