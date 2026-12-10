// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"backup-radar-pp-cli/internal/mcp/bound"
	"backup-radar-pp-cli/internal/radarpage"
)

func radarListWindow(origin, identity, path string, params map[string]string, explicit map[string]any, cursor, upstream string) (*radarpage.Window, string, error) {
	filter := make(map[string]string, len(params))
	for key, value := range params {
		if key != radarpage.Size && key != radarpage.Page {
			filter[key] = value
		}
	}
	contextJSON, err := json.Marshal([]any{origin, identity, path, filter})
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(contextJSON)
	scope := hex.EncodeToString(digest[:16])
	if cursor != "" && upstream != "" {
		parts := strings.Split(upstream, ":")
		if len(parts) != 3 || parts[2] != scope {
			return nil, "", fmt.Errorf("resume with the original Backup Radar account and filters")
		}
		for key, value := range map[string]string{radarpage.Page: parts[0], radarpage.Size: parts[1]} {
			if _, given := explicit[key]; given && params[key] != value {
				return nil, "", fmt.Errorf("resume with the original Backup Radar page window")
			}
			params[key] = value
		}
	}
	w, ok := radarpage.Requested(params)
	if !ok {
		if cursor != "" {
			return nil, "", fmt.Errorf("invalid Backup Radar cursor")
		}
		return nil, "", nil
	}
	return &w, ":" + strconv.Itoa(w.Size) + ":" + scope, nil
}

// The v3 API and the MCP tool both use next_cursor. Keep the original data
// and total_count at top level while reserving that key for the resumable MCP cursor.
func radarCursorPage(data json.RawMessage, current string) (json.RawMessage, bound.ReadPageSource, bool) {
	source := bound.ReadPageSource{CollectionField: "data", CurrentCursor: current}
	var body map[string]json.RawMessage
	if json.Unmarshal(data, &body) != nil || len(body["data"]) == 0 || body["data"][0] != '[' {
		return nil, source, false
	}
	if token, present := body["next_cursor"]; present {
		if json.Unmarshal(token, &source.NextCursor) != nil {
			return nil, source, false
		}
		delete(body, "next_cursor")
	}
	if source.NextCursor == current {
		source.NextCursor = ""
	}
	if raw := body["total_count"]; raw != nil {
		var count *int
		if json.Unmarshal(raw, &count) == nil && count != nil && *count >= 0 {
			source.Total = count
		}
	}
	payload, err := json.Marshal(body)
	return payload, source, err == nil
}
