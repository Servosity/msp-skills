// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

type haloOutputFailure struct{}

func (haloOutputFailure) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHaloTabularExactIDsAndOutputFailures(t *testing.T) {
	for _, f := range []rootFlags{{csv: true}, {plain: true}, {quiet: true}, {csv: true, compact: true}} {
		var out bytes.Buffer
		raw := json.RawMessage(`{"items":[{"id":9007199254740993}]}`)
		if err := printOutputWithFlags(&out, raw, &f); err != nil || !strings.Contains(out.String(), "9007199254740993") {
			t.Fatalf("%v: output=%s err=%v", f, out.String(), err)
		}
		for _, row := range []string{string(raw), `[]`, `[42]`, `{"id":42}`} {
			// Empty quiet output writes no bytes.
			if row == "[]" && f.quiet {
				continue
			}
			if err := printOutputWithFlags(haloOutputFailure{}, json.RawMessage(row), &f); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("row=%s flags=%+v err=%v", row, f, err)
			}
		}
	}
}

func TestHaloPaginationUsesSelectedCollectionAndExplicitLimit(t *testing.T) {
	api := &haloReviewPages{pages: []string{`{"ticket":[],"audit":[{"id":9}],"has_more":false}`}}
	raw, err := paginatedGet(context.Background(), api, "/Ticket", map[string]string{"limit": "0"}, nil, true, "page", "page", "limit", 0, "", "has_more")
	var obj map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &obj) != nil || string(obj["ticket"]) != "[]" || api.requests[0]["limit"] != "0" {
		t.Fatalf("raw=%s requests=%v err=%v", raw, api.requests, err)
	}
	for _, token := range []string{"http2-resume", "HTTP-prefixed"} {
		got := resolvePaginatedNextCursor(map[string]json.RawMessage{"next": json.RawMessage(`"` + token + `"`)}, "next", "cursor")
		if got != token {
			t.Fatalf("opaque token changed: %q", got)
		}
	}
	data := json.RawMessage(`{"payload":{},"rows":[1]}`)
	if _, ok := responsePayloadAtPath(data, "$.payload.rows"); ok {
		t.Fatal("path borrowed its parent's rows")
	}
	if parent, ok := responsePayloadParentAtPath(data, "$.payload.rows"); !ok || len(parent) != 0 {
		t.Fatalf("wrong payload parent: %v", parent)
	}
}

func TestHaloDiagnosticAndLearningFlags(t *testing.T) {
	report := map[string]any{"credentials": "scope-limited (HTTP 403)"}
	if doctorExitForFailOn("warn", report) == nil || doctorExitForFailOn("error", report) != nil {
		t.Fatal("credential warning has inconsistent exit policy")
	}
	root := RootCmd()
	for _, tc := range []struct {
		args     []string
		disabled bool
	}{
		{[]string{"--no-learn", "--no-learn=false"}, false},
		{[]string{"--config", "--no-learn"}, false},
		{[]string{"--", "--no-learn"}, false},
		{[]string{"--no-learn=false", "--no-learn"}, true},
	} {
		if got := argsRequestBool(root, tc.args, "no-learn"); got != tc.disabled {
			t.Fatalf("%q: %v", tc.args, got)
		}
	}
}
