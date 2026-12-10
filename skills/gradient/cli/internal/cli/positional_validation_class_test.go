// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"github.com/spf13/cobra"
	"testing"
)

func TestCobraPositionalIsUsageError(t *testing.T) {
	root := &cobra.Command{Use: "example"}
	child := &cobra.Command{Use: "report NAME", Args: cobra.ExactArgs(1), Run: func(*cobra.Command, []string) {}}
	root.AddCommand(child)
	wrapPositionalUsageErrors(root)
	if err := child.ValidateArgs(nil); err == nil || ExitCode(err) != 2 {
		t.Fatalf("invalid argument count returned %v", err)
	}
	if err := child.ValidateArgs([]string{"name"}); err != nil {
		t.Fatal(err)
	}
}
