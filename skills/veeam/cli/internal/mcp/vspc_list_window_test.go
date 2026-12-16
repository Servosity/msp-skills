// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"veeam-pp-cli/internal/cliutil/testenv"
)

func TestVSPCTotalOnlyRead(t *testing.T) {
	testenv.Isolate(t)
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		if r.URL.Path != "/api/v3/alarms/templates" || q.Get("limit") != "51" || q.Get("filter") != "city==London" {
			t.Errorf("request %s", r.URL)
		}
		page := q.Get("offset")
		pages = append(pages, page)
		ids := []int{}
		switch page {
		case "", "0":
			for i := 0; i < 51; i++ {
				ids = append(ids, i)
			}
		case "51":
			ids = append(ids, 51)
		default:
			t.Errorf("unexpected page %q", page)
		}
		offset, _ := strconv.Atoi(page)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": ids, "errors": []any{}, "meta": map[string]any{"pagingInfo": map[string]int{"count": len(ids), "offset": offset, "total": 52}}})
	}))
	defer srv.Close()
	t.Setenv("VEEAM_BASE_URL", srv.URL+"/api/v3")
	t.Setenv("VEEAM_TOKEN", "fixture-token")
	type result struct {
		Truncated bool   `json:"truncated"`
		Rows      []int  `json:"data"`
		More      bool   `json:"has_more"`
		Next      string `json:"next_cursor"`
	}
	endpoint := server.NewMCPServer("fixture", "test")
	RegisterTools(endpoint)
	readTool := endpoint.GetTool("veeam_read")
	if readTool == nil {
		t.Fatal("veeam_read is not registered")
	}
	read := func(params map[string]any, wantError bool) result {
		t.Helper()
		response, err := readTool.Handler(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{Name: "veeam_read", Arguments: map[string]any{"endpoint_id": "alarms.get", "params": params}}})
		if err != nil || response == nil || len(response.Content) == 0 {
			t.Fatalf("read: %v, %v", response, err)
		}
		text := response.Content[0].(mcplib.TextContent).Text
		if response.IsError != wantError {
			t.Fatalf("error=%v: %s", response.IsError, text)
		}
		var r result
		if !wantError && json.Unmarshal([]byte(text), &r) != nil {
			t.Fatal(text)
		}
		return r
	}
	first := read(map[string]any{"limit": 51, "filter": "city==London"}, false)
	if !first.Truncated {
		t.Fatalf("incorrect output truncation on first slice: %+v", first)
	}
	for i, row := range first.Rows {
		if row != i {
			t.Fatalf("row %d came back as %d", i, row)
		}
	}
	if !first.More || first.Next == "" || len(first.Rows) != 50 {
		t.Fatalf("first: %+v", first)
	}
	read(map[string]any{"offset": first.Next, "filter": "city==Paris"}, true)
	read(map[string]any{"offset": first.Next, "filter": "city==London", "limit": 99}, true)
	t.Setenv("VEEAM_TOKEN", "another-tenant")
	read(map[string]any{"offset": first.Next, "filter": "city==London"}, true)
	t.Setenv("VEEAM_TOKEN", "fixture-token")
	local := read(map[string]any{"offset": first.Next, "filter": "city==London"}, false)
	if local.Truncated {
		t.Fatalf("incorrect output truncation on local slice: %+v", local)
	}
	if !local.More || local.Next == "" || len(local.Rows) != 1 || local.Rows[0] != 50 {
		t.Fatalf("local: %+v", local)
	}
	last := read(map[string]any{"offset": local.Next, "filter": "city==London"}, false)
	if last.Truncated {
		t.Fatalf("incorrect output truncation on last slice: %+v", last)
	}
	if last.More || last.Next != "" || len(last.Rows) != 1 || last.Rows[0] != 51 || len(pages) != 3 || pages[1] != "0" || pages[2] != "51" {
		t.Fatalf("last: %+v, upstream pages %v", last, pages)
	}
}
