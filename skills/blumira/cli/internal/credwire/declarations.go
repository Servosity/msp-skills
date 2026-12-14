// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package credwire is this connector's one wiring file for the shared credential
// kit (handfixes.json credkit-wiring): the Declarations literal both mains pass
// to credkit.Start. The SQLite driver every store opens through is
// internal/credsql. Hand-written; a reprint never regenerates it.
package credwire

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"blumira-pp-cli/internal/cliutil"
	"blumira-pp-cli/internal/config"
	"blumira-pp-cli/internal/credkit"
)

// blumiraLoginOrigin is the OAuth token endpoint's origin
// (internal/cli/auth_login.go defaultBlumiraAuthURL). The API client id and
// secret go there and nowhere else: never to the API base URL, and never to
// another --auth-url host.
const blumiraLoginOrigin = "https://auth.blumira.com"

// Declarations is what the connector holds and where each credential may go.
//
// Blumira's public API authenticates with a bearer JWT (BLUMIRA_API_TOKEN, or
// the access_token `auth login` mints and saves, or auth_header / api_token in
// config.toml or the 0600 credentials.toml store); it goes only to the
// configured base URL. `auth login` posts the API client id and secret
// (BLUMIRA_CLIENT_ID / BLUMIRA_CLIENT_SECRET, --client-id / --client-secret, or
// the saved client_id / client_secret) as a form to the token endpoint, whose
// answer's access_token is held as a response field before the program sees it.
// The store and config.toml are credential SOURCES: their own writes go outside
// the kit (cliutil.AtomicWriteCredentialFile, a declared exemption: the kit
// withholds them by contract) and both are named in Files. `auth set-token`
// holds the token it reads from stdin itself (cliutil.Hold("stdin", ...)).
// The write commands' --stdin request bodies are held whole (StdinFlags);
// feedback --stdin reads prose and is handed back after Start.
var Declarations = credkit.Declarations{
	SecretEnv: []string{
		"BLUMIRA_API_TOKEN",
		"BLUMIRA_CLIENT_ID",
		"BLUMIRA_CLIENT_SECRET",
		"BLUMIRA_MCP_HTTP_TOKEN",
		"SPACEFAST_TOKEN",
	},
	Files:             credentialFiles,
	ConfigFields:      []string{"auth_header", "api_token", "access_token", "refresh_token", "client_id", "client_secret"},
	StoredRecords:     []string{"auth_header", "api_token", "access_token", "refresh_token", "client_id", "client_secret"},
	CredentialFlags:   []string{"--client-id", "--client-secret"},
	StdinFlags:        []string{"--stdin"},
	CredentialHeaders: []string{"Authorization"},
	CredentialFields:  []string{"client_id", "client_secret"},
	ResponseFields:    []string{"access_token", "refresh_token", "id_token"},
	MCPArguments:      []string{"client-id", "client-secret", "client_id", "client_secret"},
	BaseURL: credkit.BaseURL{
		ConfigKey: "base_url",
		Env:       "BLUMIRA_BASE_URL",
		Default:   "https://api.blumira.com/public-api/v1",
	},
	Origins: []credkit.Origin{
		// Every API credential goes only to the API this process is configured
		// for: the base URL's origin, nothing else.
		{Source: "*", Allowed: []string{"base_url"}},
		// The client credentials go only to the token endpoint.
		{Source: "env:BLUMIRA_CLIENT_ID", Allowed: []string{blumiraLoginOrigin}},
		{Source: "env:BLUMIRA_CLIENT_SECRET", Allowed: []string{blumiraLoginOrigin}},
		{Source: "config:client_id", Allowed: []string{blumiraLoginOrigin}},
		{Source: "config:client_secret", Allowed: []string{blumiraLoginOrigin}},
		{Source: "flag:--client-id", Allowed: []string{blumiraLoginOrigin}},
		{Source: "flag:--client-secret", Allowed: []string{blumiraLoginOrigin}},
		{Source: "field:client_id", Allowed: []string{blumiraLoginOrigin}},
		{Source: "field:client_secret", Allowed: []string{blumiraLoginOrigin}},
		{Source: "mcp:client-id", Allowed: []string{blumiraLoginOrigin}},
		{Source: "mcp:client-secret", Allowed: []string{blumiraLoginOrigin}},
		{Source: "mcp:client_id", Allowed: []string{blumiraLoginOrigin}},
		{Source: "mcp:client_secret", Allowed: []string{blumiraLoginOrigin}},
		// The MCP HTTP bearer authenticates callers of this server; it is sent nowhere.
		{Source: "env:BLUMIRA_MCP_HTTP_TOKEN", Allowed: nil},
		// --deliver spacefast:<name> publishes to Spacefast's API.
		{Source: "env:SPACEFAST_TOKEN", Allowed: []string{"https://api.spacefast.com"}},
		// An anonymous Spacefast page's key (deliver_spacefast.go holds it before
		// an update sends it as the bearer) goes only to Spacefast's API.
		{Source: "minted:spacefast-page-key", Allowed: []string{"https://api.spacefast.com"}},
	},
	Identifiers: []credkit.Identifier{
		{Source: "env:BLUMIRA_MCP_SERVER_CWD", Reason: "server working directory used to resolve operator-supplied paths in the mirror child"},
		{Source: "config:base_url", Reason: "the API base URL; a credential inside it is held as userinfo and query:<name>"},
		{Source: "config:ca_cert", Reason: "path to a PEM trust bundle, not a credential"},
		{Source: "config:tls_server_name", Reason: "TLS server name override, a host name"},
		{Source: "config:token_expiry", Reason: "an expiry time"},
		{Source: "env:BLUMIRA_BASE_URL", Reason: "the API base URL; a credential inside it is held through BaseURL"},
		{Source: "env:BLUMIRA_CA_CERT", Reason: "path to a PEM trust bundle"},
		{Source: "env:BLUMIRA_TLS_SERVER_NAME", Reason: "TLS server name override, a host name"},
		{Source: "env:BLUMIRA_CACHE_DIR", Reason: "directory path"},
		{Source: "env:BLUMIRA_CONFIG", Reason: "path of the config file, which Files names"},
		{Source: "env:BLUMIRA_CONFIG_DIR", Reason: "directory path"},
		{Source: "env:BLUMIRA_DATA_DIR", Reason: "directory path"},
		{Source: "env:BLUMIRA_STATE_DIR", Reason: "directory path"},
		{Source: "env:BLUMIRA_HOME", Reason: "root directory for config, data, state and cache"},
		{Source: "env:BLUMIRA_CLI_PATH", Reason: "path of the companion CLI binary"},
		{Source: "env:BLUMIRA_DATA_SOURCE", Reason: "data source mode (auto, live, local)"},
		{Source: "env:BLUMIRA_FEEDBACK_AUTO_SEND", Reason: "boolean switch"},
		{Source: "env:BLUMIRA_FEEDBACK_ENDPOINT", Reason: "feedback endpoint URL; a held credential sent to it is refused by the outbound guard. Not in URLEnv: its origin cannot be declared, so a held query value would refuse the feedback POST itself"},
		{Source: "env:BLUMIRA_LEARN_NO_CAPTURE", Reason: "boolean switch"},
		{Source: "env:BLUMIRA_LEARN_SESSION", Reason: "session grouping label"},
		{Source: "env:BLUMIRA_LEARN_SURFACE", Reason: "surface label (cli or mcp)"},
		{Source: "env:BLUMIRA_MAX_RESPONSE_BYTES", Reason: "a size limit"},
		{Source: "env:BLUMIRA_MCP_CHILD", Reason: "marker the MCP server sets on its CLI children"},
		{Source: "env:BLUMIRA_MCP_HTTP_ALLOWED_ORIGINS", Reason: "list of browser origins allowed to call the MCP HTTP server"},
		{Source: "env:BLUMIRA_MCP_READ_ONLY", Reason: "boolean switch"},
		{Source: "env:BLUMIRA_NO_LEARN", Reason: "boolean switch"},
		{Source: "env:BLUMIRA_NO_LOCAL_DATA", Reason: "boolean switch"},
		{Source: "env:BLUMIRA_USER_AGENT", Reason: "User-Agent string"},
		{Source: "env:SPACEFAST_API_URL", Reason: "Spacefast API base URL, not a credential"},
		{Source: "env:SPACEFAST_TEAM", Reason: "Spacefast team id, not a credential"},
		{Source: "env:XDG_CONFIG_HOME", Reason: "directory path"},
		{Source: "env:XDG_DATA_HOME", Reason: "directory path"},
		{Source: "env:XDG_STATE_HOME", Reason: "directory path"},
		{Source: "env:XDG_CACHE_HOME", Reason: "directory path"},
		{Source: "env:PRINTING_PRESS_CLIENT_PROFILE", Reason: "name of a client profile, not its contents"},
		{Source: "env:PRINTING_PRESS_MCP_BOUND_PROFILE", Reason: "name of the profile an MCP server is bound to"},
		{Source: "env:PRINTING_PRESS_DOGFOOD", Reason: "test-harness switch"},
		{Source: "env:PRINTING_PRESS_VERIFY", Reason: "test-harness switch"},
		{Source: "env:PRINTING_PRESS_VERIFY_LIVE_HTTP", Reason: "test-harness switch"},
		{Source: "env:PRESEED_DISABLED", Reason: "boolean switch"},
		{Source: "env:PRESEED_ROW_CAP", Reason: "a row count"},
		{Source: "env:PP_MCP_TRANSPORT", Reason: "MCP transport name (stdio or http)"},
		{Source: "env:AGENT_ID", Reason: "agent label recorded with feedback"},
		{Source: "env:NO_COLOR", Reason: "terminal color switch"},
		{Source: "env:TERM", Reason: "terminal type"},
	},
}

