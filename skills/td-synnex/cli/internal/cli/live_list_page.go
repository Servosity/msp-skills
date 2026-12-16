// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"td-synnex-pp-cli/internal/client"
)

// Capture the upstream continuation before response_path projects the envelope
// to rows. Each live read owns its metadata, including across tenant profiles.
type liveListPageReader struct {
	*client.Client
	single      bool
	cursorParam string
	nextPath    string
	collection  string
	page        *liveListPage
}

type liveListPage struct {
	next  string
	flag  string
	count *int
}

func (r *liveListPageReader) GetWithHeaders(ctx context.Context, path string, params, headers map[string]string) (json.RawMessage, error) {
	data, err := r.Client.GetWithHeaders(ctx, path, params, headers)
	if err == nil && r.single && !r.IsDryRun() {
		r.page = r.readContinuation(data, params)
	}
	return data, err
}

func (r *liveListPageReader) provenance(hint io.Writer) DataProvenance {
	if r.page != nil && r.page.next != "" && r.page.flag != "" && hint != nil {
		if humanFriendly {
			fmt.Fprintf(hint, "Resume this list with %s and the next_cursor from meta.\n", r.page.flag)
		} else {
			fmt.Fprintf(hint, `{"event":"pagination","next_cursor_flag":%q}`+"\n", r.page.flag)
		}
	}
	return DataProvenance{Source: "live", listPage: r.page}
}

func (p *liveListPage) writeMeta(meta map[string]any) {
	if p == nil {
		return
	}
	meta["has_more"] = p.next != ""
	if p.next != "" {
		meta["next_cursor"] = p.next
		if p.flag != "" {
			meta["next_cursor_flag"] = p.flag
		}
	}
	if p.count != nil {
		meta["count"] = *p.count
	}
}
