// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"strings"
	"testing"

	"halopsa-pp-cli/internal/mcp/bound"
)

// A search whose hits carry halopsa's largest request contracts (100-137 KB
// each) must still return its endpoints within the MCP result budget, never a
// truncated envelope with an empty results list.
func TestSearchKeepsEveryHitWithinTheResultBudget(t *testing.T) {
	for _, query := range []string{"create pdf report bookmark", "create ticket object", "take control"} {
		result, err := handleCodeOrchSearch(context.Background(), requestContractCall(map[string]any{"query": query, "limit": float64(10)}))
		text := mcpTextContent(t, result)
		if err != nil || result.IsError {
			t.Fatalf("%q: search failed: %v %s", query, err, text)
		}
		if len(text) > bound.MaxBytes {
			t.Fatalf("%q: %d bytes, over the %d-byte budget", query, len(text), bound.MaxBytes)
		}
		if strings.Contains(text, `"_pp_truncated"`) {
			t.Fatalf("%q: the result was truncated by the budget: %.300s", query, text)
		}
		payload := requestContractResultJSON(t, result, err)
		results, _ := payload["results"].([]any)
		if len(results) == 0 {
			t.Fatalf("%q: no results", query)
		}
		for _, raw := range results {
			item := raw.(map[string]any)
			if item["endpoint_id"] == "" || item["params_schema"] == nil {
				t.Fatalf("%q: a result lost its endpoint_id or params_schema: %#v", query, item)
			}
		}
	}
}

// The shortened schema keeps what an executor call needs at the top level.
func TestShallowParamsSchemaKeepsNamesTypesAndLocations(t *testing.T) {
	full := requestContracts["report.create-createpdf"]
	if full == nil {
		t.Fatal("fixture contract report.create-createpdf missing")
	}
	short := shallowParamsSchema(full)
	fullProps := full["properties"].(map[string]any)
	shortProps := short["properties"].(map[string]any)
	if len(shortProps) != len(fullProps) {
		t.Fatalf("shortened schema has %d properties, want %d", len(shortProps), len(fullProps))
	}
	for name, raw := range fullProps {
		want := raw.(map[string]any)["x-location"]
		if got := shortProps[name].(map[string]any)["x-location"]; got != want {
			t.Fatalf("%s: x-location %v, want %v", name, got, want)
		}
	}
	if encodedLen(short) > bound.MaxBytes/2 {
		t.Fatalf("shortened schema is still %d bytes", encodedLen(short))
	}
	if _, ok := requestContracts["report.create-createpdf"]["x-shortened"]; ok {
		t.Fatal("shortening modified the shared request contract")
	}
}
