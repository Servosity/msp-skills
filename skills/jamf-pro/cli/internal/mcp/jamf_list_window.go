// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"jamf-pro-pp-cli/internal/jamfpage"
)

// Only the numeric page and the endpoint's own size parameter can be restored
// from a cursor. Require the same origin, resource, path and filters on resume.
func jamfListWindow(ep *codeOrchEndpoint, origin, identity, path string, params map[string]any, headers map[string]string, opaque, upstream string) (*jamfpage.Window, string, error) {
	if ep.Method != "GET" || ep.Mutating || ep.NeedsConfirm || ep.Page.CursorParam != "page" {
		return nil, "", nil
	}
	var defaultKey, size string
	var suppliedKeys []string
	sizeKeys := map[string]bool{}
	for _, binding := range ep.QueryParams {
		switch binding.WireName {
		case "page-size", "pagesize", "size":
			sizeKeys[binding.WireName] = true
			if defaultKey == "" || binding.WireName == "page-size" {
				defaultKey = binding.WireName
			}
			if v := params[binding.WireName]; v != nil {
				value := formatMCPParamValue(v)
				if size != "" && size != value {
					if opaque != "" {
						return nil, "", fmt.Errorf("resume with the original page size")
					}
					return nil, "", nil
				}
				suppliedKeys = append(suppliedKeys, binding.WireName)
				size = value
			}
		}
	}
	if defaultKey == "" {
		return nil, "", nil
	}
	wireKeys := strings.Join(suppliedKeys, ",")
	if wireKeys == "" {
		wireKeys = defaultKey
	}
	filters := make(map[string]any, len(params))
	for key, v := range params {
		if key != "page" && !sizeKeys[key] {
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
		if (len(parts) != 3 && len(parts) != 4) || parts[2] != scope || (size != "" && size != parts[1]) {
			return nil, "", fmt.Errorf("resume with the original endpoint, page size and filters")
		}
		upstream, size = parts[0], parts[1]
		if _, ok := jamfpage.Requested(upstream, size); !ok {
			return nil, "", fmt.Errorf("invalid Jamf page cursor")
		}
		params["page"] = upstream
		// Older cursors held the size only. New cursors retain the exact wire keys.
		if len(parts) == 4 {
			if len(suppliedKeys) > 0 && parts[3] != wireKeys {
				return nil, "", fmt.Errorf("resume with the original page size parameter")
			}
			wireKeys = parts[3]
		}
		for _, key := range strings.Split(wireKeys, ",") {
			if !sizeKeys[key] {
				return nil, "", fmt.Errorf("invalid Jamf page size parameter")
			}
			params[key] = size
		}
	}
	window, ok := jamfpage.Requested(upstream, size)
	if !ok {
		return nil, "", nil
	}
	return &window, ":" + strconv.Itoa(window.Size) + ":" + scope + ":" + wireKeys, nil
}
