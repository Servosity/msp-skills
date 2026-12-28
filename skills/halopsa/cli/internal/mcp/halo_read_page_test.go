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

// haloServer answers a list the way Halo does: it pages by number, reports
// record_count, sends no has_more, and returns a short default page unless the
// request has both pageinate=true and page_no.
type haloServer struct {
	key     string // name of the array with the rows
	total   int
	pad     int  // characters in each row
	fixed   int  // rows per page whatever page_size asks for, as /Asset does
	sidecar int  // rows of a second array
	silent  bool // leaves page_no and page_size out of the answer
	null    bool // answers null and not [] past the last page
}

func (h haloServer) start(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page_no"))
		size, _ := strconv.Atoi(q.Get("page_size"))
		width, count := size, h.total
		if h.fixed > 0 {
			width = h.fixed
		}
		if q.Get("pageinate") != "true" || page == 0 {
			page, width = 1, 50
			count = min(h.total, 50)
		}
		rows := []map[string]any{}
		for i := (page-1)*width + 1; i <= min(page*width, h.total); i++ {
			rows = append(rows, map[string]any{"id": i, "summary": fmt.Sprintf("%0*d", h.pad, i)})
		}
		body := map[string]any{"record_count": count, h.key: rows}
		if h.null && len(rows) == 0 {
			body[h.key] = nil
		}
		if !h.silent {
			body["page_no"], body["page_size"] = page, size
		}
		if h.sidecar > 0 {
			body["columns"] = make([]struct{}, h.sidecar)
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

func readHalo(t *testing.T, endpoint string, params map[string]any) map[string]any {
	t.Helper()
	req := mcplib.CallToolRequest{}
	req.Params.Arguments = map[string]any{"endpoint_id": endpoint, "params": params}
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

// A client that follows only what the answers say must see every row once.
func TestHaloReadFollowsEveryPage(t *testing.T) {
	for name, tc := range map[string]struct {
		endpoint string
		server   haloServer
		size     int
	}{
		"short last page":            {"tickets.list", haloServer{key: "tickets", total: 7}, 3},
		"full last page":             {"tickets.list", haloServer{key: "tickets", total: 6}, 3},
		"one page":                   {"tickets.list", haloServer{key: "tickets", total: 1}, 3},
		"page cut into answers":      {"tickets.list", haloServer{key: "tickets", total: 25, pad: 9000}, 10},
		"second array":               {"tickets.list", haloServer{key: "tickets", total: 7, sidecar: 2}, 3},
		"second array, page cut":     {"tickets.list", haloServer{key: "tickets", total: 25, pad: 9000, sidecar: 40}, 10},
		"fewer rows than page_size":  {"asset.list", haloServer{key: "assets", total: 144, fixed: 50}, 100},
		"fixed rows, exact multiple": {"asset.list", haloServer{key: "assets", total: 150, fixed: 50}, 100},
		"fixed rows, second array":   {"asset.list", haloServer{key: "assets", total: 144, fixed: 50, sidecar: 90}, 100},
		"no page_no in the answer":   {"actions.list", haloServer{key: "actions", total: 7, silent: true}, 3},
		"second list of a resource":  {"invoice.list-lines", haloServer{key: "invoices", total: 144, fixed: 50, sidecar: 90}, 100},
		"null past the last page":    {"attachment.list", haloServer{key: "attachments", total: 48, sidecar: 1, null: true}, 5},
		"rows in errors":             {"integration-error.list", haloServer{key: "errors", total: 7}, 3},
	} {
		t.Run(name, func(t *testing.T) {
			tc.server.start(t)
			params := map[string]any{"pageinate": true, "page_no": 1, "page_size": tc.size}
			var got []int
			for calls := 0; ; calls++ {
				if calls > tc.server.total/2+3 {
					t.Fatal("the walk does not end")
				}
				out := readHalo(t, tc.endpoint, params)
				rows, _ := out[tc.server.key].([]any)
				for _, row := range rows {
					got = append(got, int(row.(map[string]any)["id"].(float64)))
				}
				cursor, next := out["next_cursor"], out["next_page_no"]
				if (cursor != nil && next != nil) || out["has_more"] != (cursor != nil || next != nil) || (out["note"] != nil) != (cursor != nil) {
					t.Fatalf("has_more=%v next_cursor=%v next_page_no=%v note=%v", out["has_more"], cursor, next, out["note"])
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
			if len(got) != tc.server.total {
				t.Fatalf("read %d rows, want %d: %v", len(got), tc.server.total, got)
			}
			for i, id := range got {
				if id != i+1 {
					t.Fatalf("row %d is %d", i, id)
				}
			}
		})
	}
}

// Without both parameters Halo returns one short page and reports its length as
// the total, so the answer cannot say whether more rows exist.
func TestHaloReadWithoutPagingSaysTheListMayBeShort(t *testing.T) {
	haloServer{key: "tickets", total: 120}.start(t)
	for _, params := range []map[string]any{
		{}, {"page_no": 1, "page_size": 3}, {"pageinate": true, "page_size": 100}, {"pageinate": true, "page_no": 0},
	} {
		out := readHalo(t, "tickets.list", params)
		if out["paging_note"] != haloUnpagedNote || out["next_page_no"] != nil || len(out["tickets"].([]any)) != 50 {
			t.Errorf("%v: note=%v next=%v", params, out["paging_note"], out["next_page_no"])
		}
	}
	if out := readHalo(t, "tickets.list", map[string]any{"pageinate": true, "page_no": 1, "page_size": 100}); out["paging_note"] != nil {
		t.Errorf("a paged answer carries the note")
	}
}

func TestHaloReadPageShapes(t *testing.T) {
	paged := map[string]string{"pageinate": "true", "page_no": "1"}
	render := func(data string, metadata any) (string, bool) {
		return haloReadPage(&codeOrchEndpoint{ID: "tickets.list"}, "/Tickets", paged, json.RawMessage(data), "", metadata)
	}
	for _, data := range []string{
		`[{"id":1}]`, `{"id":1,"name":"x"}`, `{"record_count":0,"tickets":[]}`,
		`{"record_count":9,"has_more":false,"tickets":[{"id":1}]}`,
		`{"record_count":"9","tickets":[{"id":1}]}`, `not json`,
	} {
		if text, ok := render(data, nil); ok {
			t.Errorf("%s was rewritten: %s", data, text)
		}
	}

	type answer struct {
		HasMore *bool  `json:"has_more"`
		Next    int    `json:"next_page_no"`
		Note    string `json:"note"`
	}
	// Two unknown arrays: only page_size can tell whether more pages follow.
	var out answer
	text, _ := render(`{"record_count":9,"page_size":3,"a":[{"id":1}],"b":[{"id":1}]}`, nil)
	if err := json.Unmarshal([]byte(text), &out); err != nil || out.HasMore == nil || !*out.HasMore || out.Next != 2 {
		t.Errorf("unknown arrays: %s", text)
	}
	// A note of Halo's own stays.
	out = answer{}
	text, _ = render(`{"record_count":1,"note":"halo","tickets":[{"id":1}],"b":[]}`, nil)
	if err := json.Unmarshal([]byte(text), &out); err != nil || out.HasMore == nil || *out.HasMore || out.Note != "halo" {
		t.Errorf("vendor note: %s", text)
	}
	for _, sidecar := range []string{"", `,"b":[{}]`} {
		var wrapped struct {
			Data answer         `json:"data"`
			Meta map[string]any `json:"meta"`
		}
		text, _ = render(`{"record_count":9,"tickets":[{"id":1},{"id":2}]`+sidecar+`}`, map[string]any{"tenant": "demo"})
		if err := json.Unmarshal([]byte(text), &wrapped); err != nil || wrapped.Data.HasMore == nil || !*wrapped.Data.HasMore || wrapped.Data.Next != 2 || wrapped.Meta["tenant"] != "demo" {
			t.Errorf("with metadata: %s", text)
		}
	}
}
