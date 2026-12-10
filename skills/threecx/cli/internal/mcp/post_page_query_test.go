// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import "testing"

func TestReadPostPageBudgetIdentity(t *testing.T) {
	ep := &codeOrchEndpoint{Path: "/records?scope=locked", Page: mcpPageConfig{CursorParam: "after"},
		QueryParams: []codeOrchParamBinding{{WireName: "after"}, {WireName: "limit"}, {WireName: "scope"}}}
	path, query := codeOrchPostPageQuery("/records?scope=locked&after=next%2Brow&label=a%20b&limit=3&label=a+b", ep, "limit")
	if path != "/records?scope=locked&label=a%20b&label=a+b" || query["after"] != "next+row" || query["limit"] != "3" || len(query) != 2 {
		t.Fatalf("wrong path or controls: %q %v", path, query)
	}
	for _, unchanged := range []string{"/other?scope=locked", "/records?after=a&after=b", "/records?bad=%ZZ"} {
		path, query = codeOrchPostPageQuery(unchanged, ep, "")
		if path != unchanged || len(query) != 0 {
			t.Fatalf("changed %q", unchanged)
		}
	}
	ep.Path = "/records?after=fixed"
	path, query = codeOrchPostPageQuery(ep.Path, ep, "")
	if path != ep.Path || len(query) != 0 {
		t.Fatal("moved fixed endpoint selector")
	}
}
