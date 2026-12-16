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
				if r.URL.Path != "/accounts/10505/customers" || q.Get("pageSize") != "2" || q.Get("filter.customerName") != "Acme" {
					t.Errorf("unexpected list request %s", r.URL)
				}
				switch q.Get("pageToken") {
				case "":
					_, _ = io.WriteString(w, `{"customers":[{"id":"one"}],"nextPageToken":"`+token+`"}`)
				case token:
					_, _ = io.WriteString(w, `{"customers":[{"id":"two"}]}`)
				default:
					t.Errorf("unexpected cursor %q", q.Get("pageToken"))
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()
			t.Setenv("TD_SYNNEX_BASE_URL", srv.URL)
			t.Setenv("TD_SYNNEX_ACCESS_TOKEN", "test-key")
			args := []string{"customers", "list", "10505", "--page-size", "2", "--filter-customer-name", "Acme", "--json", "--no-cache", "--data-source", "live"}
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
			if first["has_more"] != true || first["next_cursor"] != token || first["next_cursor_flag"] != "--page-token" {
				t.Fatalf("first page: %v", first)
			}
			last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
			if last["has_more"] != false || last["next_cursor"] != nil || last["next_cursor_flag"] != nil || calls != 2 {
				t.Fatalf("final page after %d requests: %v", calls, last)
			}
		})
	}
}
