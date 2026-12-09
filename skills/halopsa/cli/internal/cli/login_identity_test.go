// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"halopsa-pp-cli/internal/cliutil"
	"halopsa-pp-cli/internal/config"
)

func TestOpaqueBearersDoNotAdoptUnknownStores(t *testing.T) {
	dir := t.TempDir()
	unscoped := filepath.Join(dir, "data.db")
	write := func(p, v string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(unscoped, "unassigned fixture")
	cfg := config.Config{BaseURL: "https://halo.example.test/api", HalopsaTenant: "tenant", HalopsaDomain: "example.test", HalopsaScope: "all"}
	prior := "base_url=" + cfg.BaseURL + "\ntenant=tenant\ndomain=example.test\nscope=all"
	shared := filepath.Join(dir, "data-"+hashDefaultDBScope(prior)+".db")
	write(shared, "unassigned routing-only fixture")
	t.Cleanup(func() { setDefaultDBScopeIdentity("", "") })
	paths := map[string]bool{}
	for _, bearer := range []string{"fixture-one", "fixture-two"} {
		cfg.AccessToken = bearer
		setDefaultDBScopeIdentity(cfg.StoreScopeCredential(), cfg.StoreScopeLegacyCredential(), cfg.PreviousStoreScopeCredential())
		path := defaultDBPathInDir(dir)
		if path == shared || path == unscoped || paths[path] {
			t.Fatal("bearer selected an unassigned or shared store")
		}
		paths[path] = true
	}
	if _, err := os.Stat(unscoped + ".owner"); !os.IsNotExist(err) {
		t.Fatal("created an owner for an unassigned store")
	}
	write(unscoped+".owner", hashDefaultDBScope(cfg.StoreScopeCredential()))
	if got := defaultDBPathInDir(dir); got != unscoped {
		t.Fatal("lost known owner")
	}
}

func TestOriginMismatchOmittedFromAuthStatusAndWarning(t *testing.T) {
	root := t.TempDir()
	restore, err := cliutil.SetHomeOverride(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	for _, k := range []string{"HALOPSA_CONFIG", "HALOPSA_BASE_URL", "HALOPSA_CLIENT_ID", "HALOPSA_CLIENT_SECRET", "HALOPSA_TOKEN", "HALOPSA_HOME"} {
		t.Setenv(k, "")
	}
	path := filepath.Join(root, "profile", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := cliutil.AtomicWritePrivateFile(path, []byte("base_url = \"https://target.example.test/fixture-target?key=fixture-query\"\n"), 0600, 0700); err != nil {
		t.Fatal(err)
	}
	global := &cliutil.Credentials{BaseURL: "https://fixture-user@issued.example.test/fixture-issued?key=fixture-origin", AccessToken: "fixture-access"}
	if err := cliutil.SaveCredentials(global); err != nil {
		t.Fatal(err)
	}
	warnings, err := os.CreateTemp(root, "warnings")
	if err != nil {
		t.Fatal(err)
	}
	defer warnings.Close()
	original := os.Stderr
	os.Stderr = warnings
	defer func() { os.Stderr = original }()
	for _, asJSON := range []bool{false, true} {
		var out bytes.Buffer
		cmd := newAuthStatusCmd(&rootFlags{configPath: path, asJSON: asJSON})
		cmd.SetOut(&out)
		if err := cmd.RunE(cmd, nil); err == nil {
			t.Fatal("mismatched login accepted")
		}
		if !strings.Contains(out.String(), "different server") || strings.Contains(out.String(), "fixture-") {
			t.Fatal("auth status diagnostic included origin material or omitted the refusal")
		}
	}
	data, err := os.ReadFile(warnings.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "different server") || strings.Contains(string(data), "fixture-") {
		t.Fatal("warning included origin material or omitted the refusal")
	}
}
