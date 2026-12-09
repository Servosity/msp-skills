// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Hand-written (4.34.0 reprint). Not generated.

package mcp

import (
	"encoding/json"

	"halopsa-pp-cli/internal/mcp/bound"
)

// searchSchemaFullBytes is the largest params_schema halopsa_search returns
// whole. 1432 of halopsa's 1456 request contracts are under it.
const searchSchemaFullBytes = 4096

// fitSearchResultsToBudget keeps halopsa_search inside bound.MaxBytes without
// dropping an endpoint. Press 4.34.0 bounds every MCP result, and halopsa's
// largest request contracts (report.create-createpdf, islonline.create,
// tickets.create-object) run to 100-137 KB each, so a ten-result search was
// 500 KB and bound returned it with an EMPTY results list: an agent searching
// "take control" or "create ticket" found nothing at all.
//
// A schema over searchSchemaFullBytes is shortened to its top level (property
// names, types, input locations and the required list; nested objects are
// still passed as JSON values). If the page is still over budget, the largest
// remaining schemas are omitted with a note, largest first. The endpoint
// entries themselves (id, method, path, summary) always stay.
func fitSearchResultsToBudget(results []map[string]any) []map[string]any {
	for _, r := range results {
		if schema, ok := r["params_schema"].(map[string]any); ok && encodedLen(schema) > searchSchemaFullBytes {
			r["params_schema"] = shallowParamsSchema(schema)
		}
	}
	for encodedLen(map[string]any{"count": len(results), "results": results}) > bound.MaxBytes-1024 {
		i := largestParamsSchema(results)
		if i < 0 {
			break
		}
		results[i]["params_schema"] = map[string]any{
			"x-omitted": "params_schema did not fit the MCP result budget beside the other results; repeat the search with limit 1 or a narrower query to see it",
		}
	}
	return results
}

// shallowParamsSchema returns a new top-level summary of schema; the shared
// requestContracts entry is never modified.
func shallowParamsSchema(schema map[string]any) map[string]any {
	out := map[string]any{
		"type":        schema["type"],
		"x-shortened": "nested properties and descriptions omitted to fit the MCP result budget; pass nested objects as JSON values",
	}
	if req, ok := schema["required"]; ok {
		out["required"] = req
	}
	if ap, ok := schema["additionalProperties"]; ok {
		out["additionalProperties"] = ap
	}
	props, _ := schema["properties"].(map[string]any)
	short := make(map[string]any, len(props))
	for name, raw := range props {
		p, _ := raw.(map[string]any)
		entry := map[string]any{}
		for _, key := range []string{"type", "x-location", "x-wire-name"} {
			if v, ok := p[key]; ok {
				entry[key] = v
			}
		}
		short[name] = entry
	}
	out["properties"] = short
	return out
}

func largestParamsSchema(results []map[string]any) int {
	best, bestLen := -1, 0
	for i, r := range results {
		schema, ok := r["params_schema"].(map[string]any)
		if !ok {
			continue
		}
		if _, omitted := schema["x-omitted"]; omitted {
			continue
		}
		if n := encodedLen(schema); n > bestLen {
			best, bestLen = i, n
		}
	}
	return best
}

func encodedLen(v any) int {
	data, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	return len(data)
}
