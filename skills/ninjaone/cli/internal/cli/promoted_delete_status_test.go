// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPromotedDeleteIgnoreMissing(t *testing.T) {
	for _, tc := range []struct {
		status       int
		ignore, noop bool
	}{
		{http.StatusNotFound, true, true},
		{http.StatusNotFound, false, false},
		{http.StatusBadRequest, true, false},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodDelete || req.URL.Path != "/v2/alert/fixture" {
				t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			}
			calls++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"message":"fixture"}`))
		}))
		args := []string{"alert", "fixture", "--json"}
		if tc.ignore {
			args = append(args, "--ignore-missing")
		}
		out, _, err := runReportCmd(t, srv.URL, args...)
		srv.Close()
		if calls != 1 || (err == nil) != tc.noop || strings.Contains(out, "already_deleted") != tc.noop {
			t.Errorf("HTTP %d, ignore %v: calls %d, output %q, error %v", tc.status, tc.ignore, calls, out, err)
		}
	}
}
