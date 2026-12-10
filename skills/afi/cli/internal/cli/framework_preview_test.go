// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDoctorChallengeTransport(t *testing.T) {
	withTempLearnHome(t)
	t.Setenv("AFI_API_KEY", "")
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("<html><title>Just a moment</title></html>"))
		}))
		t.Setenv("AFI_BASE_URL", srv.URL)
		out, _, err := runRootArgs(t, "doctor", "--json", "--fail-on", "error")
		srv.Close()
		var report struct {
			API struct{ Status, Detail string }
		}
		if err == nil || json.Unmarshal([]byte(out), &report) != nil || report.API.Status != "error" || !strings.Contains(report.API.Detail, "Cloudflare") {
			t.Fatalf("HTTP %d: %v, api=%+v", status, err, report.API)
		}
	}
}

func TestExportPreviewPreservesOutput(t *testing.T) {
	withTempLearnHome(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	t.Setenv("AFI_BASE_URL", srv.URL)
	t.Setenv("AFI_API_KEY", "")
	dest := filepath.Join(t.TempDir(), "existing.jsonl")
	if err := os.WriteFile(dest, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := runRootArgs(t, "export", "applications", "--output", dest, "--dry-run", "--json")
	var result struct {
		DryRun bool `json:"dry_run"`
	}
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || !result.DryRun {
		t.Fatalf("expected an export preview: %v, %q", err, out)
	}
	saved, err := os.ReadFile(dest)
	if err != nil || string(saved) != "keep\n" || calls.Load() != 0 {
		t.Fatalf("preview made %d requests, output %q: %v", calls.Load(), saved, err)
	}
}

func TestTailSingleJSONPoll(t *testing.T) {
	withTempLearnHome(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"first"},{"id":"second"}]`))
	}))
	defer srv.Close()
	t.Setenv("AFI_BASE_URL", srv.URL)
	t.Setenv("AFI_API_KEY", "")
	out, _, err := runRootArgs(t, "tail", "applications", "--follow=false", "--json")
	var rows []struct{ ID string }
	if err != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 2 || rows[0].ID != "first" || rows[1].ID != "second" || calls.Load() != 1 {
		t.Fatalf("one poll returned %q with error %v after %d requests", out, err, calls.Load())
	}
}
