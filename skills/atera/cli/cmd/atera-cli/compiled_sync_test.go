// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"atera-pp-cli/internal/cliutil/testenv"
	"atera-pp-cli/internal/store"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
)

// Build the shipping CLI before isolating its configuration and data directories.
func compiledSync(t *testing.T, server *httptest.Server) (string, func(bool, ...string)) {
	t.Helper()
	home := t.TempDir()
	binary := filepath.Join(home, "atera-cli")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	testenv.Isolate(t)
	t.Setenv("ATERA_BASE_URL", server.URL)
	t.Setenv("ATERA_API_KEY", "fixture")
	dbPath := filepath.Join(home, "sync.db")
	return dbPath, func(success bool, args ...string) {
		t.Helper()
		args = append([]string{"sync", "--strict", "--concurrency", "1", "--db", dbPath}, args...)
		output, err := exec.Command(binary, args...).CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("%v: %v\n%s", args, err, output)
		}
	}
}

func syncAttempt(t *testing.T, path, resource string) (complete bool, watermark string) {
	t.Helper()
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.DB().QueryRow("SELECT last_attempt_complete,last_synced_at FROM sync_state WHERE resource_type=?", resource).Scan(&complete, &watermark)
	if err != nil {
		t.Fatal(err)
	}
	return complete, watermark
}

func TestCompiledSharedCustomerStoresSurvivePartialFullSync(t *testing.T) {
	var broken atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/customers":
			fmt.Fprint(w, `{"items":[{"CustomerID":7}]}`)
		case "/agents/customer/7", "/contracts/customer/7":
			field := "AgentID"
			if r.URL.Path == "/contracts/customer/7" {
				field = "ContractID"
			}
			if r.URL.Query().Get("page") == "2" {
				if broken.Load() {
					http.Error(w, "fixture unavailable", 400)
					return
				}
				fmt.Fprintf(w, `{"items":[{%q:202}],"nextLink":null}`, field)
			} else {
				fmt.Fprintf(w, `{"items":[{%q:201}],"nextLink":%q}`, field, r.URL.Path+"?page=2")
			}
		default:
			fmt.Fprint(w, `{"items":[]}`)
		}
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	run(true, "--full", "--resources", "customers")
	broken.Store(true)
	for _, resource := range []string{"contracts", "agents"} {
		walk := "customer-" + resource
		complete, previous := syncAttempt(t, path, walk)
		if !complete {
			t.Fatal(walk, " seed was incomplete")
		}
		run(false, "--full", "--resources", resource)
		assertSyncedRows(t, path, resource, "201", "202")
		complete, current := syncAttempt(t, path, walk)
		if complete || current != previous {
			t.Fatalf("%s partial walk: complete=%v watermark=%s, previously %s", walk, complete, current, previous)
		}
	}
}

func assertSyncedRows(t *testing.T, path, resource string, ids ...string) {
	t.Helper()
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, id := range ids {
		var count int
		err := db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type = ? AND id = ?", resource, id).Scan(&count)
		if err != nil || count != 1 {
			t.Errorf("stored %s/%s count = %d, error %v", resource, id, count, err)
		}
	}
}
