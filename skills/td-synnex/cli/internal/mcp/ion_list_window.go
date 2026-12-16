// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"td-synnex-pp-cli/internal/ionpage"
)

func ionSubscriptionWindow(origin, identity, path string, params map[string]string, explicit map[string]any, cursor, upstream string) (*ionpage.Window, string, error) {
	filter := make(map[string]string, len(params))
	for key, value := range params {
		if key != ionpage.Limit && key != ionpage.Offset {
			filter[key] = value
		}
	}
	contextJSON, err := json.Marshal([]any{origin, identity, path, filter})
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(contextJSON)
	scope := hex.EncodeToString(digest[:16])
	if cursor != "" {
		parts := strings.Split(upstream, ":")
		if len(parts) != 3 || parts[2] != scope {
			return nil, "", fmt.Errorf("resume with the original subscription account and filters")
		}
		for key, value := range map[string]string{ionpage.Offset: parts[0], ionpage.Limit: parts[1]} {
			if _, given := explicit[key]; given && params[key] != value {
				return nil, "", fmt.Errorf("resume with the original subscription page window")
			}
			params[key] = value
		}
	}
	w, ok := ionpage.Requested(params)
	if !ok {
		if cursor != "" {
			return nil, "", fmt.Errorf("invalid subscription cursor")
		}
		return nil, "", nil
	}
	return &w, ":" + strconv.Itoa(w.Size) + ":" + scope, nil
}
