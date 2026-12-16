// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// tailEventWriter lets the same vendor poll produce a stream or a complete JSON result.
type tailEventWriter interface {
	Encode(any) error
}

type tailPollEvents []any

func (events *tailPollEvents) Encode(event any) error {
	*events = append(*events, event)
	return nil
}
