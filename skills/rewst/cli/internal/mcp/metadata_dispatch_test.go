// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"rewst-pp-cli/internal/mcp/bound"
	"rewst-pp-cli/internal/platform"
)

func TestReadDispatchTraversesOriginalCollection(t *testing.T) {
	for _, shape := range []string{"bare", "records", "two arrays"} {
		for _, typed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/typed=%t", shape, typed), func(t *testing.T) {
				resetMCPPathEnv(t)
				type row struct {
					ID    int64
					Label string
				}
				rows := make([]row, 7)
				for i := range rows {
					rows[i] = row{9007199254740993 + int64(i), strings.Repeat("v", bound.MaxBytes*22/100)}
				}
				var data any = rows
				field := "items"
				if shape == "records" {
					field = "records"
					data = map[string]any{field: rows, "returned_count": 42}
				} else if shape == "two arrays" {
					data = map[string]any{field: rows, "returned_count": 42, "tags": []string{"blue"}}
				}
				raw, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				calls := 0
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls++
					if r.URL.Query().Has(bound.LocalPageCursorParam) {
						t.Error("local cursor sent upstream")
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(raw)
				}))
				t.Cleanup(srv.Close)
				t.Setenv("REWST_BASE_URL", srv.URL)
				t.Setenv("REWST_API_TOKEN", "")
				session := &platform.Session{}
				offset, cursor := 0, ""
				for page := 0; page < len(rows); page++ {
					args := map[string]any{"endpoint_id": "action-options.get", "params": map[string]any{bound.LocalPageCursorParam: cursor}}
					var result *mcplib.CallToolResult
					var err error
					if typed {
						result = mcpToolPageResultTextWithPlatform("GET", raw, mcpPageConfig{CursorParam: "page"}, cursor, "", true, session)
					} else {
						result, err = codeOrchInvoke(t.Context(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: args}}, false)
					}
					if err != nil || result == nil || result.IsError {
						t.Fatalf("read failed: %+v, %v", result, err)
					}
					text := result.Content[0].(mcplib.TextContent).Text
					var out struct {
						Data map[string]json.RawMessage
						Meta map[string]json.RawMessage
					}
					if err := json.Unmarshal([]byte(text), &out); err != nil || len(text) > bound.MaxBytes || (typed && out.Meta == nil) {
						t.Fatalf("invalid bounded response: %v", err)
					}
					if !typed {
						if err := json.Unmarshal([]byte(text), &out.Data); err != nil {
							t.Fatal(err)
						}
					}
					var got []row
					if err := json.Unmarshal(out.Data[field], &got); err != nil || len(got) == 0 {
						t.Fatalf("empty page: %v", err)
					}
					if shape != "bare" && string(out.Data["returned_count"]) != "42" {
						t.Fatal("vendor returned_count changed")
					}
					if shape == "two arrays" && string(out.Data["tags"]) != `["blue"]` {
						t.Fatal("lost sibling array")
					}
					for _, r := range got {
						if offset >= len(rows) || r != rows[offset] {
							t.Fatalf("wrong row at %d", offset)
						}
						offset++
					}
					cursor = ""
					if n := out.Data["next_cursor"]; n != nil {
						if err := json.Unmarshal(n, &cursor); err != nil {
							t.Fatal(err)
						}
					}
					if cursor == "" {
						break
					}
				}
				if cursor != "" || offset != len(rows) || (!typed && calls < 2) {
					t.Fatalf("traversal ended at %d after %d requests", offset, calls)
				}
			})
		}
	}
}
