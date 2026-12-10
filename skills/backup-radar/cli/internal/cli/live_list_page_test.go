// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"

	"testing"
)

func TestLiveListContinuation(t *testing.T) {
	withTempLearnHome(t)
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
		_ = json.NewEncoder(w).Encode(map[string]any{"Results": ids, "Page": number, "PageSize": 51, "Total": 52, "TotalPages": 2})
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

	args := []string{"backups", "list", "--search-by-company-name", "London", "--size", "51", "--no-cache", "--json", "--data-source", "live"}
	read := func(args []string) (map[string]any, []int) {
		t.Helper()
		out, stderr, err := runRootArgs(t, args...)
		var result struct {
			Meta    map[string]any
			Results []int
			Data    []int
		}
		if err != nil || json.Unmarshal([]byte(out), &result) != nil {
			t.Fatalf("read: %v, %q, %q", err, out, stderr)
		}
		if result.Results == nil {
			result.Results = result.Data
		}
		return result.Meta, result.Results
	}
	first, rows := read(args)
	if first["has_more"] != true || first["count"] != float64(52) || first["next_cursor_flag"] != "--page" || first["next_cursor"] != "2" || len(rows) != 51 {
		t.Fatalf("first: %v %v", first, rows)
	}
	last, rows := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
	if last["has_more"] != false || last["next_cursor"] != nil || len(rows) != 1 || rows[0] != 51 {
		t.Fatalf("last: %v %v", last, rows)
	}
	_, all := read(append(args, "--all"))
	if len(all) != 52 || len(requests) != 4 {
		t.Fatalf("all records=%v, pages=%v", all, requests)
	}
	for i, v := range all {
		if v != i {
			t.Fatalf("all[%d]=%d", i, v)
		}
	}
}

func TestLiveV3CursorContinuation(t *testing.T) {
	withTempLearnHome(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if r.URL.Path != "/clients/health" || r.Header.Get("x-api-key") != "fixture-v3-key" || r.Header.Get("ApiKey") != "" || q.Get("page_size") != "2" {
			t.Errorf("wrong v3 tier or window: %s", r.URL)
		}
		next := any("v3+next/=")
		if calls == 2 {
			if q.Get("cursor") != "v3+next/=" {
				t.Errorf("resumed cursor=%q", q.Get("cursor"))
			}
			next = nil
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]int{"id": calls}}, "total_count": 2, "next_cursor": next})
	}))
	defer srv.Close()
	t.Setenv("BACKUP_RADAR_BASE_URL", srv.URL)
	t.Setenv("BACKUP_RADAR_API_KEY", "fixture-v3-key")
	t.Setenv("BACKUP_RADAR_V2_API_KEY", "fixture-v2-key")
	args := []string{"health", "list", "--page-size", "2", "--no-cache", "--json", "--data-source", "live"}
	read := func(args []string) map[string]any {
		t.Helper()
		out, stderr, err := runRootArgs(t, args...)
		var p struct{ Meta map[string]any }
		if err != nil || json.Unmarshal([]byte(out), &p) != nil {
			t.Fatalf("v3 read: %v, %s, %s", err, out, stderr)
		}
		return p.Meta
	}
	first := read(args)
	if first["count"] != float64(2) || first["has_more"] != true || first["next_cursor_flag"] != "--cursor" || first["next_cursor"] != "v3+next/=" {
		t.Fatal(first)
	}
	last := read(append(args, first["next_cursor_flag"].(string), first["next_cursor"].(string)))
	if calls != 2 || last["has_more"] != false || last["next_cursor"] != nil {
		t.Fatal(last)
	}
}
