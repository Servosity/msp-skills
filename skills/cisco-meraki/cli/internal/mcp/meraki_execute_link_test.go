// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

// TestCodeOrchExecuteReportsMerakiNextPage guards the hand-fix
// meraki-mcp-execute-link-next: Meraki pages list endpoints only through the
// Link header, so cisco-meraki_execute must tell the agent a page is partial
// (has_more + next_starting_after) and report exhaustion on the last page. Press 4.35.1
// serves GET endpoints through cisco-meraki_read (handleCodeOrchRead), which shares
// execute's request path.
func TestCodeOrchExecuteReportsMerakiNextPage(t *testing.T) {
	resetMCPPathEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/organizations" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("startingAfter") == "" {
			w.Header().Set("Link", "<http://"+r.Host+"/api/v1/organizations?perPage=2&startingAfter=600001>; rel=next")
			_, _ = w.Write([]byte(`[{"id":"600000","name":"Acme"},{"id":"600001","name":"Bayside"}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"id":"600002","name":"Cedar"}]`))
	}))
	defer srv.Close()
	t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("MERAKI_DASHBOARD_API_KEY", "test-key")

	call := func(params map[string]any) map[string]any {
		t.Helper()
		res, err := handleCodeOrchRead(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
			Arguments: map[string]any{"endpoint_id": "organizations.get", "params": params},
		}})
		if err != nil || res == nil || res.IsError {
			t.Fatalf("execute failed: err=%v result=%+v", err, res)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(mcplib.TextContent).Text), &out); err != nil {
			t.Fatalf("result is not a JSON object: %v", err)
		}
		return out
	}

	first := call(map[string]any{})
	if first["has_more"] != true || first["next_starting_after"] != "600001" {
		t.Fatalf("page one must report has_more and the Link cursor, got %v", first)
	}
	last := call(map[string]any{"startingAfter": "600001"})
	if last["has_more"] != false || last["next_cursor"] != nil || last["next_starting_after"] != nil {
		t.Fatalf("last page must report exhaustion, got %v", last)
	}
	if last["count"] != float64(1) {
		t.Fatalf("last page count = %v, want 1", last["count"])
	}
}

// TestCodeOrchExecuteTruncatedPageWithholdsCursor: when an upstream page holds
// more items than one MCP result carries, the Link cursor points past items the
// agent never saw, so it must not be offered as the resume point.
func TestCodeOrchExecuteTruncatedPageWithholdsCursor(t *testing.T) {
	resetMCPPathEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", "<http://"+r.Host+"/api/v1/organizations?perPage=120&startingAfter=600119>; rel=next")
		items := make([]string, 0, 120)
		for i := 0; i < 120; i++ {
			items = append(items, fmt.Sprintf(`{"id":"%d","name":"Org %d"}`, 600000+i, i))
		}
		_, _ = w.Write([]byte("[" + strings.Join(items, ",") + "]"))
	}))
	defer srv.Close()
	t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("MERAKI_DASHBOARD_API_KEY", "test-key")

	res, err := handleCodeOrchRead(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Arguments: map[string]any{"endpoint_id": "organizations.get", "params": map[string]any{"perPage": 120}},
	}})
	if err != nil || res == nil || res.IsError {
		t.Fatalf("execute failed: err=%v result=%+v", err, res)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(mcplib.TextContent).Text), &out); err != nil {
		t.Fatalf("result is not a JSON object: %v", err)
	}
	if out["truncated"] != true || out["has_more"] != true {
		t.Fatalf("want a truncated page flagged has_more, got truncated=%v has_more=%v", out["truncated"], out["has_more"])
	}
	if _, ok := out["next_starting_after"]; ok {
		t.Fatalf("a truncated page must not offer the Link cursor (it skips unseen items): %v", out["next_starting_after"])
	}
	want := fmt.Sprintf("perPage set to %v or fewer", out["returned_count"])
	if note, _ := out["pagination_note"].(string); !strings.Contains(note, want) {
		t.Fatalf("note must give the exact page size (%q), got %q", want, note)
	}
}

