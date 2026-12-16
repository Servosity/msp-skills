// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import "testing"

func TestLegacyProfileStoreWindowsSecurity(t *testing.T) {
	const owner = "S-1-5-21-1-2-3-1001"
	for _, tc := range []struct {
		name string
		sddl string
		want bool
	}{
		{"private", "O:" + owner + "D:P(A;;FA;;;" + owner + ")", true},
		{"foreign owner", "O:S-1-5-21-1-2-3-1002D:P(A;;FA;;;" + owner + ")", false},
		{"broad write", "O:" + owner + "D:P(A;;FW;;;WD)", false},
		{"null DACL", "O:" + owner + "D:NO_ACCESS_CONTROL", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := evalCredsSecurity(tc.sddl, owner); (err == nil) != tc.want {
				t.Fatalf("allowed=%v, want %v: %v", err == nil, tc.want, err)
			}
		})
	}
}
