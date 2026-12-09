// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"io"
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
