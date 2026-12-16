// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"halopsa-pp-cli/internal/cliutil"
	"path/filepath"
	"strings"

	"halopsa-pp-cli/internal/mcp/bound"
)

// Keep the decision the caller needs at the top level, including when a
// request body, path parameter or query exceeds the MCP response budget.
func haloConfirmationPreview(ep *codeOrchEndpoint, params, preview map[string]any) (string, error) {
	if ep.Multipart {
		fields := make(map[string]any, len(params))
		for key, value := range params {
			fields[key] = value
		}
		for _, field := range ep.FileParams {
			data, ok := fields[field].(string)
			if !ok {
				continue
			}
			hint, _ := fields[field+"_filename"].(string)
			info := map[string]any{"filename": mcpUploadFileName(field, hint)}
			if strings.TrimSpace(cliutil.EnvOverride(mcpUploadRootEnvVar)) == "" {
				info["base64_bytes"] = len(strings.TrimSpace(data))
			} else {
				info["filename"] = mcpUploadFileName(field, filepath.Base(data))
			}
			fields[field] = info
			delete(fields, field+"_filename")
		}
		preview["body"] = fields
	}
	for _, field := range []string{"body", "query", "path"} {
		raw, err := json.Marshal(preview)
		if err != nil {
			return "", err
		}
		if len(raw) <= bound.MaxBytes {
			return string(raw), nil
		}
		delete(preview, field)
		preview["_pp_truncated"] = true
	}
	return bound.JSON(preview)
}
