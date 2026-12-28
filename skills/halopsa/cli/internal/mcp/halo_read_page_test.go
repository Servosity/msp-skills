// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"halopsa-pp-cli/internal/mcp/bound"
)

// haloListServer answers /Tickets the way Halo does: pages by number, reports
// record_count, sends no has_more, and ignores the page without pageinate=true.
func haloListServer(t *testing.T, total int, pad int, sidecar bool) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page_no"))
		size, _ := strconv.Atoi(q.Get("page_size"))
		count := total
		if q.Get("pageinate") != "true" {
			page, size = 1, 50
			count = min(total, 50)
		}
		rows := []map[string]any{}
		for i := (page-1)*size + 1; i <= min(page*size, total); i++ {
			rows = append(rows, map[string]any{"id": i, "summary": fmt.Sprintf("%0*d", pad, i)})
		}
		body := map[string]any{"page_no": page, "page_size": size, "record_count": count, "tickets": rows}
		if sidecar {
			body["columns"] = []map[string]any{{"id": 1}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HALOPSA_BASE_URL", srv.URL)
	t.Setenv("HALOPSA_TOKEN", "demo")
	t.Setenv("HALOPSA_TENANT", "demo")
	t.Setenv("HALOPSA_DOMAIN", "example.test")
}

func readHaloTickets(t *testing.T, params map[string]any) map[string]any {
	t.Helper()
	req := mcplib.CallToolRequest{}
	req.Params.Arguments = map[string]any{"endpoint_id": "tickets.list", "params": params}
	res, err := handleCodeOrchRead(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(mcplib.TextContent).Text
	if res.IsError || len(text) > bound.MaxBytes {
		t.Fatalf("error=%v bytes=%d %.300s", res.IsError, len(text), text)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%v: %.300s", err, text)
	}
	return out
}

func TestHaloReadFollowsEveryPage(t *testing.T) {
	// The wide rows do not fit one answer, so each Halo page is also cut into
	// several answers that continue with next_cursor.
	for _, tc := range []struct{ total, size, pad int }{{7, 3, 1}, {6, 3, 1}, {1, 3, 1}, {25, 10, 9000}} {
		t.Run(fmt.Sprintf("%d_by_%d_pad_%d", tc.total, tc.size, tc.pad), func(t *testing.T) {
			haloListServer(t, tc.total, tc.pad, false)
			params := map[string]any{"pageinate": true, "page_no": 1, "page_size": tc.size}
			var got []int
			for calls := 0; ; calls++ {
				if calls > 100 {
					t.Fatal("the walk does not end")
				}
				out := readHaloTickets(t, params)
				for _, row := range out["tickets"].([]any) {
					got = append(got, int(row.(map[string]any)["id"].(float64)))
				}
				cursor, next := out["next_cursor"], out["next_page_no"]
				if (cursor != nil && next != nil) || out["has_more"] != (cursor != nil || next != nil) {
					t.Fatalf("has_more=%v next_cursor=%v next_page_no=%v", out["has_more"], cursor, next)
				}
				delete(params, bound.LocalPageCursorParam)
				if cursor != nil {
					params[bound.LocalPageCursorParam] = cursor
					continue
				}
				if next == nil {
					break
				}
				params["page_no"] = int(next.(float64))
			}
			if len(got) != tc.total {
				t.Fatalf("read %d rows, want %d: %v", len(got), tc.total, got)
			}
			for i, id := range got {
				if id != i+1 {
					t.Fatalf("row %d is %d", i, id)
				}
			}
		})
	}
}

func TestHaloReadWithSidecarArrayReportsMore(t *testing.T) {
	haloListServer(t, 7, 1, true)
	params := map[string]any{"pageinate": true, "page_no": 2, "page_size": 3}
	if out := readHaloTickets(t, params); out["has_more"] != true || out["next_page_no"] != 3.0 {
		t.Fatalf("page 2 of 3: %v", out)
	}
	params["page_no"] = 3
	if out := readHaloTickets(t, params); out["has_more"] != false || out["next_page_no"] != nil {
		t.Fatalf("last page: %v", out)
	}
}

// Without pageinate=true Halo returns one short page and reports its length as
// the total, so the answer cannot say whether more rows exist.
func TestHaloReadWithoutPagingSaysTheListMayBeShort(t *testing.T) {
	haloListServer(t, 120, 1, false)
	out := readHaloTickets(t, map[string]any{"page_no": 1, "page_size": 3})
	if out["paging_note"] != haloUnpagedNote || out["next_page_no"] != nil || len(out["tickets"].([]any)) == 0 {
		t.Fatalf("%v", out)
	}
}

func TestHaloReadPageLeavesOtherResponsesAlone(t *testing.T) {
	for _, data := range []string{
		`[{"id":1}]`, `{"id":1,"name":"x"}`, `{"record_count":0,"tickets":[]}`,
		`{"record_count":9,"page_no":1,"page_size":1,"has_more":false,"tickets":[{"id":1}]}`,
		`{"record_count":"9","tickets":[{"id":1}]}`, `not json`,
	} {
		if text, ok := haloReadPage(json.RawMessage(data), "", nil, true); ok {
			t.Errorf("%s was rewritten: %s", data, text)
		}
	}
	// Halo returned fewer rows than asked for; a page past the end is the end.
	if text, _ := haloReadPage(json.RawMessage(`{"record_count":9,"page_no":1,"page_size":500,"tickets":[{"id":1},{"id":2}]}`), "", nil, true); !json.Valid([]byte(text)) {
		t.Errorf("short page: %q", text)
	}
	if text, ok := haloReadPage(json.RawMessage(`{"record_count":9,"page_no":4,"page_size":3,"tickets":[]}`), "", nil, true); ok {
		t.Errorf("page past the end: %s", text)
	}
	var out struct {
		Data map[string]any `json:"data"`
		Meta map[string]any `json:"meta"`
	}
	text, ok := haloReadPage(json.RawMessage(`{"record_count":9,"page_no":1,"page_size":2,"tickets":[{"id":1},{"id":2}]}`), "", map[string]any{"tenant": "demo"}, true)
	if err := json.Unmarshal([]byte(text), &out); !ok || err != nil || out.Data["has_more"] != true || out.Data["next_page_no"] != 2.0 || out.Meta["tenant"] != "demo" {
		t.Errorf("with metadata: %s", text)
	}
}