// credentialFiles runs inside Start, before anything can print. It returns the
// files the kit reads as this run's own, the config the program will really use
// FIRST, because the kit takes the base URL (and with it every credential's
// allowed origin) from the first file naming one: an explicit --config or
// BLUMIRA_CONFIG wins, as it does in config.Load, and the last --home decides
// the default paths, as pflag does. Every other file any --config or --home could
// mean is only held (cliutil.HoldFile): its values cannot print, and its base_url
// cannot become an allowed origin. No flag arity is guessed: credkit.FlagValues
// counts every occurrence.
func credentialFiles(args []string) []string {
	compactStdinBody(args)
	homes := credkit.FlagValues(args, "--home")
	configs := credkit.FlagValues(args, "--config")
	startupNamedConfigOrHome = len(homes) > 0 || len(configs) > 0
	explicit := ""
	if len(configs) > 0 {
		explicit = configs[len(configs)-1]
	}
	if strings.TrimSpace(explicit) == "" { // as config.Load reads a blank --config
		explicit = os.Getenv("BLUMIRA_CONFIG")
	}
	var used, held []string
	if len(homes) == 0 {
		used = runFiles(explicit)
	}
	for i, home := range homes {
		restore, err := cliutil.SetHomeOverride(home)
		if err != nil {
			continue // the run refuses this --home before it reads a file
		}
		files := runFiles(explicit)
		held = append(held, runFiles("")...)
		restore()
		if i == len(homes)-1 {
			used = files
		} else {
			held = append(held, files...)
		}
	}
	held = append(held, runFiles("")...)
	for _, cfg := range configs {
		held = append(held, runFiles(cfg)...)
	}
	// Held outside Files, whose first base_url would become the allowed origin. A
	// file the kit reads itself (Files and every --config) is left to its reader.
	for _, f := range held {
		if !slices.Contains(used, f) && !slices.Contains(configs, f) {
			cliutil.HoldFile(f)
		}
	}
	return used
}

