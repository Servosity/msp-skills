// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"jamf-pro-pp-cli/internal/client"
	"jamf-pro-pp-cli/internal/cliutil/testenv"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestJamfTotalOnlyRead(t *testing.T) {
	t.Setenv("JAMF_PRO_HOME", testenv.Isolate(t))
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/oauth/token" {
			_, _ = w.Write([]byte(`{"access_token":"fixture","expires_in":1200}`))
			return
		}
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/buildings" || q.Get("page-size") != "51" || q.Get("filter") != "city==London" {
			t.Errorf("request %s", r.URL)
		}
		page := q.Get("page")
		pages = append(pages, page)
		ids := []int{}
		switch page {
		case "", "0":
			for i := 0; i < 51; i++ {
				ids = append(ids, i)
			}
		case "1":
			ids = append(ids, 51)
		default:
			t.Errorf("unexpected page %q", page)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": ids, "totalCount": 52})
	}))
	defer srv.Close()
	previousGuard := client.OutboundGuard
	client.OutboundGuard = func(http.RoundTripper) http.RoundTripper {
		return fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme+"://"+r.URL.Host != srv.URL {
				return nil, fmt.Errorf("unexpected fixture origin")
			}
			return srv.Client().Transport.RoundTrip(r)
		})
	}
	t.Cleanup(func() { client.OutboundGuard = previousGuard })
	t.Setenv("JAMF_PRO_BASE_URL", srv.URL)
	t.Setenv("JAMF_PRO_TOKEN_URL", srv.URL+"/api/v1/oauth/token")
	t.Setenv("JAMF_PRO_CLIENT_ID", "test-client")
	t.Setenv("JAMF_PRO_CLIENT_SECRET", "fixture-secret")
	type result struct {
		Rows []int  `json:"results"`
		More bool   `json:"has_more"`
		Next string `json:"next_cursor"`
	}
	endpoint := server.NewMCPServer("fixture", "test")
	RegisterTools(endpoint)
	readTool := endpoint.GetTool("jamf-pro_read")
	if readTool == nil {
		t.Fatal("jamf-pro_read is not registered")
	}
	read := func(params map[string]any, wantError bool) result {
		t.Helper()
		response, err := readTool.Handler(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{Name: "jamf-pro_read", Arguments: map[string]any{"endpoint_id": "buildings.list", "params": params}}})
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
	first := read(map[string]any{"page-size": 51, "filter": "city==London"}, false)
	for i, row := range first.Rows {
		if row != i {
			t.Fatalf("row %d came back as %d", i, row)
		}
	}
	if !first.More || first.Next == "" || len(first.Rows) != 50 {
		t.Fatalf("first: %+v", first)
	}
	read(map[string]any{"page": first.Next, "filter": "city==Paris"}, true)
	read(map[string]any{"page": first.Next, "filter": "city==London", "page-size": 99}, true)
	t.Setenv("JAMF_PRO_CLIENT_ID", "another-tenant")
	read(map[string]any{"page": first.Next, "filter": "city==London"}, true)
	t.Setenv("JAMF_PRO_CLIENT_ID", "test-client")
	local := read(map[string]any{"page": first.Next, "filter": "city==London"}, false)
	if !local.More || local.Next == "" || len(local.Rows) != 1 || local.Rows[0] != 50 {
		t.Fatalf("local: %+v", local)
	}
	last := read(map[string]any{"page": local.Next, "filter": "city==London"}, false)
	if last.More || last.Next != "" || len(last.Rows) != 1 || last.Rows[0] != 51 || len(pages) != 3 || pages[1] != "0" || pages[2] != "1" {
		t.Fatalf("last: %+v, upstream pages %v", last, pages)
	}
}
