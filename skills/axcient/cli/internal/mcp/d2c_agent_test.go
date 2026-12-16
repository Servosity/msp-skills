// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package mcp

import (
	"axcient-pp-cli/internal/cliutil"
	"github.com/mark3labs/mcp-go/server"
	"testing"
)

func TestD2CAgentTokenRegistration(t *testing.T) {
	const name = "client_vault_get-d2c-agent-token-by-client-and-ids"
	for _, readOnly := range []string{"", "1"} {
		t.Setenv(cliutil.MCPReadOnlyEnvVar, readOnly)
		s := server.NewMCPServer("fixture", "1")
		RegisterTools(s)
		entry, found := s.ListTools()[name]
		if readOnly == "1" {
			if found {
				t.Fatal("token generation visible in read-only mode")
			}
			continue
		}
		if !found {
			t.Fatal("missing token generation tool")
		}
		a := entry.Tool.Annotations
		if a.ReadOnlyHint == nil || *a.ReadOnlyHint || a.DestructiveHint == nil || !*a.DestructiveHint {
			t.Fatalf("write confirmation hints: %+v", a)
		}
	}
}