// startupNamedConfigOrHome records that the command line named a --config or
// --home, which Start read. Set once, inside Start, before main goes on.
var startupNamedConfigOrHome bool

// StartupNamedConfigOrHome reports whether the command line named a --config
// or --home that Start read. The MCP server has neither flag, so it refuses to
// run when Start took a config, and with it an allowed origin, from one.
func StartupNamedConfigOrHome() bool { return startupNamedConfigOrHome }

// runFiles is what a run with this explicit config (or none) reads, in the order
// config.Load prefers it: the config file, the legacy config when no explicit one
// was named and the default is absent, then the credential stores (the one beside
// an explicit config, and the default one).
func runFiles(explicit string) []string {
	var files []string
	if strings.TrimSpace(explicit) != "" {
		files = append(files, explicit)
		if store, err := cliutil.CredentialsFilePathForConfig(explicit); err == nil {
			files = append(files, store)
		}
	} else if dir, err := cliutil.ConfigDir(); err == nil {
		primary := filepath.Join(dir, "config.toml")
		files = append(files, primary)
		if _, err := os.Stat(primary); err != nil {
			if legacy, err := config.LegacyConfigPath(); err == nil {
				files = append(files, legacy)
			}
		}
	}
	if store, err := cliutil.CredentialsFilePath(); err == nil {
		files = append(files, store)
	}
	// The run profile store is a source too (credential leak contract section 1:
	// a value under a credential flag's name or under base-url), read here and not
	// in the returned list: it is nested JSON, which the kit's file reader answers
	// by holding every string in it, so a profile named "p" or a saved --limit 7
	// would refuse every later start. HoldFile reads it with the kit's HoldBody,
	// which holds the declared credential names at any depth.
	if dir, err := cliutil.ConfigDir(); err == nil {
		cliutil.HoldFile(filepath.Join(dir, "profiles.json"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		cliutil.HoldFile(filepath.Join(home, ".blumira-cli", "profiles.json"))
	}
	return files
}

// compactStdinBody puts a --stdin JSON body on one line before the kit reads
// it. Declarations.StdinFlags holds a body whole and line by line, and a line
// of "{" alone collides with public text and refuses the start, so a body from
// `jq .` would end the run. The credentials stay held: StdinFlags does that.
// Anything that is not one JSON document stays as it came.
//
// `feedback --stdin` is the exception: feedback text is no credential
// (`feedback <text>` is never held), and held whole its local record was
// withheld while the command said it was recorded. Its body is taken off stdin
// here, so the kit reads an empty one, and RestoreFeedbackStdin hands it back
// after Start. Only a command line that starts with "feedback" qualifies: one
// with a flag in front stays held, which loses the record but never a secret.
func compactStdinBody(args []string) {
	body := false
	for _, a := range args {
		if a == "--" {
			break
		}
		name, _, _ := strings.Cut(a, "=")
		body = body || name == "--stdin" || name == "-stdin"
	}
	if !body {
		return
	}
	if fi, err := os.Stdin.Stat(); err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return // the kit's own read of what is left fails closed
	}
	if len(args) > 0 && args[0] == "feedback" {
		feedbackStdin, data = data, nil
	}
	var one bytes.Buffer
	if json.Compact(&one, data) == nil {
		data = one.Bytes()
	}
	r, w, err := os.Pipe()
	if err != nil {
		return // os.Stdin is spent, so the command reads an empty body and refuses it
	}
	go func() {
		_, _ = w.Write(data)
		_ = w.Close()
	}()
	os.Stdin = r
}

// feedbackStdin is the `feedback --stdin` body compactStdinBody took off stdin.
var feedbackStdin []byte

// RestoreFeedbackStdin gives `feedback --stdin` its body back on os.Stdin. The
// CLI main calls it right after credkit.Start; without a feedback body it does
// nothing.
func RestoreFeedbackStdin() {
	if feedbackStdin == nil {
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		return // the command reads an empty body and says so
	}
	go func(b []byte) {
		_, _ = w.Write(b)
		_ = w.Close()
	}(feedbackStdin)
	os.Stdin = r
}
