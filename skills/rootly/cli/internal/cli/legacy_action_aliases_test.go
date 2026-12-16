// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"strings"
	"testing"
)

func TestLegacyActionAliases(t *testing.T) {
	root := RootCmd()
	for alias, want := range map[string]string{
		"alerts acknowledge create":                  "POST /v1/alerts/{id}/acknowledge",
		"catalog-checklist-templates trigger create": "POST /v1/catalog_checklist_templates/{id}/trigger",
		"dashboard-panels duplicate create":          "POST /v1/dashboard_panels/{id}/duplicate",
		"dashboards duplicate create":                "POST /v1/dashboards/{id}/duplicate",
		"dashboards set-default create":              "POST /v1/dashboards/{id}/set_default",
		"email-addresses resend-verification create": "POST /v1/email_addresses/{id}/resend_verification",
		"email-addresses verify create":              "POST /v1/email_addresses/{id}/verify",
		"heartbeats ping create":                     "POST /v1/heartbeats/{heartbeat_id}/ping",
		"incidents add-subscribers create":           "POST /v1/incidents/{id}/add_subscribers",
		"incidents alerts create":                    "POST /v1/incidents/{incident_id}/alerts",
		"incidents assign-role-to-user create":       "POST /v1/incidents/{id}/assign_role_to_user",
		"meeting-recordings resume create":           "POST /v1/meeting_recordings/{id}/resume",
		"on-call-pay-reports regenerate create":      "POST /v1/on_call_pay_reports/{id}/regenerate",
		"retrospective-process-groups steps create":  "POST /v1/retrospective_process_groups/{retrospective_process_group_id}/steps",
		"retrospective-processes create":             "POST /v1/retrospective_processes",
		"retrospective-processes groups create":      "POST /v1/retrospective_processes/{retrospective_process_id}/groups",
	} {
		cmd, rest, err := root.Find(strings.Fields(alias))
		if err != nil || len(rest) != 0 {
			t.Errorf("%s: unresolved, %v", alias, err)
			continue
		}
		if got := cmd.Annotations["pp:method"] + " " + cmd.Annotations["pp:path"]; got != want {
			t.Errorf("%s resolves to %s, want %s", alias, got, want)
		}
	}
}
