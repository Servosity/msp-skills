// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"

	"apple-business-pp-cli/internal/store"
)

// A complete count can checkpoint this walk. Even a stable count cannot
// prove that a previously stored record was removed from the collection.
type syncPageCount struct {
	total int
	ids   map[string]struct{}
}

func newSyncPageCount(eligible bool, cursor string) syncPageCount {
	if eligible && cursor == "" {
		return syncPageCount{ids: make(map[string]struct{})}
	}
	return syncPageCount{}
}

func (p *syncPageCount) observe(resource string, data json.RawMessage, items []json.RawMessage, stored int) bool {
	if p.ids == nil {
		return false
	}
	total, end, ok := declaredSyncCount(data)
	if !ok || total < 1 || (p.total != 0 && p.total != total) || stored != len(items) {
		p.ids = nil
		return false
	}
	p.total = total
	for _, item := range items {
		obj, err := store.DecodeJSONObject(item)
		id := extractID(resource, obj)
		if err != nil || id == "" {
			p.ids = nil
			return false
		}
		p.ids[id] = struct{}{}
	}
	return end && len(p.ids) == p.total
}
