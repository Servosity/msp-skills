// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLiveListContinuation(t *testing.T) {
	for _, token := range []string{"p+2/=", "0"} {
		t.Run(token, func(t *testing.T) {
			withTempLearnHome(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				calls++
				q := r.URL.Query()
				if r.URL.Path != "/v1/campaigns" || q.Get("limit") != "2" || q.Get("organization_id") != "org-1" {
					t.Errorf("unexpected list request %s", r.URL)
				}
				switch q.Get("cursor") {
				case "":
					_, _ = io.WriteString(w, `{"data":[{"id":"one"}],"next_cursor":"`+token+`"}`)
				case token:
					_, _ = io.WriteString(w, `{"data":[{"id":"two"}],"next_cursor":null}`)
				default:
					t.Errorf("unexpected cursor %q", q.Get("cursor"))
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()
			t.Setenv("HOOK_SECURITY_BASE_URL", srv.URL)
			t.Setenv("HOOK_SECURITY_API_KEY", "test-key")
			args := []string{"campaigns", "list", "--limit", "2", "--organization-id", "org-1", "--json", "--no-cache", "--data-source", "live"}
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
			if first["has_more"] != true || first["next_cursor"] != token || first["next_cursor_flag"] != "--cursor" {
				t.Fatalf("first page: %v", first)
			}
			last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
			if last["has_more"] != false || last["next_cursor"] != nil || last["next_cursor_flag"] != nil || calls != 2 {
				t.Fatalf("final page after %d requests: %v", calls, last)
			}
		})
	}
}
