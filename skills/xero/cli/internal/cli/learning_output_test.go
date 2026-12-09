// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/spf13/cobra"
)

func TestLearningDisabledOutput(t *testing.T) {
	flags := &rootFlags{noLearn: true, asJSON: true}
	for _, cmd := range []*cobra.Command{newTeachCmd(flags, nil), newTeachPlaybookCmd(flags, nil), newPlaybookAmendCmd(flags, nil)} {
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var row struct{ Disabled bool }
		if err := json.Unmarshal(out.Bytes(), &row); err != nil || !row.Disabled {
			t.Fatalf("%s: expected a single disabled JSON result, got %q", cmd.Name(), out.String())
		}
	}
}
