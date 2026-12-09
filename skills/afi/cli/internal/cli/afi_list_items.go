// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
)

// Afi's v1 list schemas make items and next_page_token optional. A token
// on an otherwise empty page still belongs to the same tenant's walk.
func afiListItems(data json.RawMessage) (json.RawMessage, error) {
	var page map[string]json.RawMessage
	if err := json.Unmarshal(data, &page); err != nil || page == nil {
		return nil, fmt.Errorf("expected an Afi list page")
	}
	raw, tokenPresent := page["next_page_token"]
	if tokenPresent {
		var token string
		if isJSONNull(raw) || json.Unmarshal(raw, &token) != nil {
			return nil, fmt.Errorf("next_page_token must be a string")
		}
	}
	if items, present := page["items"]; present {
		if !isJSONArray(items) {
			return nil, fmt.Errorf("items must be an array")
		}
		return data, nil
	}
	if len(page) != 0 && !(len(page) == 1 && tokenPresent) {
		return nil, fmt.Errorf("expected items in the Afi list response")
	}
	page["items"] = json.RawMessage("[]")
	return json.Marshal(page)
}
