// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"slices"
	"testing"
)

func TestVariadicPositionalsPreserveItemBoundaries(t *testing.T) {
	args := map[string]any{"names": []any{"one", "two words"}}
	spec := []positionalArg{{InputName: "names", Variadic: true}}
	got, err := positionalArgsFromMCP(args, spec, true, nil)
	if err != nil || !slices.Equal(got, []string{"one", "two words"}) {
		t.Fatalf("positionals = %q, err = %v", got, err)
	}
}
