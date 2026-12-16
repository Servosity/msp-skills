// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLiveListContinuation(t *testing.T) {
	for _, token := range []string{"p+2/=", "0"} {
		t.Run(token, func(t *testing.T) {
			f := defaultFakeVendor()
			warrantyTestEnv(t, f)
			calls := 0
			f.apple = func(r *http.Request) (int, string) {
				calls++
				if r.URL.Path != "/v1/orgDevices" || r.URL.Query().Get("limit") != "2" {
					t.Errorf("unexpected request %s", r.URL)
				}
				switch r.URL.Query().Get("cursor") {
				case "":
					return 200, `{"data":[{"id":"one"}],"meta":{"paging":{"nextCursor":"` + token + `"}}}`
				case token:
					return 200, `{"data":[{"id":"two"}],"links":{}}`
				}
				return 400, "{}"
			}
			args := []string{"apple", "list", "--limit", "2", "--json", "--no-cache", "--data-source", "live"}
			read := func(args []string) map[string]any {
				t.Helper()
				out, errOut, err := execWarranty(t, "", args...)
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
			if first["has_more"] != true || first["next_cursor"] != token || first["next_cursor_flag"] != "--cursor" {
				t.Fatalf("first page: %v", first)
			}
			last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
			if last["has_more"] != false || last["next_cursor"] != nil || last["next_cursor_flag"] != nil || calls != 2 {
				t.Fatalf("final page after %d requests: %v", calls, last)
			}
			allArgs := append(args, "--all")
			out, stderr, err := execWarranty(t, "", allArgs...)
			var full struct {
				Results []struct{ ID string } `json:"results"`
				Data    []struct{ ID string } `json:"data"`
			}
			if err != nil || json.Unmarshal([]byte(out), &full) != nil {
				t.Fatalf("walk: %v, %q, %q", err, out, stderr)
			}
			rows := full.Results
			if rows == nil {
				rows = full.Data
			}
			if len(rows) != 2 || rows[0].ID != "one" || rows[1].ID != "two" || calls != 4 {
				t.Fatalf("walk after %d calls: %s", calls, out)
			}
		})
	}
}
