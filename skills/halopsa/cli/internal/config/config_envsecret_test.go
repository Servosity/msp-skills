package config

import (
	"halopsa-pp-cli/internal/cliutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Issue #266: OAuth client credentials that reached the process through the
// environment must never be copied into the on-disk config, while credentials
// the caller typed on `auth login` still must be. Persistence is decided by
// declared provenance (MarkCredentialsExplicit), not by comparing values --
// the two cases can carry identical strings, and `auth login` trims its env
// fallback while Load does not, so a padded variable would compare unequal to
// itself. Each test below fails if that guarantee regresses.

func loadWithEnvCreds(t *testing.T, envSecret string) (*Config, string) {
	t.Helper()
	root := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(v, filepath.Join(root, strings.ToLower(v)))
	}
	path := filepath.Join(root, "config.toml")
	t.Setenv("HALOPSA_CONFIG", path)
	t.Setenv("HALOPSA_CLIENT_ID", "env-id")
	t.Setenv("HALOPSA_CLIENT_SECRET", envSecret)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg, path
}

// savedConfig returns everything this test's Load/Save wrote anywhere under
// its isolated root (config.toml and press 4.34.0's separate credentials file
// alike), so "not persisted" means not on disk at all.
func savedConfig(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	credsPath, err := cliutil.CredentialsFilePathForConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	creds, err := os.ReadFile(credsPath)
	if err != nil {
		t.Fatal(err)
	}
	// Credentials belong in the private sidecar alone. Scan both files for
	// environment-derived input so moving a leak between them fails the test.
	if strings.Contains(string(b), "client_id") || strings.Contains(string(b), "client_secret") || strings.Contains(string(b), "access_token") {
		t.Fatal("ordinary settings contain credential fields")
	}
	return string(b) + "\n" + string(creds)
}

// The reported defect: a token mint on an ordinary authenticated command wrote
// the env-supplied credentials to disk.
func TestEnvClientCredentialsAreNotPersisted(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "env-secret")
	if !cfg.envOverrides["ClientSecret"] {
		t.Fatal("precondition: Load did not mark ClientSecret as an env override")
	}

	if err := cfg.SaveTokens(cfg.ClientID, cfg.ClientSecret, "minted-token", "", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}

	got := savedConfig(t, path)
	for _, secret := range []string{"env-secret", "env-id"} {
		if strings.Contains(got, secret) {
			t.Errorf("env-supplied %q was written to disk:\n%s", secret, got)
		}
	}
	if !strings.Contains(got, "minted-token") {
		t.Errorf("the minted access token should still be cached:\n%s", got)
	}
}

// `auth login` with no flags resolves the credentials from the environment and
// trims them. The trimmed value differs from what Load stored, so a value
// comparison would treat it as caller-supplied and persist it.
func TestTrimmedEnvCredentialsAreNotPersisted(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "  env-secret  ")

	// No flags were given, so nothing is declared explicit.
	cfg.MarkCredentialsExplicit(false, false)
	if err := cfg.SaveTokens(strings.TrimSpace(cfg.ClientID), strings.TrimSpace(cfg.ClientSecret), "minted-token", "", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}

	if got := savedConfig(t, path); strings.Contains(got, "env-secret") {
		t.Errorf("a whitespace-padded env secret reached disk once trimmed:\n%s", got)
	}
}

// The other direction: an explicit `auth login --client-id/--client-secret`
// must still be stored.
func TestExplicitLoginCredentialsStillPersist(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "env-secret")

	cfg.MarkCredentialsExplicit(true, true)
	if err := cfg.SaveTokens("flag-id", "flag-secret", "minted-token", "", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}

	got := savedConfig(t, path)
	for _, want := range []string{"flag-id", "flag-secret"} {
		if !strings.Contains(got, want) {
			t.Errorf("explicit credential %q was not persisted:\n%s", want, got)
		}
	}
	if strings.Contains(got, "env-secret") {
		t.Errorf("env-supplied secret leaked alongside the explicit one:\n%s", got)
	}
}

// An explicit flag whose value happens to equal the environment's is still
// explicit -- `auth login --client-secret "$SECRET"` must persist, or the CLI
// cannot re-mint once the variable is gone.
func TestExplicitFlagEqualToEnvStillPersists(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "env-secret")

	cfg.MarkCredentialsExplicit(true, true)
	if err := cfg.SaveTokens("env-id", "env-secret", "minted-token", "", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}

	got := savedConfig(t, path)
	for _, want := range []string{"env-id", "env-secret"} {
		if !strings.Contains(got, want) {
			t.Errorf("explicitly passed credential %q was dropped:\n%s", want, got)
		}
	}
}

