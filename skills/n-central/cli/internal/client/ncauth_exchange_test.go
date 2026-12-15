// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"n-central-pp-cli/internal/config"
)

// Hand-owned (handfixes.json: ncauth-exchange-wired). N-central data endpoints
// refuse the long-lived User-API JWT: only POST /auth/authenticate takes it. Two
// hand edits inside generated files make the client exchange first and send the
// access token: ncauth.Ensure in client.go and the access-token-first order in
// config.go AuthHeader. A reprint that drops either one sends the raw JWT to
// every data endpoint while build and the generated tests stay green; this test
// fails on both.
func TestDataRequestsCarryTheExchangedTokenNeverTheJWT(t *testing.T) {
	const jwt = "eyJhbGciOi.raw-user-api-jwt.sig"
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		switch r.URL.Path {
		case "/api/auth/authenticate":
			if r.Header.Get("Authorization") != "Bearer "+jwt {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"tokens":{"access":{"token":"exchanged-access","expirySeconds":3600},"refresh":{"token":"exchanged-refresh","expirySeconds":90000}}}`)
		case "/api/devices":
			if r.Header.Get("Authorization") != "Bearer exchanged-access" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"deviceId":1}],"totalItems":1}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(k, home)
	}
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("N_CENTRAL_NO_CONFIG_WRITE", "1")
	cfg := &config.Config{BaseURL: srv.URL + "/api", Path: filepath.Join(home, "config.toml"), NcentralJwt: jwt}
	c := New(cfg, 5*time.Second, 0)
	c.NoCache = true
	for i := 0; i < 2; i++ {
		if _, err := c.Get(context.Background(), "/devices", nil); err != nil {
			t.Fatalf("GET /devices #%d: %v (requests: %v)", i+1, err, seen)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	exchanges := 0
	for _, s := range seen {
		if strings.HasPrefix(s, "POST /api/auth/authenticate ") {
			exchanges++
			continue
		}
		if strings.Contains(s, jwt) {
			t.Errorf("a data request carried the raw JWT: %s", s)
		}
	}
	if exchanges != 1 {
		t.Errorf("%d exchanges for two data calls, want 1 (requests: %v)", exchanges, seen)
	}
}
