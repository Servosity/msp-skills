// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"

	"backup-radar-pp-cli/internal/cliutil/testenv"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"testing"
)

func TestRadarTotalOnlyRead(t *testing.T) {
	for _, tc := range []struct {
		name  string
		known bool
	}{{"reported total", true}, {"missing total", false}} {
		t.Run(tc.name, func(t *testing.T) {
			known := tc.known
			testenv.Isolate(t)
			var requests []string
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.Host != "api.backupradar.com" || r.URL.Path != "/backups" || r.Header.Get("ApiKey") != "fixture-v2-key" || r.Header.Get("x-api-key") != "" || q.Get("Size") != "51" || q.Get("SearchByCompanyName") != "London" {
					t.Errorf("wrong v2 tier, window, or filters: %s", r.URL)
				}
				page := q.Get("Page")
				requests = append(requests, page)
				ids := []int{}
				number := 1
				switch page {
				case "", "1":
					for i := 0; i < 51; i++ {
						ids = append(ids, i)
					}
				case "2":
					number = 2
					ids = append(ids, 51)
				default:
					t.Errorf("unexpected page %q", page)
				}
				w.Header().Set("Content-Type", "application/json")
				body := map[string]any{"Results": ids, "Page": number, "PageSize": 51}
				if known {
					body["Total"] = 52
					body["TotalPages"] = 2
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer srv.Close()

			parentTransport := http.DefaultTransport
			fixtureTransport := srv.Client().Transport.(*http.Transport).Clone()
			fixtureTransport.Proxy = nil
			fixtureTransport.TLSClientConfig.ServerName = "example.com"
			fixtureTransport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != "api.backupradar.com:443" {
					return nil, fmt.Errorf("unexpected origin %q", address)
				}
				return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
			}
			http.DefaultTransport = fixtureTransport
			t.Cleanup(func() { http.DefaultTransport = parentTransport; fixtureTransport.CloseIdleConnections() })
			t.Setenv("BACKUP_RADAR_V2_API_KEY", "fixture-v2-key")
			t.Setenv("BACKUP_RADAR_API_KEY", "fixture-v3-key")

			s := server.NewMCPServer("fixture", "test")
			RegisterTools(s)
			tool := s.GetTool("backups_list")
			if tool == nil {
				t.Fatal("backups_list is not registered")
			}
			type page struct {
				Rows []int  `json:"Results"`
				Next string `json:"next_cursor"`
				More bool   `json:"has_more"`
			}
			read := func(args map[string]any, wantError bool) page {
				t.Helper()
				request := mcplib.CallToolRequest{}
				request.Params.Name = "backups_list"
				request.Params.Arguments = args
				result, err := tool.Handler(context.Background(), request)
				if err != nil || result == nil || len(result.Content) != 1 || result.IsError != wantError {
					t.Fatalf("result=%+v err=%v", result, err)
				}
				var p page
				if !wantError {
					text := result.Content[0].(mcplib.TextContent).Text
					if json.Unmarshal([]byte(text), &p) != nil {
						t.Fatal(text)
					}
				}
				return p
			}
			first := read(map[string]any{"Size": 51, "SearchByCompanyName": "London"}, false)
			if len(first.Rows) != 50 || first.Next == "" || !first.More {
				t.Fatal(first)
			}
			for i, v := range first.Rows {
				if v != i {
					t.Fatalf("first[%d]=%d", i, v)
				}
			}
			read(map[string]any{"cursor": first.Next, "SearchByCompanyName": "Cambridge"}, true)
			read(map[string]any{"cursor": first.Next, "SearchByCompanyName": "London", "Size": 10}, true)
			t.Setenv("BACKUP_RADAR_V2_API_KEY", "second-tenant")
			read(map[string]any{"cursor": first.Next, "SearchByCompanyName": "London"}, true)
			t.Setenv("BACKUP_RADAR_V2_API_KEY", "fixture-v2-key")
			local := read(map[string]any{"cursor": first.Next, "SearchByCompanyName": "London"}, false)
			if !known {
				if len(local.Rows) != 1 || local.Rows[0] != 50 || local.More || local.Next != "" || len(requests) != 2 || requests[1] != "1" {
					t.Fatalf("last local slice with no vendor total: %+v", local)
				}
				return
			}
			last := read(map[string]any{"cursor": local.Next, "SearchByCompanyName": "London"}, false)
			if len(local.Rows) != 1 || local.Rows[0] != 50 || !local.More || local.Next == "" || len(last.Rows) != 1 || last.Rows[0] != 51 || last.More || last.Next != "" {
				t.Fatalf("local=%+v last=%+v", local, last)
			}
			if len(requests) != 3 || requests[1] != "1" || requests[2] != "2" {
				t.Fatal(requests)
			}
		})
	}
}
