// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"net/url"
	"strings"
)

// Pass generated paging controls through the client's query argument. The
// client uses the path as its rate-budget identity. The resolved authorization
// checks already saw the complete request, including these values.
func codeOrchPostPageQuery(path string, ep *codeOrchEndpoint, limitParam string) (string, map[string]string) {
	base, raw, ok := strings.Cut(path, "?")
	if !ok {
		return path, nil
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return path, nil
	}
	fixed := codeOrchEffectiveQuery(ep.Path, nil)
	controls := make(map[string]string)
	for _, binding := range ep.QueryParams {
		name := binding.WireName
		if name == "" || binding.QueryArray || fixed.Has(name) || len(values[name]) != 1 {
			continue
		}
		if name == ep.Page.CursorParam || name == limitParam {
			controls[name] = values.Get(name)
		}
	}
	if len(controls) == 0 {
		return path, nil
	}
	// Keep unrelated selectors, their escaping, order and duplicates intact.
	var kept []string
	for _, part := range strings.Split(raw, "&") {
		key, _, _ := strings.Cut(part, "=")
		key, _ = url.QueryUnescape(key)
		if _, moved := controls[key]; !moved {
			kept = append(kept, part)
		}
	}
	if len(kept) > 0 {
		base += "?" + strings.Join(kept, "&")
	}
	return base, controls
}
