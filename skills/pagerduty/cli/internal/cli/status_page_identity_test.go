// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestStatusPageAndAlertRequestIdentities(t *testing.T) {
	withTempLearnHome(t)
	t.Setenv("PAGERDUTY_API_KEY", "fixture")
	post := []string{"--post-ends-at", "2026-01-02T00:00:00Z", "--post-post-type", "incident", "--post-starts-at", "2026-01-01T00:00:00Z", "--post-title", "Fixture", "--post-type", "status_page_post"}
	for _, tc := range []struct {
		name, method, path, outer, inner, want string
		command, flags                         []string
		stdin                                  string
	}{
		{"create post", "POST", "/status_pages/PAGE/posts", "post", "status_page", "PAGE", []string{"status-pages", "posts", "create-status-page", "PAGE"}, append(append([]string{}, post...), "--post-updates", "[]"), ""},
		{"update post", "PUT", "/status_pages/PAGE/posts/POST", "post", "status_page", "PAGE", []string{"status-pages", "posts", "update-status-page", "PAGE", "POST"}, post, ""},
		{"explicit page", "PUT", "/status_pages/PAGE/posts/POST", "post", "status_page", "EXPLICIT", []string{"status-pages", "posts", "update-status-page", "PAGE", "POST"}, append(append([]string{}, post...), "--post-status-page-id", "EXPLICIT"), ""},
		{"subscription", "POST", "/status_pages/PAGE/subscriptions", "subscription", "status_page", "PAGE", []string{"status-pages", "subscriptions", "create-status-page", "PAGE"}, []string{"--subscription-channel", "email", "--subscription-contact", "demo@example.com", "--subscription-type", "status_page_subscription"}, ""},
		{"stdin", "POST", "/status_pages/PAGE/subscriptions", "subscription", "status_page", "STDIN", []string{"status-pages", "subscriptions", "create-status-page", "PAGE"}, []string{"--stdin"}, `{"subscription":{"status_page":{"id":"STDIN"}}}`},
		{"move", "PUT", "/incidents/SOURCE/alerts/ALERT", "alert", "incident", "DEST", []string{"incidents", "alerts", "update-incident-incidents", "SOURCE", "ALERT"}, []string{"--from", "demo@example.com", "--alert-incident-id", "DEST"}, ""},
		{"status only", "PUT", "/incidents/SOURCE/alerts/ALERT", "alert", "incident", "", []string{"incidents", "alerts", "update-incident-incidents", "SOURCE", "ALERT"}, []string{"--from", "demo@example.com", "--alert-status", "resolved"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(chan map[string]map[string]json.RawMessage, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != tc.method || req.URL.Path != tc.path {
					t.Errorf("got %s %s", req.Method, req.URL.Path)
				}
				var body map[string]map[string]json.RawMessage
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				seen <- body
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("{}"))
			}))
			t.Cleanup(srv.Close)
			t.Setenv("PAGERDUTY_BASE_URL", srv.URL)
			if tc.stdin != "" {
				f, err := os.CreateTemp(t.TempDir(), "request")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.WriteString(tc.stdin); err != nil {
					t.Fatal(err)
				}
				if _, err = f.Seek(0, 0); err != nil {
					t.Fatal(err)
				}
				original := os.Stdin
				os.Stdin = f
				t.Cleanup(func() { os.Stdin = original; _ = f.Close() })
			}
			args := append(append([]string{"--json"}, tc.command...), tc.flags...)
			if _, _, err := runRootArgs(t, args...); err != nil {
				t.Fatal(err)
			}
			select {
			case body := <-seen:
				raw := body[tc.outer][tc.inner]
				if tc.want == "" && raw == nil {
					return
				}
				var ref struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(raw, &ref); err != nil || ref.ID != tc.want {
					t.Fatalf("got %s, want reference %q", raw, tc.want)
				}
			default:
				t.Fatal("missing request")
			}
		})
	}
}
