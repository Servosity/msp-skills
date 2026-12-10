// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfiguredListenerOriginReachesHandler(t *testing.T) {
	const origin = "https://portal.example.test"
	allowed, err := parseAllowedOriginList(origin)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	handler := requireBearerAuthWithOrigins("fixture", allowed, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		origin string
		status int
		called bool
	}{{origin, http.StatusNoContent, true}, {"https://other.example.test", http.StatusForbidden, false}} {
		called = false
		req := httptest.NewRequest(http.MethodGet, "http://example.test/mcp", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Authorization", "Bearer fixture")
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		if out.Code != tc.status || called != tc.called {
			t.Fatalf("origin %q: status %d, handler called %t", tc.origin, out.Code, called)
		}
	}
}
