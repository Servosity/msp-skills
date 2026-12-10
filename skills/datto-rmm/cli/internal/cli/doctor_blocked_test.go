// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestDoctorBlockedHealthGate(t *testing.T) {
	vendor := looksLikeDoctorInterstitial([]byte("<html><title>Just a moment</title></html>"))
	if vendor != "Cloudflare" || looksLikeDoctorInterstitial([]byte("<html><title>Service home</title></html>")) != "" {
		t.Fatal("unexpected reachability classification")
	}
	for _, status := range []int{0, 403} {
		row := doctorBlockedSection(vendor, status)
		if row["status"] != "error" || doctorExitForFailOn("error", map[string]any{"api": row}) == nil {
			t.Fatalf("challenge should fail the health gate: %v", row)
		}
	}
}
