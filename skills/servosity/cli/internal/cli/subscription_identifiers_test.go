// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSubscriptionDeleteIdentifiers(t *testing.T) {
	withTempLearnHome(t)
	const owner = "42"
	const subscription = "00000000-0000-4000-8000-000000000001"
	for _, group := range []string{"companies", "resellers"} {
		t.Run(group, func(t *testing.T) {
			got := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodPut || req.URL.Path != "/"+group+"/"+owner+"/email-report-subscription-delete/" {
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
				}
				var body struct {
					ID string `json:"id"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				got <- body.ID
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("{}"))
			}))
			t.Cleanup(srv.Close)
			t.Setenv("SERVOSITY_MSP_BASE_URL", srv.URL)
			t.Setenv("SERVOSITY_MSP_TOKEN", "fixture")
			args := []string{group, "email-report-subscription-delete", "update", owner, "--json"}
			_, _, err := runRootArgs(t, args...)
			if err == nil || !strings.Contains(err.Error(), "id-2") {
				t.Fatalf("missing subscription UUID: %v", err)
			}
			select {
			case <-got:
				t.Fatal("sent a request with only the owner ID")
			default:
			}
			_, _, err = runRootArgs(t, append(args, "--id-2", subscription)...)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case id := <-got:
				if id != subscription {
					t.Errorf("body ID = %q, want %q", id, subscription)
				}
			default:
				t.Fatal("missing update request")
			}
		})
	}
}
