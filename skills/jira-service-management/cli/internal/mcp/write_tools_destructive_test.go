// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

// Hand-fix (handfixes.json mcp-write-tools-destructive): tools/maintainer/
// replay_handfixes.py writes this file from
// handfix_replay/write_tools_destructive_test.go.tmpl.

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"

	"jira-service-management-pp-cli/internal/cliutil"
)

// Every tool that can write is listed, on the wire, with readOnlyHint false
// and destructiveHint true, so an MCP host that gates on annotations asks the
// person before it runs; the API execute tool is one of them.
func TestWriteToolsAskBeforeRunning(t *testing.T) {
	t.Setenv(cliutil.MCPReadOnlyEnvVar, "")
	s := server.NewMCPServer("write-tools-destructive-test", "0")
	RegisterTools(s)
	var writes, wrong []string
	executes := 0
	for name, entry := range s.ListTools() {
		raw, err := json.Marshal(entry.Tool)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var wire struct {
			Annotations map[string]any `json:"annotations"`
		}
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		readOnly := wire.Annotations["readOnlyHint"] == true
		if strings.HasSuffix(name, "_execute") {
			executes++
			if readOnly {
				t.Errorf("%s runs any endpoint, writes included, but is listed readOnlyHint=true", name)
			}
		}
		if readOnly {
			continue
		}
		writes = append(writes, name)
		if wire.Annotations["readOnlyHint"] != false || wire.Annotations["destructiveHint"] != true {
			wrong = append(wrong, name)
		}
	}
	sort.Strings(wrong)
	if len(writes) == 0 {
		t.Fatal("control: every tool is readOnlyHint=true, so this test cannot tell a marked write tool from an unmarked one")
	}
	if len(wrong) > 0 {
		t.Errorf("%d of %d write tool(s) are not listed readOnlyHint=false, destructiveHint=true: %v", len(wrong), len(writes), wrong)
	}
	t.Logf("%d write tool(s), %d execute tool(s)", len(writes), executes)
}
