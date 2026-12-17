// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Hand-fix (handfixes.json mcp-write-tools-destructive):
// tools/maintainer/replay_handfixes.py writes this file from
// handfix_replay/write_tools_destructive.go.tmpl after a reprint, and wires
// the one call at the end of RegisterTools.

// markWriteToolsDestructive annotates every tool not declared
// readOnlyHint=true as readOnlyHint=false and destructiveHint=true, so an MCP
// host that decides by annotations asks the person before each call. The
// press marks some write tools destructiveHint=false (a create, an order, a
// local learning-store write), which tells such a host the call is safe to
// run unasked; vendor data an agent reads can ask for exactly that call.
// RegisterTools calls it after every registration and before the read-only
// switch drops the write tools, so a later registration is covered too.
func markWriteToolsDestructive(s *server.MCPServer) {
	var redo []server.ServerTool
	for _, entry := range s.ListTools() {
		a := entry.Tool.Annotations
		if a.ReadOnlyHint != nil && *a.ReadOnlyHint {
			continue
		}
		if a.ReadOnlyHint != nil && a.DestructiveHint != nil && *a.DestructiveHint {
			continue
		}
		tool := entry.Tool
		tool.Annotations.ReadOnlyHint = mcplib.ToBoolPtr(false)
		tool.Annotations.DestructiveHint = mcplib.ToBoolPtr(true)
		redo = append(redo, server.ServerTool{Tool: tool, Handler: entry.Handler})
	}
	if len(redo) > 0 {
		s.AddTools(redo...)
	}
}
