// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"github.com/spf13/pflag"
	"strings"
)

// The previous CLI used full purchase-order paths for these nested body flags.
// The MCP property limit only changes their public spelling. Cobra resolves the
// original flag spellings to the same bindings before parsing user input.
func haloLegacyFlagName(_ *pflag.FlagSet, name string) pflag.NormalizedName {
	if strings.HasPrefix(name, "createdfrompurchaseorder-") {
		name = "source-po-" + strings.TrimPrefix(name, "createdfrompurchaseorder-")
	}
	if strings.HasPrefix(name, "supplierorder-totals-") || strings.HasPrefix(name, "source-po-supplierorder-totals-") {
		name = strings.Replace(name, "supplierorder-totals-", "po-totals-", 1)
	}
	if strings.HasPrefix(name, "invoice-totals-") || strings.HasPrefix(name, "po-totals-") || strings.HasPrefix(name, "source-po-po-totals-") {
		name = strings.Replace(name, "non-optional-non-recurring-sub-total-converted", "required-one-time-subtotal-converted", 1)
		name = strings.Replace(name, "non-optional-non-recurring-tax-total-converted", "required-one-time-tax-converted", 1)
	}
	return pflag.NormalizedName(name)
}