// Provenance is per field: --client-id alone stores the ID and leaves the
// env-supplied secret off disk.
func TestPartialExplicitCredentials(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "env-secret")

	cfg.MarkCredentialsExplicit(true, false)
	if err := cfg.SaveTokens("flag-id", cfg.ClientSecret, "minted-token", "", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}

	got := savedConfig(t, path)
	if !strings.Contains(got, "flag-id") {
		t.Errorf("explicit client ID was not persisted:\n%s", got)
	}
	if strings.Contains(got, "env-secret") {
		t.Errorf("env-supplied secret was persisted:\n%s", got)
	}
}

func TestRepeatedTokenSavesPreserveSidecarClient(t *testing.T) {
	cfg, path := loadWithEnvCreds(t, "environment-value")
	cfg.MarkCredentialsExplicit(true, true)
	if err := cfg.SaveTokens("saved-id", "saved-value", "initial", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"first", "second"} {
		if err := cfg.SaveTokens(cfg.ClientID, cfg.ClientSecret, v, "", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	side, ok, err := cliutil.LoadCredentialsForConfig(path)
	if err != nil || !ok || side.ClientID != "saved-id" || side.ClientSecret != "saved-value" || side.AccessToken != "second" {
		t.Fatal("stored client did not survive consecutive saves", err)
	}
}

func TestProfileLogoutAndRefreshStayWithActiveLogin(t *testing.T) {
	isolateCredentials(t)
	root := t.TempDir()
	path := filepath.Join(root, "profile.toml")
	const base = "https://example.test/api"
	if err := os.WriteFile(path, []byte("base_url = \""+base+"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	lockOwnerOnly(t, path)
	if err := cliutil.SaveCredentials(&cliutil.Credentials{BaseURL: base, RefreshToken: "global-refresh", AccessToken: "global-access"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.RefreshToken != "global-refresh" {
		t.Fatal("missing global fallback", err)
	}
	stale := *cfg
	if err := cfg.ClearTokens(); err != nil {
		t.Fatal(err)
	}
	if err := stale.SaveMintedToken(stale.MintLogin(), "old-id", "old-value", "late-mint", time.Time{}); err == nil {
		t.Fatal("late mint persisted after logout")
	}
	fresh, err := Load(path)
	if err != nil || fresh.RefreshToken != "" || fresh.AccessToken != "" {
		t.Fatal("logout allowed fallback", err)
	}
	if err := cfg.WithOAuthRefreshLock("global-refresh", func(_ []*cliutil.Credentials, _ func() error, _ func(string) error) error {
		t.Fatal("stale refresh after logout")
		return nil
	}); err == nil {
		t.Fatal("logged-out refresh was allowed")
	}
	global, ok, err := cliutil.LoadCredentials()
	if err != nil || !ok || global.RefreshToken != "global-refresh" {
		t.Fatal("logout changed separate global login", err)
	}
	if err := os.WriteFile(path, []byte("base_url = \""+base+"\"\naccess_token = \"profile-access\"\nrefresh_token = \"profile-refresh\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := cfg.oauthRefreshSources("")
	if err != nil || len(sources) != 1 {
		t.Fatal("unrelated global login entered refresh sources", err)
	}
	before := cfg.StoreScopeCredential()
	cfg.StageOAuthTokens("", "", "new-access", "new-refresh", time.Time{})
	if got := cfg.StoreScopeCredential(); got != before {
		t.Fatal("rotation changed store identity")
	}
}

func TestMintLeavesReplacementLoginIntact(t *testing.T) {
	isolateCredentials(t)
	t.Setenv(NoConfigWriteEnv, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "a.toml")
	other := filepath.Join(dir, "b.toml") // shares a sidecar with a.toml
	load := func(p string) *Config {
		t.Helper()
		cfg, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	first := load(path)
	if err := first.SaveTokens("client-a", "fixture-a", "access-a", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	started := first.MintLogin()
	old := load(path)
	peer := load(other)
	if err := first.ClearTokens(); err != nil {
		t.Fatal(err)
	}
	afterLogout := load(path)
	fresh := load(path)
	if err := fresh.SaveTokens("client-b", "fixture-b", "access-b", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := fresh.SaveMintedToken(started, "client-a", "fixture-a", "late", time.Time{}); err == nil {
		t.Fatal("a completed request was rebound to the replacement login in memory")
	}
	for _, stale := range []*Config{old, peer, afterLogout} {
		if err := stale.SaveMintedToken(stale.MintLogin(), "client-a", "fixture-a", "stale", time.Time{}); err == nil {
			t.Fatal("stale automatic mint accepted")
		}
	}
	if got := load(path); got.ClientID != "client-b" || got.AccessToken != "access-b" {
		t.Fatal("replacement login changed")
	}
	if err := fresh.SaveMintedToken(fresh.MintLogin(), "client-b", "fixture-b", "renewed-b", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if got := load(path); got.AccessToken != "renewed-b" || got.LoginGeneration != fresh.LoginGeneration {
		t.Fatal("current login could not renew")
	}
}

func TestAmbientClientPairDoesNotIdentifyOpaqueBearer(t *testing.T) {
	isolateCredentials(t)
	t.Setenv(NoConfigWriteEnv, "")
	t.Setenv("HALOPSA_CLIENT_ID", "ambient-id")
	t.Setenv("HALOPSA_CLIENT_SECRET", "ambient-fixture")
	t.Setenv("HALOPSA_TENANT", "shared-tenant")
	path := filepath.Join(t.TempDir(), "profile.toml")
	previous := ""
	for _, token := range []string{"saved-one", "saved-two"} {
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.SaveTokens("", "", token, "", time.Time{}); err != nil {
			t.Fatal(err)
		}
		current, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		scope := current.StoreScopeCredential()
		if scope == "" || scope == previous {
			t.Fatal("ambient pair merged two opaque logins")
		}
		previous = scope
	}
}

func TestMintRevalidatesBorrowedGlobalLogin(t *testing.T) {
	for _, scenario := range []string{"unchanged", "global renewal", "global logout", "global replacement", "legacy unchanged", "legacy replacement", "destination replacement", "inline replacement", "memory-only replacement"} {
		t.Run(scenario, func(t *testing.T) {
			isolateCredentials(t)
			t.Setenv("HALOPSA_CONFIG", "")
			t.Setenv(NoConfigWriteEnv, "")
			const base = "https://fixture.example.test/api"
			global, err := Load("")
			if err != nil {
				t.Fatal(err)
			}
			global.BaseURL = base
			if strings.HasPrefix(scenario, "legacy") {
				err = cliutil.SaveCredentials(&cliutil.Credentials{BaseURL: base, ClientID: "client-a", ClientSecret: "fixture-a", AccessToken: "first"})
			} else {
				err = global.SaveTokens("client-a", "fixture-a", "first", "", time.Time{})
			}
			if err != nil {
				t.Fatal(err)
			}

			path := filepath.Join(t.TempDir(), "profile.toml")
			if err := cliutil.AtomicWritePrivateFile(path, []byte("base_url = \""+base+"\"\n"), 0600, 0700); err != nil {
				t.Fatal(err)
			}
			profile, err := Load(path)
			if err != nil || profile.AccessToken != "first" || profile.borrowed == nil {
				t.Fatal("profile did not borrow the global login", err)
			}
			start := profile.MintLogin()
			wantSuccess := false
			switch scenario {
			case "unchanged", "legacy unchanged":
				wantSuccess = true
			case "global renewal":
				err = global.SaveMintedToken(global.MintLogin(), "client-a", "fixture-a", "renewed", time.Time{})
				wantSuccess = true
			case "global logout":
				err = global.ClearTokens()
			case "global replacement", "memory-only replacement":
				err = global.SaveTokens("client-a", "fixture-a", "fresh-login", "", time.Time{})
				if scenario == "memory-only replacement" {
					t.Setenv(NoConfigWriteEnv, "1")
				}
			case "legacy replacement":
				err = cliutil.SaveCredentials(&cliutil.Credentials{BaseURL: base, ClientID: "client-a", ClientSecret: "fixture-a", AccessToken: "other-legacy"})
			case "inline replacement":
				err = cliutil.AtomicWritePrivateFile(path, []byte("base_url = \""+base+"\"\naccess_token = \"inline-login\"\n"), 0600, 0700)
			case "destination replacement":
				err = cliutil.SaveExplicitCredentials(start.borrowed.destination, &cliutil.Credentials{AccessToken: "local-login"})
			}
			if err != nil {
				t.Fatal(err)
			}
			err = profile.SaveMintedToken(start, "client-a", "fixture-a", "profile-mint", time.Time{})
			if (err == nil) != wantSuccess {
				t.Fatalf("mint success = %v, want %v (%v)", err == nil, wantSuccess, err)
			}
			saved, present, err := cliutil.LoadCredentialsForConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case wantSuccess:
				if !present || saved.AccessToken != "profile-mint" || profile.borrowed != nil || saved.LoginGeneration == "" {
					t.Fatal("profile renewal did not become a local login")
				}
				if global.LoginGeneration != "" && saved.LoginGeneration != global.LoginGeneration {
					t.Fatal("promotion changed the verified login generation")
				}
				if err := global.ClearTokens(); err != nil {
					t.Fatal(err)
				}
				if err := profile.SaveMintedToken(profile.MintLogin(), "client-a", "fixture-a", "local-renewal", time.Time{}); err != nil {
					t.Fatal("independent profile renewal failed", err)
				}
			case scenario == "inline replacement":
				latest, err := Load(path)
				if err != nil || present || latest.AccessToken != "inline-login" {
					t.Fatal("replacement inline login changed", err)
				}
			case scenario == "destination replacement":
				if !present || saved.AccessToken != "local-login" {
					t.Fatal("replaced profile login was overwritten")
				}
			default:
				if present || profile.AccessToken != "first" {
					t.Fatal("superseded mint updated profile credentials")
				}
			}
		})
	}
}

func TestBorrowedMintWaitsForGlobalWriter(t *testing.T) {
	isolateCredentials(t)
	t.Setenv("HALOPSA_CONFIG", "")
	t.Setenv(NoConfigWriteEnv, "")
	const base = "https://fixture.example.test/api"
	source := &cliutil.Credentials{BaseURL: base, ClientID: "fixture-client", ClientSecret: "fixture-value", LoginGeneration: "first-login"}
	if err := cliutil.SaveCredentials(source); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profile.toml")
	if err := cliutil.AtomicWritePrivateFile(path, []byte("base_url = \""+base+"\"\n"), 0600, 0700); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.borrowed == nil {
		t.Fatal("missing borrowed login", err)
	}
	start := cfg.MintLogin()
	ready := make(chan struct{})
	done := make(chan error, 1)
	credentialSaveBeforeLockHook = func() { close(ready) }
	defer func() { credentialSaveBeforeLockHook = nil }()
	err = cliutil.WithFileLock(start.borrowed.source, func() error {
		go func() {
			done <- cfg.SaveMintedToken(start, source.ClientID, source.ClientSecret, "local-mint", time.Time{})
		}()
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			t.Fatal("mint did not reach credential lock")
		}
		select {
		case <-done:
			t.Fatal("mint completed while global writer held its lock")
		case <-time.After(40 * time.Millisecond):
		}
		source.LoginGeneration = "replacement-login"
		return cliutil.SaveCredentials(source)
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("mint accepted a global login replaced while waiting for its lock")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mint did not finish after writer released its lock")
	}
	if _, ok, err := cliutil.LoadCredentialsForConfig(path); err != nil || ok {
		t.Fatal("profile saved a superseded mint", err)
	}
}

func TestRefreshRollsBackOnlyCompletedPublications(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global")
	profile := filepath.Join(dir, "profile")
	local := filepath.Join(profile, "data", "credentials.toml")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(global, []byte("prior"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Path: filepath.Join(dir, "settings.toml"), AccessToken: "fixture"}
	err := withOrderedFileLocks([]string{global, filepath.Join(profile, ".credentials")}, func() error {
		return cfg.persistOAuthRefreshSources([]oauthTokenSource{
			{credsPath: global},
			{credsPath: local, explicit: true},
		})
	})
	if err == nil || !strings.Contains(err.Error(), "regular file") || strings.Contains(err.Error(), "restore failed") {
		t.Fatal("expected the original publication refusal", err)
	}
	b, err := os.ReadFile(global)
	if err != nil || string(b) != "prior" {
		t.Fatal("earlier publication did not roll back", err)
	}
	info, err := os.Lstat(local)
	if err != nil || !info.IsDir() {
		t.Fatal("failed destination was changed", err)
	}
}
