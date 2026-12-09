// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"encoding/json"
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

func TestPositionalInputRepresentations(t *testing.T) {
	type count uint64
	type measurements []float32
	var wire map[string]any
	if err := json.Unmarshal([]byte(`{"names":["one","two words"]}`), &wire); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value any
		want  []string
	}{
		{wire["names"], []string{"one", "two words"}},
		{[]string{"one", "two words"}, []string{"one", "two words"}},
		{[3]count{1, 2, ^count(0)}, []string{"1", "2", "18446744073709551615"}},
		{measurements{1.2, 3.4}, []string{"1.2", "3.4"}},
		{[]any{nil, " ", true, false, json.Number("1.0"), int16(8), uintptr(9)}, []string{"true", "false", "1.0", "8", "9"}},
	} {
		got, err := positionalArgsFromMCP(map[string]any{"names": tc.value}, []positionalArg{{InputName: "names", Variadic: true}}, true, nil)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("positional %T = %q, err = %v, want %q", tc.value, got, err, tc.want)
		}
	}
	for _, value := range []any{map[int]string{1: "value"}, []byte("text"), json.RawMessage(`["word"]`), []any{[]string{"nested"}}, &[]string{"name"}} {
		if _, err := positionalTexts(positionalArg{InputName: "names", Variadic: true}, value); err == nil {
			t.Errorf("accepted unsupported positional type %T", value)
		}
	}
}
