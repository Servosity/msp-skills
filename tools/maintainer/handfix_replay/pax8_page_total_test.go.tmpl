// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"testing"
)

func TestPax8PageTotalMatchesContinuation(t *testing.T) {
	for _, tc := range []struct {
		body string
		more bool
	}{
		{`{"content":[{"id":"a"}],"page":{"number":0,"size":1,"totalPages":2,"totalElements":2}}`, true},
		{`{"content":[{"id":"b"}],"page":{"number":1,"size":1,"totalPages":2,"totalElements":2}}`, false},
		{`{"content":[],"page":{"number":0,"size":1,"totalPages":0,"totalElements":0}}`, false},
	} {
		text := EndpointPageResponse("GET", json.RawMessage(tc.body), PageOptions{CursorParam: "page", ReadOnly: true})
		var got struct {
			More *bool  `json:"has_more"`
			Next string `json:"next_cursor"`
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil || got.More == nil || *got.More != tc.more || (got.Next != "") != tc.more {
			t.Fatalf("page %s returned %s", tc.body, text)
		}
	}
}
