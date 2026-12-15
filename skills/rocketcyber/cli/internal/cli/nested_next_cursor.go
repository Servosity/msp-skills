// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

// cursorFromNextObject reads a cursor from a "next" object inside a
// pagination wrapper: the request's own cursor param name first ("after"),
// then the common cursor names, then the object's "link" URL. A "next" that
// is a string is left to findCursorInMap and the URL followers.
func cursorFromNextObject(wrapper map[string]json.RawMessage, cursorParam string, cursorKeys []string) string {
	raw, ok := wrapper["next"]
	if !ok {
		return ""
	}
	var next map[string]json.RawMessage
	if json.Unmarshal(raw, &next) != nil {
		return ""
	}
	if cursorParam != "" {
		if v, ok := next[cursorParam]; ok {
			if c := cursorValue(v); c != "" {
				return c
			}
		}
	}
	if c := findCursorInMap(next, cursorKeys); c != "" {
		return c
	}
	for _, key := range []string{"link", "href", "url"} {
		if v, ok := next[key]; ok {
			var link string
			if json.Unmarshal(v, &link) == nil && isFollowableNextURL(link) {
				if c := cursorFromNextURL(link, cursorParam); c != "" {
					return c
				}
			}
		}
	}
	return ""
}
