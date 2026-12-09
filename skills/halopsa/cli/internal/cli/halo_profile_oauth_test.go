// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"context"
	"fmt"

	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHaloLoginUsesTenantForm(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_STATE_HOME", home)
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Method != "POST" || r.URL.Path != "/fixture/auth/token" || r.Header.Get("Authorization") != "" || r.PostForm.Get("client_id") != "fixture-id" || r.PostForm.Get("client_secret") != "fixture-secret" || r.PostForm.Get("grant_type") != "client_credentials" || r.PostForm.Get("scope") != "all" {
			t.Error("unexpected OAuth method, tenant endpoint or form")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"fixture-token","expires_in":3600}`)
	}))
	defer srv.Close()
	t.Setenv("HALOPSA_TOKEN_URL", srv.URL+"/{tenant}/auth/token")
	t.Setenv("HALOPSA_TENANT", "fixture")
	t.Setenv("HALOPSA_BASE_URL", srv.URL)
	cmd := RootCmd()
	cmd.SetArgs([]string{"auth", "login", "--client-id", "fixture-id", "--client-secret", "fixture-secret"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("token requests = %d", count)
	}
}
func TestHaloRejectsUnverifiableProfile(t *testing.T) {
	t.Setenv("PRINTING_PRESS_CLIENT_PROFILE", "")
	t.Setenv(mcpBoundProfileEnv, "")
	if err := BindMCPServerProfile(); err != nil {
		t.Fatalf("unbound startup: %v", err)
	}
	if _, err := VerifyMCPInvocation(context.Background()); err != nil {
		t.Fatalf("unbound invocation: %v", err)
	}
	if err := preparePlatformSession(&rootFlags{clientProfileName: "example"}); err == nil {
		t.Fatal("accepted explicit CLI profile")
	}
	t.Setenv("PRINTING_PRESS_CLIENT_PROFILE", "example")
	if err := BindMCPServerProfile(); err == nil {
		t.Fatal("accepted unverifiable startup profile")
	}
	if _, err := VerifyMCPInvocation(context.Background()); err == nil {
		t.Fatal("accepted unverifiable invocation profile")
	}
	if _, err := BindMCPClient(context.Background(), nil); err == nil {
		t.Fatal("accepted unverifiable MCP client profile")
	}
}
