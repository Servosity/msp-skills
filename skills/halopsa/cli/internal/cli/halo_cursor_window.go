// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

// Store the actual lower bound and progress in one checkpoint write. A legacy
// raw cursor cannot identify its window, so its first walk after upgrade restarts.
type haloCursorWindow struct {
	Token    string `json:"token"`
	Since    string `json:"since"`
	Seen     int    `json:"seen"`
	Expected int    `json:"expected"`
}

func (window haloCursorWindow) checkpoint(token string) string {
	if token == "" {
		return ""
	}
	window.Token = token
	raw, _ := json.Marshal(window)
	return string(raw)
}

func resumeHaloCursor(raw, since string) haloCursorWindow {
	var saved haloCursorWindow
	if json.Unmarshal([]byte(raw), &saved) == nil && saved.Since == since && saved.Token != "" && saved.Seen >= 0 && saved.Expected >= 0 {
		return saved
	}
	return haloCursorWindow{Since: since}
}
