// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"skykick-pp-cli/internal/cli"
	"skykick-pp-cli/internal/client"
	"skykick-pp-cli/internal/config"
)

func TestVendorOAuthWireContract(t *testing.T) {
	const id, secret = "fixture-id", "fixture&secret=+"
	for _, flow := range []string{"login", "automatic"} {
		t.Run(flow, func(t *testing.T) {
			home := t.TempDir()
			for _, env := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "SKYKICK_HOME"} {
				t.Setenv(env, home)
			}
			t.Setenv("PRINTING_PRESS_VERIFY", "")
			t.Setenv("SKYKICK_NO_CONFIG_WRITE", "")
			t.Setenv("SKYKICK_CONFIG", filepath.Join(home, "config.toml"))
			t.Setenv("SKYKICK_CLIENT_ID", id)
			t.Setenv("SKYKICK_CLIENT_SECRET", secret)
			t.Setenv("SKYKICK_OAUTH_SCOPE", "")

			var tokens, resources atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Header.Get("Ocp-Apim-Subscription-Key") != secret || r.URL.RawQuery != "" {
					t.Error("missing gateway header or unexpected query")
				}
				switch r.URL.Path {
				case "/token":
					tokens.Add(1)
					if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
						t.Error("wrong token method or content type")
					}
					want := url.Values{"scope": {"Partner"}, "grant_type": {"client_credentials"}}
					if err := r.ParseForm(); err != nil || !reflect.DeepEqual(r.PostForm, want) {
						t.Error("wrong token form")
					}
					user, password, ok := r.BasicAuth()
					if !ok || user != id || password != secret {
						t.Error("wrong Basic credentials")
					}
					io.WriteString(w, `{"access_token":"fixture-bearer","expires_in":3600}`)
				case "/resource":
					resources.Add(1)
					if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer fixture-bearer" {
						t.Error("wrong resource method or bearer")
					}
					io.WriteString(w, "{}")
				default:
					t.Error("unexpected request")
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("SKYKICK_TOKEN_URL", srv.URL+"/token")
			t.Setenv("SKYKICK_BASE_URL", srv.URL)
			if flow == "login" {
				cmd := cli.RootCmd()
				cmd.SetArgs([]string{"auth", "login"})
				cmd.SetOut(io.Discard)
				cmd.SetErr(io.Discard)
				if err := cmd.Execute(); err != nil {
					t.Fatal("explicit login failed")
				}
			}
			cfg, err := config.Load("")
			if err != nil {
				t.Fatal("could not load fixture config")
			}
			c := client.New(cfg, 5*time.Second, 0)
			c.NoCache = true
			if _, err := c.Get(context.Background(), "/resource", nil); err != nil {
				t.Fatal("resource request failed")
			}
			if tokens.Load() != 1 || resources.Load() != 1 {
				t.Fatal("expected one token request and one resource request")
			}
		})
	}
}
