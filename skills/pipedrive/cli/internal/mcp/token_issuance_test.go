// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package mcp

import (
	"encoding/json"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"pipedrive-pp-cli/internal/cliutil"
	"testing"
)

func TestOAuthTokenIssuanceRequiresConfirmation(t *testing.T) {
	const id = "oauth.get-tokens"
	if ep := findCodeOrchEndpoint(id); ep == nil || !ep.NeedsConfirm {
		t.Fatal("token issuance must be registered as a write")
	}
	serverFixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected request during preview or read-only call")
	}))
	defer serverFixture.Close()
	t.Setenv("PIPEDRIVE_BASE_URL", serverFixture.URL)
	t.Setenv("PIPEDRIVE_API_KEY", "local-fixture")
	for _, mode := range []string{"1", ""} {
		t.Setenv(cliutil.MCPReadOnlyEnvVar, mode)
		s := server.NewMCPServer("fixture", "1")
		RegisterTools(s)
		listed := s.ListTools()
		req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]any{"endpoint_id": id}}}
		read, err := listed["pipedrive_read"].Handler(t.Context(), req)
		if err != nil || read == nil || !read.IsError {
			t.Fatalf("read accepted token issuance: %v, %v", read, err)
		}
		execute, ok := listed["pipedrive_execute"]
		if mode == "1" {
			if ok {
				t.Fatal("execute listed in read-only mode")
			}
			if _, ok := listed["oauth_get-tokens"]; ok {
				t.Fatal("issuance tool listed in read-only mode")
			}
			continue
		}
		if !ok {
			t.Fatal("missing write-enabled execute tool")
		}
		result, err := execute.Handler(t.Context(), req)
		if err != nil || result == nil || result.IsError || len(result.Content) != 1 {
			t.Fatalf("preview: %+v, %v", result, err)
		}
		body, ok := result.Content[0].(mcplib.TextContent)
		if !ok {
			t.Fatal("missing preview text")
		}
		var preview struct {
			Required bool   `json:"confirmation_required"`
			Endpoint string `json:"endpoint_id"`
		}
		if json.Unmarshal([]byte(body.Text), &preview) != nil || !preview.Required || preview.Endpoint != id {
			t.Fatalf("unexpected preview: %s", body.Text)
		}
	}
}
