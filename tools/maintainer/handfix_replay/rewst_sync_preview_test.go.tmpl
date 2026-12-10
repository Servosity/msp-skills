// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package rewstblackbox

import (
	"bytes"
	"encoding/json"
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
			var stdout, diagnostics bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &diagnostics
			err := cmd.Run()
			out := stdout.String() + diagnostics.String()
			wantSuccess := tc.auditPreview || tc.pagesPreview
			if wantSuccess && (!json.Valid(stdout.Bytes()) || !strings.Contains(diagnostics.String(), `"event":"sync_dryrun"`)) {
				t.Fatal("expected a JSON result on stdout and a sync preview event on stderr")
			}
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

func TestCompactTerminalSyncWarning(t *testing.T) {
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("sync sent %s %s with no orgId", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	vendor := &server{url: srv.URL, caFile: caFileFor(t, srv)}
	// The CLI records character-device stdout as a terminal before wrapping it.
	terminal, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	info, err := terminal.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		t.Fatalf("expected character-device stdout: %v, %v", info, err)
	}
	for _, mode := range []string{"live", "preview"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t, vendor, credEnv)
			args := []string{"sync", "--compact", "--resources", "permission-audit-log-lists", "--db", filepath.Join(e.home, "mirror.db")}
			if mode == "preview" {
				args = append(args, "--dry-run")
			}
			cmd := exec.CommandContext(t.Context(), bbCLI, args...)
			var diagnostics bytes.Buffer
			cmd.Env, cmd.Stdout, cmd.Stderr = e.env, terminal, &diagnostics
			count(&cliRuns, 1)
			if err := cmd.Run(); err == nil {
				t.Fatal("missing orgId succeeded")
			}
			var warnings int
			for _, line := range strings.Split(diagnostics.String(), "\n") {
				var event struct {
					Event, Resource, Reason string
					Keys                    []string
				}
				if json.Unmarshal([]byte(line), &event) == nil && event.Event == "sync_warning" && event.Resource == "permission-audit-log-lists" &&
					event.Reason == "missing_required_params" && len(event.Keys) == 1 && event.Keys[0] == "orgId" {
					warnings++
				}
			}
			if warnings != 1 {
				t.Fatalf("expected one structured missing-orgId warning: %s", diagnostics.String())
			}
			if mode == "preview" {
				entries, err := os.ReadDir(e.home)
				if err != nil || len(entries) != 1 || entries[0].Name() != "tmp" {
					t.Fatalf("preview changed home: %v, %v", entries, err)
				}
			}
		})
	}
}
