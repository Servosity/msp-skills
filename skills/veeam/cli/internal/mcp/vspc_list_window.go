// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"veeam-pp-cli/internal/vspcpage"
)

// Only the offset and limit can be restored
// from a cursor. Require the same origin, resource, path and filters on resume.
func vspcListWindow(ep *codeOrchEndpoint, origin, identity, path string, params map[string]any, headers map[string]string, opaque, upstream string) (*vspcpage.Window, string, error) {
	if ep.Method != "GET" || ep.Mutating || ep.NeedsConfirm || ep.Page.CursorParam != "offset" {
		return nil, "", nil
	}
	size := ""
	if v := params["limit"]; v != nil {
		size = formatMCPParamValue(v)
	}
	filters := make(map[string]any, len(params))
	for key, v := range params {
		if key != "limit" && key != "offset" {
			filters[key] = v
		}
	}
	contextJSON, err := json.Marshal([]any{ep.ID, origin, identity, path, filters, headers})
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(contextJSON)
	scope := hex.EncodeToString(sum[:16])
	if opaque != "" && strings.Contains(upstream, ":") {
		parts := strings.Split(upstream, ":")
		if len(parts) != 3 || parts[2] != scope || (size != "" && size != parts[1]) {
			return nil, "", fmt.Errorf("resume with the original endpoint, page size and filters")
		}
		upstream, size = parts[0], parts[1]
		if _, ok := vspcpage.Requested(map[string]string{"offset": upstream, "limit": size}); !ok {
			return nil, "", fmt.Errorf("invalid VSPC page cursor")
		}
		params["offset"] = upstream
		params["limit"] = size
	}
	window, ok := vspcpage.Requested(map[string]string{"offset": upstream, "limit": size})
	if !ok {
		return nil, "", nil
	}
	return &window, ":" + strconv.Itoa(window.Size) + ":" + scope, nil
}