// TestCodeOrchExecuteCutUnpagedResultKeepsBoundNote: an endpoint with no
// perPage parameter (a switch's ports) cannot be re-requested smaller, so a cut
// result keeps bound's own note and gets no perPage advice.
func TestCodeOrchExecuteCutUnpagedResultKeepsBoundNote(t *testing.T) {
	resetMCPPathEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ports := make([]string, 0, 52)
		for i := 1; i <= 52; i++ {
			ports = append(ports, fmt.Sprintf(`{"portId":"%d"}`, i))
		}
		_, _ = w.Write([]byte("[" + strings.Join(ports, ",") + "]"))
	}))
	defer srv.Close()
	t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("MERAKI_DASHBOARD_API_KEY", "test-key")
	res, err := handleCodeOrchRead(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Arguments: map[string]any{"endpoint_id": "devices.switch.get-device-ports", "params": map[string]any{"serial": "Q2SW-0001"}},
	}})
	if err != nil || res == nil || res.IsError {
		t.Fatalf("execute failed: err=%v result=%+v", err, res)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(mcplib.TextContent).Text), &out); err != nil {
		t.Fatalf("result is not a JSON object: %v", err)
	}
	if out["truncated"] != true {
		t.Fatalf("52 ports should be cut to the MCP item cap, got %v", out)
	}
	if _, ok := out["pagination_note"]; ok {
		t.Fatalf("an unpaged endpoint must not get perPage advice: %v", out["pagination_note"])
	}
}

// TestCodeOrchExecuteTruncatedEnvelopeWithholdsCursor covers the object-envelope
// twin ({"items":[...]} over the MCP byte budget, cut in place and marked
// _pp_truncated) and a truncated LAST page (no Link header): neither may offer
// the vendor cursor while local rows remain. Both can resume locally.
func TestCodeOrchExecuteTruncatedEnvelopeWithholdsCursor(t *testing.T) {
	resetMCPPathEnv(t)
	pad := strings.Repeat("x", 2000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("last") == "" {
			w.Header().Set("Link", "<http://"+r.Host+"/api/v1/organizations?startingAfter=Q2SW-0060>; rel=next")
		}
		items := make([]string, 0, 60)
		for i := 1; i <= 60; i++ {
			items = append(items, fmt.Sprintf(`{"serial":"Q2SW-%04d","pad":%q}`, i, pad))
		}
		if r.URL.Query().Get("shape") == "envelope" {
			_, _ = w.Write([]byte(`{"items":[` + strings.Join(items, ",") + `],"meta":{"counts":{"items":{"total":60}}}}`))
			return
		}
		_, _ = w.Write([]byte("[" + strings.Join(items, ",") + "]"))
	}))
	defer srv.Close()
	t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("MERAKI_DASHBOARD_API_KEY", "test-key")

	for _, tc := range []struct {
		name   string
		params map[string]any
	}{
		{"envelope with next page", map[string]any{"shape": "envelope"}},
		{"envelope, last page", map[string]any{"shape": "envelope", "last": "1"}},
		{"array, last page", map[string]any{"last": "1"}},
	} {
		res, err := handleCodeOrchRead(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
			Arguments: map[string]any{"endpoint_id": "organizations.get", "params": tc.params},
		}})
		if err != nil || res == nil || res.IsError {
			t.Fatalf("%s: execute failed: err=%v result=%+v", tc.name, err, res)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(mcplib.TextContent).Text), &out); err != nil {
			t.Fatalf("%s: result is not a JSON object: %v", tc.name, err)
		}
		if _, ok := out["next_starting_after"]; ok {
			t.Fatalf("%s: a truncated page must not offer the Link cursor: %v", tc.name, out["next_starting_after"])
		}
		if cursor, _ := out["next_cursor"].(string); cursor == "" || out["has_more"] != true {
			t.Fatalf("%s: remaining local rows require has_more and a local cursor", tc.name)
		}
		if note, _ := out["pagination_note"].(string); !strings.Contains(note, "perPage") {
			t.Fatalf("%s: note must tell the agent to shrink perPage, got %q", tc.name, note)
		}
	}
}

// TestCodeOrchExecuteCountsEnvelopeRecords guards the MCP execute twin of
// meraki-sync-envelope-array: an [{items, meta}] page is counted as its
// records, not as one envelope.
func TestCodeOrchExecuteCountsEnvelopeRecords(t *testing.T) {
	resetMCPPathEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"items":[{"serial":"Q1"},{"serial":"Q2"},{"serial":"Q3"}],"meta":{"counts":{"items":{"total":3,"remaining":0}}}}]`))
	}))
	defer srv.Close()
	t.Setenv("CISCO_MERAKI_BASE_URL", srv.URL+"/api/v1")
	t.Setenv("MERAKI_DASHBOARD_API_KEY", "test-key")
	res, err := handleCodeOrchRead(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Arguments: map[string]any{"endpoint_id": "organizations.wireless.get-organization-rf-profiles-assignments-by-device", "params": map[string]any{"organizationId": "1"}},
	}})
	if err != nil || res == nil || res.IsError {
		t.Fatalf("execute failed: err=%v result=%+v", err, res)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(mcplib.TextContent).Text), &out); err != nil {
		t.Fatalf("result is not a JSON object: %v", err)
	}
	if out["count"] != float64(3) {
		t.Fatalf("count = %v, want the 3 records inside the envelope; got %v", out["count"], out)
	}
}
