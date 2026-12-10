// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestHistoricalPurchaseOrderFlagsUseTheCurrentBindings(t *testing.T) {
	root := RootCmd()
	for _, tc := range []struct {
		path         []string
		old, current string
	}{
		{[]string{"islonline", "create"}, "createdfrompurchaseorder-create-invoice", "source-po-create-invoice"},
		{[]string{"islonline", "create"}, "createdfrompurchaseorder-supplierorder-totals-non-optional-non-recurring-sub-total-converted", "source-po-po-totals-required-one-time-subtotal-converted"},
	} {
		cmd, _, err := root.Find(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		old, cur := cmd.Flags().Lookup(tc.old), cmd.Flags().Lookup(tc.current)
		if cur == nil || old != cur {
			t.Errorf("%s failed to resolve to %s", tc.old, tc.current)
		}
	}
}
