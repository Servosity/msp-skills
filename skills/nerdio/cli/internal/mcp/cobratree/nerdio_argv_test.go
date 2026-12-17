// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"nerdio-pp-cli/internal/cliutil"
	"nerdio-pp-cli/internal/credkit"
)

// Credentials stay registered until process exit. Run fixtures that register
// them in a child so later mirror tests see their own credential state.
func rerunCredentialFixture(t *testing.T) bool {
	t.Helper()
	const marker = "NERDIO_ARGV_TEST_PROCESS"
	if os.Getenv(marker) == t.Name() {
		return false
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), marker+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()+" (") {
		t.Fatalf("credential fixture subprocess: %v\n%s", err, out)
	}
	return true
}

// Class held-value-crosses-process-boundary (Codex r2): the child CLI never
// receives an argv that repeats a credential this MCP server holds (the
// credential kit refuses it, credkit.RunCommand) or a tenant secret it showed
// (handfixes.json tenant-secrets-shown-never-stored), whatever form the tool
// arguments took before the mirror formatted them (a JSON number the mirror
// prints as float64 included).
func TestChildArgvNeverRepeatsAHeldValue(t *testing.T) {
	if rerunCredentialFixture(t) {
		return
	}
	const session = "10000000000000000000000000000000"
	argv := append([]string{"teach", "--query=find application"}, cliArgsFromMCP(map[string]any{"notes": float64(1e31)}, nil)...)
	if !strings.Contains(strings.Join(argv, " "), session) {
		t.Fatalf("test setup: the mirror's argv %v does not carry the value", argv)
	}

	hold := cliutil.Hold
	cliutil.Hold = func(credkit.Source, ...string) {}
	cliutil.ShowTenantSecrets([]byte(`{"password":"` + session + `"}`))
	cliutil.Hold = hold
	_, err := RunCLICommand(context.Background(), "/nonexistent/nerdio-cli", argv)
	if err == nil || !strings.Contains(err.Error(), "repeats a tenant secret") || strings.Contains(err.Error(), session) {
		t.Fatalf("a tenant secret in argv: want the refusal without the value, got %v", err)
	}

	const token = "ChildArgvHeldToken-5d1e9b"
	credkit.Hold("minted:test", token)
	_, err = RunCLICommand(context.Background(), "/nonexistent/nerdio-cli", []string{"teach", "--notes", "x" + token})
	if err == nil || !strings.Contains(err.Error(), "credkit: withheld") || strings.Contains(err.Error(), token) {
		t.Fatalf("a held credential in argv: want the kit's refusal without the value, got %v", err)
	}
}
