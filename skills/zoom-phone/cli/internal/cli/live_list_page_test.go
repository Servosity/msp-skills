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
				if r.URL.Path != "/v2/phone/reports/operationlogs" || q.Get("page_size") != "2" || q.Get("category_type") != "all" {
					t.Errorf("unexpected list request %s", r.URL)
				}
				switch q.Get("next_page_token") {
				case "":
					_, _ = io.WriteString(w, `{"operation_logs":[{"id":"one"}],"next_page_token":"`+token+`"}`)
				case token:
					_, _ = io.WriteString(w, `{"operation_logs":[{"id":"two"}],"next_page_token":""}`)
				default:
					t.Errorf("unexpected cursor %q", q.Get("next_page_token"))
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()
			t.Setenv("ZOOM_PHONE_BASE_URL", srv.URL+"/v2")

			args := []string{"reports", "get-psoperation-logs", "--page-size", "2", "--category-type", "all", "--json", "--no-cache", "--data-source", "live"}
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
