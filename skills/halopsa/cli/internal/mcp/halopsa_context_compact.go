// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Hand-written (4.34.0 reprint). Not generated.

package mcp

import "strings"

// withoutFillerResourceDescriptions drops the per-resource "Manage <name>"
// filler from the context tool's resource map. halopsa has 400+ resources, and
// the filler alone pushed the context past bound.MaxBytes, so press 4.34.0
// returned agents a truncated preview instead of the map. The filler says
// nothing the name does not, so dropping only that exact text loses nothing; a
// resource with a real description keeps it.
func withoutFillerResourceDescriptions(v any) any {
	resources, ok := v.([]map[string]any)
	if !ok {
		return v
	}
	for _, r := range resources {
		name, _ := r["name"].(string)
		desc, _ := r["description"].(string)
		if desc == "Manage "+strings.ReplaceAll(name, "-", " ") || desc == "Manage "+name {
			delete(r, "description")
		}
	}
	return resources
}
