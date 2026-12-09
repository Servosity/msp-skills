// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLapSafeMCPRespectsReadOnlyAndConfirmation(t *testing.T) {
	for _, action := range []string{"cancel", "complete"} {
		t.Run(action, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || !strings.EqualFold(r.URL.Path, "/LapSafe/"+action) {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"id":1}`)
			}))
			defer srv.Close()
			requestContractConfig(t, srv.URL)
			ctx := context.Background()
			params := map[string]any{"endpoint_id": "lap-safe." + action, "params": map[string]any{}}
			t.Setenv("HALOPSA_MCP_READ_ONLY", "0")
			result, err := handleCodeOrchRead(ctx, requestContractCall(params))
			if err == nil && result != nil && !result.IsError {
				t.Fatal("read accepted locker action")
			}
			result, err = handleCodeOrchExecute(ctx, requestContractCall(params))
			if err != nil || result == nil || result.IsError {
				t.Fatal("unconfirmed action did not preview", err, result)
			}
			params["confirm"] = true
			t.Setenv("HALOPSA_MCP_READ_ONLY", "1")
			result, err = handleCodeOrchExecute(ctx, requestContractCall(params))
			if err == nil && result != nil && !result.IsError {
				t.Fatal("read-only executor accepted locker action")
			}
			if calls != 0 {
				t.Fatalf("received %d unapproved requests", calls)
			}
			t.Setenv("HALOPSA_MCP_READ_ONLY", "0")
			result, err = handleCodeOrchExecute(ctx, requestContractCall(params))
			if err != nil || result == nil || result.IsError || calls != 1 {
				t.Fatalf("confirmed action: calls=%d result=%v error=%v", calls, result, err)
			}
		})
	}
}

func TestInstalledHaloToolVisibility(t *testing.T) {
	var bundle struct {
		UserConfig map[string]struct {
			Default string `json:"default"`
		} `json:"user_config"`
		Server struct {
			MCPConfig struct {
				Env map[string]string `json:"env"`
			} `json:"mcp_config"`
		} `json:"server"`
	}
	data, err := os.ReadFile("../../../manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatal(err)
	}
	const name = "HALOPSA_MCP_READ_ONLY"
	if bundle.Server.MCPConfig.Env[name] != "$"+"{user_config.halopsa_mcp_read_only}" {
		t.Fatal("bundle must export the configured read-only setting")
	}
	v := bundle.UserConfig["halopsa_mcp_read_only"].Default
	if v != "1" {
		t.Fatalf("bundle default = %q", v)
	}
	for _, tc := range []struct {
		setting string
		execute bool
	}{{v, false}, {"", false}, {"0", true}} {
		t.Setenv(name, tc.setting)
		s := server.NewMCPServer("fixture", "test")
		RegisterTools(s)
		_, ok := s.ListTools()["halopsa_execute"]
		if ok != tc.execute {
			t.Errorf("installed setting %q listed executor = %v", tc.setting, ok)
		}
	}
}
