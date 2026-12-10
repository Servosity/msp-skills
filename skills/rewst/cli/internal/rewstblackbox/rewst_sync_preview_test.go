// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package rewstblackbox

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncPreviewRequiresOrgID(t *testing.T) {
	const resource = "permission-audit-log-lists"
	const orgID = "fixture-org-17"
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("preview sent %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	vendor := &server{url: srv.URL, caFile: caFileFor(t, srv)}
	for _, tc := range []struct {
		name, resources                  string
		params                           []string
		warn, auditPreview, pagesPreview bool
	}{
		{name: "missing", resources: resource, warn: true},
		{name: "blank override", resources: resource, params: []string{"--global-param", "orgId=" + orgID, "--resource-param", resource + ":orgId= "}, warn: true},
		{name: "flat", resources: resource, params: []string{"--param", "orgId=" + orgID}, auditPreview: true},
		{name: "global", resources: resource, params: []string{"--global-param", "orgId=" + orgID}, auditPreview: true},
		{name: "resource", resources: resource, params: []string{"--resource-param", resource + ":orgId=" + orgID}, auditPreview: true},
		{name: "mixed", resources: resource + ",pages", warn: true, pagesPreview: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, vendor, credEnv)
			args := []string{"sync", "--dry-run", "--json", "--resources", tc.resources, "--db", filepath.Join(e.home, "mirror.db")}
			cmd := exec.CommandContext(t.Context(), bbCLI, append(args, tc.params...)...)
			cmd.Env = e.env
			count(&cliRuns, 1)
			b, err := cmd.CombinedOutput()
			out := string(b)
			wantSuccess := tc.auditPreview || tc.pagesPreview
			if (err == nil) != wantSuccess || strings.Contains(out, bbToken) {
				t.Fatalf("unexpected preview exit or credential disclosure: %v", err)
			}
			if strings.Contains(out, `"reason":"missing_required_params"`) != tc.warn ||
				strings.Contains(out, `"keys":["orgId"]`) != tc.warn ||
				strings.Contains(out, `"event":"sync_dryrun","resource":"permission-audit-log-lists"`) != tc.auditPreview ||
				strings.Contains(out, `"event":"sync_dryrun","resource":"pages"`) != tc.pagesPreview ||
				strings.Contains(out, "/graphql") != wantSuccess ||
				strings.Contains(out, orgID) != tc.auditPreview {
				t.Fatalf("unexpected warning or request preview:\n%s", out)
			}
			entries, err := os.ReadDir(e.home)
			if err != nil || len(entries) != 1 || entries[0].Name() != "tmp" {
				t.Fatalf("preview changed home: %v, %v", entries, err)
			}
		})
	}
}
