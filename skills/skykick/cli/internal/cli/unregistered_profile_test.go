// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestUnregisteredClientProfile(t *testing.T) {
	previous := registeredPlatformSource
	registeredPlatformSource = nil
	t.Cleanup(func() { registeredPlatformSource = previous })
	t.Setenv("PRINTING_PRESS_CLIENT_PROFILE", "")
	t.Setenv(mcpBoundProfileEnv, "")
	if err := BindMCPServerProfile(); err != nil {
		t.Fatal(err)
	}
	if session, err := VerifyMCPInvocation(context.Background()); session != nil || err != nil {
		t.Fatal("unselected invocation unexpectedly required a tenant gate")
	}
	wantRefusal := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "no tenant identity adapter") {
			t.Fatalf("want unsupported tenant selection, got %v", err)
		}
	}
	root := RootCmd()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"doctor", "--client-profile", "fixture"})
	wantRefusal(root.Execute())
	for _, env := range []string{"PRINTING_PRESS_CLIENT_PROFILE", mcpBoundProfileEnv} {
		t.Run(env, func(t *testing.T) {
			t.Setenv(env, "fixture")
			wantRefusal(BindMCPServerProfile())
			_, err := VerifyMCPInvocation(context.Background())
			wantRefusal(err)
			_, err = BindMCPClient(context.Background(), nil)
			wantRefusal(err)
		})
	}
}

func TestExplicitProfileIsInvocationLocal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PRINTING_PRESS_CLIENT_PROFILE", "")
	t.Setenv(mcpBoundProfileEnv, "")
	run := func(args ...string) error {
		root := RootCmd()
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.SetArgs(args)
		return root.Execute()
	}
	assertRefused := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "no tenant identity adapter") {
			t.Fatalf("expected an unsupported profile error, got %v", err)
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		assertRefused(run("profile", "list", "--client-profile", "fixture"))
		if err := run("profile", "list"); err != nil {
			t.Fatalf("unselected command: %v", err)
		}
		if _, err := VerifyMCPInvocation(context.Background()); err != nil {
			t.Fatalf("unselected MCP invocation: %v", err)
		}
	}
	for _, variable := range []string{"PRINTING_PRESS_CLIENT_PROFILE", mcpBoundProfileEnv} {
		t.Run(variable, func(t *testing.T) {
			t.Setenv(variable, "configured")
			for attempt := 0; attempt < 2; attempt++ {
				assertRefused(run("profile", "list"))
				_, err := VerifyMCPInvocation(context.Background())
				assertRefused(err)
			}
			if os.Getenv(variable) != "configured" {
				t.Fatal("selected profile changed during refusal")
			}
		})
	}
}
