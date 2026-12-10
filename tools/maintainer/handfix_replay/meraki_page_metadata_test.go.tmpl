// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"fmt"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cisco-meraki-pp-cli/internal/mcp/bound"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestMerakiLocalSlicesThenLinkContinuation(t *testing.T) {
	for _, vendorCut := range []bool{true, false} {
		t.Run(fmt.Sprint(vendorCut), func(t *testing.T) {
			resetMCPPathEnv(t)
			const firstID int64 = 9007199254740993
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Query().Has(bound.LocalPageCursorParam) {
					t.Error("local cursor reached upstream")
				}
				start, n := 0, 3
				if r.URL.Query().Get("startingAfter") == "vendor-b" {
					start, n = 3, 1
				} else {
					w.Header().Set("Link", `<https://api.meraki.com/api/v1/organizations?startingAfter=vendor-b>; rel="next"`)
				}
				var rows []map[string]any
				for i := start; i < start+n; i++ {
					rows = append(rows, map[string]any{"id": firstID + int64(i), "name": strings.Repeat("x", bound.MaxBytes*4/10)})
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(map[string]any{"records": rows, "truncated": vendorCut}); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(srv.Close)
			t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
			t.Setenv("MERAKI_DASHBOARD_API_KEY", "fixture")
			params := map[string]any{"perPage": 3}
			s := server.NewMCPServer("meraki-fixture", "1")
			RegisterTools(s)
			tool := s.GetTool("cisco-meraki_read")
			if tool == nil {
				t.Fatal("missing registered read")
			}
			offset := 0
			for i := 0; i < 4; i++ {
				args := map[string]any{"endpoint_id": "organizations.get", "params": params}
				res, err := tool.Handler(t.Context(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: args}})
				if err != nil || res == nil || res.IsError {
					t.Fatalf("read failed: %+v %v", res, err)
				}
				text := res.Content[0].(mcplib.TextContent).Text
				var page struct {
					Items  []struct{ ID int64 } `json:"records"`
					Vendor *bool                `json:"truncated"`
					More   *bool                `json:"has_more"`
					Local  string               `json:"next_cursor"`
					Link   string               `json:"next_starting_after"`
				}
				if err := json.Unmarshal([]byte(text), &page); err != nil || len(text) > bound.MaxBytes || len(page.Items) == 0 || page.Vendor == nil || *page.Vendor != vendorCut {
					t.Fatal("invalid bounded page", err)
				}
				for _, row := range page.Items {
					if row.ID != firstID+int64(offset) {
						t.Fatalf("incorrect ID at row %d", offset)
					}
					offset++
				}
				if page.More == nil || *page.More != (page.Local != "" || page.Link != "") {
					t.Fatal("wrong availability for local or Link continuation")
				}
				params = map[string]any{"perPage": 3}
				switch {
				case page.Local != "":
					if page.Link != "" {
						t.Fatal("link would skip remaining local rows")
					}
					params[bound.LocalPageCursorParam] = page.Local
				case page.Link != "":
					if offset != 3 || page.Link != "vendor-b" {
						t.Fatal("incorrect link transition")
					}
					params["startingAfter"] = page.Link
				default:
					if offset != 4 || calls != 3 {
						t.Fatalf("stopped at %d rows after %d calls", offset, calls)
					}
					return
				}
			}
			t.Fatal("walk did not terminate")
		})
	}
}
