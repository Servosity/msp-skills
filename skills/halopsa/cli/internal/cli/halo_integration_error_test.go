// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"halopsa-pp-cli/internal/store"
)

// haloErrorList answers /IntegrationError as #803 reports it: the rows sit in an
// array named errors.
type haloErrorList struct{ total, calls int }

func (l *haloErrorList) RateLimit() float64 { return 0 }

func (l *haloErrorList) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	if l.calls++; l.calls > 50 {
		return nil, fmt.Errorf("unbounded walk")
	}
	page, _ := strconv.Atoi(params["page_no"])
	size, _ := strconv.Atoi(params["page_size"])
	rows := []map[string]any{}
	for id := (page-1)*size + 1; id <= min(page*size, l.total); id++ {
		rows = append(rows, map[string]any{"id": id, "error": "demo"})
	}
	return json.Marshal(map[string]any{"page_no": page, "page_size": size, "record_count": l.total, "errors": rows})
}

func (l *haloErrorList) GetWithHeaders(ctx context.Context, path string, params, _ map[string]string) (json.RawMessage, error) {
	return l.Get(ctx, path, params)
}

func TestIntegrationErrorSyncStoresEveryRow(t *testing.T) {
	for _, total := range []int{0, 1, 250} {
		db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
		if err != nil {
			t.Fatal(err)
		}
		var events bytes.Buffer
		r := syncResource(context.Background(), &haloErrorList{total: total}, db, "integration-error", "", false, 0, false, false, &syncUserParams{}, &events)
		n, err := db.Count("integration-error")
		if r.Err != nil || r.Warn != nil || err != nil || n != total {
			t.Errorf("total %d: stored %d, result %+v, err %v, events %s", total, n, r, err, events.String())
		}
		db.Close()
	}
}

// A live list caches the same rows as a sync, also beside a filled sidecar array.
func TestLiveListCachesTheDeclaredRows(t *testing.T) {
	for resource, body := range map[string]string{
		"integration-error": `{"page_no":1,"record_count":2,"errors":[{"id":1},{"id":2}]}`,
		"tickets":           `{"page_no":1,"record_count":2,"tickets":[{"id":1},{"id":2}],"statuses":[{"id":9}]}`,
	} {
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			t.Fatal(err)
		}
		items, ok := extractWriteThroughListItems(resource, resource, envelope)
		var got []string
		for _, item := range items {
			got = append(got, string(item))
		}
		if !ok || !slices.Equal(got, []string{`{"id":1}`, `{"id":2}`}) {
			t.Errorf("%s: ok=%v rows=%q", resource, ok, got)
		}
	}
}
