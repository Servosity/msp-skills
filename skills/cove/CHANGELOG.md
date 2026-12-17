# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.15] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `COVE_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one. A browser request from an Origin other than loopback gets 403 unless that origin is listed in `COVE_MCP_HTTP_ALLOWED_ORIGINS`.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `COVE_MCP_READ_ONLY=1` for read-only access. To enable writes, set `COVE_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.14] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.13] - 2026-10-27

### Changed
- **Rebuilt on CLI Printing Press 4.34.0** (the press upgrade behind GHSA-jh26-vhqh-692c). The MCP server's HTTP mode now refuses to start without `COVE_MCP_HTTP_TOKEN`, answers 401 without the matching bearer token, binds 127.0.0.1 by default and needs TLS for any other address. MCP tools refuse file and directory arguments by name. `COVE_MCP_READ_ONLY=1` exposes only read-only tools and `COVE_NO_LOCAL_DATA=1` keeps no local copy of API responses; both, plus `COVE_MCP_HTTP_TOKEN`, are declared on every install channel.
- `auth token`, which prints the session visa, is no longer an MCP tool. MCP callers use `call`, which signs in for you.

### Added
- `devices sources`: each device's active data sources across the fleet, with `--without` to list devices missing one. A device whose sources Cove did not report is never listed as missing one.
- `fleet activity`: the Cove audit trail rolled up per user and per entity and operation, flagged when the window was truncated.

### Fixed
- Search finds short all-caps values such as `WEB`, `SQL` and `DNS` again ([#464](https://github.com/Servosity/msp-skills/issues/464)). The local search index rebuilds once, the first time a command opens the store read-write after upgrading (for example `cove-cli snapshot`); the MCP server opens the store read-only, so run one such command first.
- **`doctor` no longer calls Cove's own API host a placeholder.** With the three credentials set, it reported an error and skipped the login check on every correctly configured install. It now signs in and reports the result.
- **`doctor` still checks your sign-in when Cove's first answer is withheld.** If that answer repeated one of your credentials, doctor hid it (correct), but then reported the API as unreachable and skipped the login check. It now reports the API as reachable and signs in.
- **A failed or unknown backup status can no longer read as healthy.** Column values are parsed exactly: a fractional or unreadable status is "not reported", and an unrecognised status is never counted as healthy.
- **Snapshots are compared only within one scope.** `storage growth` and `devices changes` compare two snapshots only when both were taken from the same endpoint and partner; an older snapshot that did not record its endpoint is never compared, and the output says so (`compared: false`). A device missing its status in either snapshot is counted as unreported.
- `billing usage` shows unreported storage as null and leaves it out of the totals instead of counting it as 0.
- `call` sends only Get and Enumerate methods unless you pass `--yes`.

### Security
- An error or result that repeats your Cove API token or session visa is withheld in more forms: short tokens in stacked encodings, numbers and booleans in a successful result, and a visa returned under any spelling of its JSON member name.
- Raw endpoint commands and MCP tools never repeat a response header value in their output or errors, and a visa the server returns is withheld wherever it follows the word "visa" (JSON, plain text, form or query style, a header). A word that merely follows "visa" (for example "visa: required") is no longer treated as a secret, so it can no longer hide ordinary output later in a long-running MCP server.
- No credential-bearing JSON-RPC call is sent to a non-loopback `http://` address, and a cached session is only reused for the endpoint, partner and user it was created for.

## [0.1.12] - 2026-10-23

### Security
- **An error can no longer show your Cove API token.** The JSON-RPC client printed the first 300 bytes of an error answer, and the server's error message, unchanged, so a Login error that repeated the token showed it; the MCP server's endpoint tools masked nothing, because COVE_PASSWORD is not part of their configuration. Now an error whose text carries the API token or the session visa, as written, HTML-entity-encoded, JSON-escaped, URL-encoded at any depth, base64 or hex, is replaced by `[text withheld: it repeated a secret value this program holds]`; the HTTP status is kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.
- **Credentials no longer follow a redirect to another server.** If the API answered with a redirect to a different host or port, or from https down to http, the connector forwarded the JSON-RPC login password and session visa to it. It now removes every credential header on such a redirect, and refuses to resend a request body (which can carry a secret) anywhere but the server you configured.

### Fixed
- **`doctor` checks the Cove login.** It reported "auth: not required" and "no credential is configured" even with COVE_PARTNER, COVE_USERNAME and COVE_PASSWORD set. It now names the JSON-RPC login and, when those are set, signs in once and reports whether Cove accepted the credentials (by Cove error number only, never the server's text).

## [0.1.11] - 2026-10-22

### Security
- The MCP server no longer forwards a flag whose value names a file or directory on the machine that runs it (for example --db, --input, --output, --config, --home), and refuses any argument the tool schema does not list; both are dropped from the MCP tool schemas and refused by name, so a tool call can neither read or write a local path nor reach another command's file flag. The command line keeps every flag.

## [0.1.10] - 2026-10-21

### Security
- **Rebuilt with Go 1.26.10, which distrusts compromised intermediate certificates in `crypto/x509` (GO-2026-6809).** Go now rejects those certificates itself when it verifies the vendor's HTTPS certificate, so the connector no longer depends on the system trust store having been updated to reject them. No other dependency changed.

## [0.1.9] - 2026-10-13

### Changed
- Built with Go 1.26.9 (was 1.26.6). This fixes three Go `net/http` security advisories that `govulncheck` found reachable in the previous build: GO-2026-6617 (an HTTP/2 crash), GO-2026-6613 and GO-2026-6612. No commands, flags or output changed.

## [0.1.8] - 2026-09-28

### Changed
- **The Claude Desktop bundle now carries the companion CLI.** Every MCP tool runs the
  CLI under the hood, but the `.mcpb` used to contain only the MCP server, so a one-click
  install on a machine without the CLI failed at the first tool call. The bundle now ships
  both binaries side by side for macOS (universal), Windows x64 and Linux x64. Older
  bundles are unchanged; this release's bundle is the first for this connector to include it.
- **The MCP server reports its real version.** `serverInfo.version` used to read
  `0.0.0-dev` (or a hard-coded literal) in every released MCP binary because the release
  build stamped the version into the CLI only. The release now stamps both and checks the
  built server's `initialize` reply against the tag before publishing.
- **Installers verify what they download.** `install.sh` and `install.ps1` now require a
  sealed (immutable) release, verify both binaries against the release's SHA-256 sidecars
  before touching anything, and replace the old binaries in a single transaction that is
  undone if any step fails. (Served from the repository, so this applies to every install
  from now on, not only this version.)
- No connector code changed in this release; it exists so the published bundle and
  binaries pick up the release-pipeline fixes above.

## [0.1.7] - 2026-09-10

### Fixed
- **A tool-call value could smuggle a refused flag past the MCP server.** The MCP server
  handed each tool argument to the CLI as two separate words, the flag and then its value.
  On a yes/no flag the CLI does not read the next word as a value, so a value that itself
  began with `--` was read as a brand-new flag, including flags the server deliberately
  refuses such as `--deliver`, which can send command output to a URL. Every argument that
  carries a value now travels glued to its flag as one word (`--flag=value`), so the CLI only
  ever reads it as the value of that one named flag, or rejects it, and it can never become a
  second flag. A plain yes/no flag is still a bare `--flag`, and an empty value is still left out.
  The recipe shortcut tools, which build their own command line, now also refuse a value
  that begins with `-` where a plain value is expected.
  Reported privately through SECURITY.md; the same fix is in the pending DataGate connector.

## [0.1.6] - 2026-08-26

### Fixed
- **An agent could point this connector's local database at any file on the machine.**
  The MCP server forwarded a `db` argument straight through to `sync`, and the store runs a
  migration that drops and rebuilds its tables. A tool call naming another application's SQLite
  file would therefore rewrite that file. The MCP surface now refuses arguments that name a
  filesystem location - by name, and by what the flag's own help text says it does, so a newly
  generated path flag is refused before anyone has to notice it. Nothing an agent could
  legitimately call changed.

### Changed
- Every source file now carries one project copyright line (`Copyright 2026 Servosity Inc. and msp-skills contributors`) instead of the ten different strings the fleet had accumulated; individual contributor credit moved to the repository `NOTICE`. Source headers only, no behaviour changed.

## [0.1.5] - 2026-08-26

### Fixed
- **`doctor` reported health it had not established.** It treated any HTTP response to `GET /` as
  a healthy API, so a base URL aimed at the vendor's web UI - where every API path 404s - rendered
  exactly like a working install.
  The credential was never checked at all: the report said `present, not verified` and left you to
  guess. `doctor` now issues one authenticated GET against a real read endpoint and reports what came
  back, so an expired token reads as rejected and a wrong base URL reads as a wrong base URL.
  `--fail-on` no longer scans hints and file paths for the word "error", which is what made it trip on
  healthy connectors.

- **The install prompted for the wrong credentials.** The binary reads environment variables that the
  Claude Desktop bundle never declared, so you were asked for the wrong set and the connector could not
  authenticate. Now declared on every install channel: `COVE_BASE_URL`, `COVE_PARTNER`, `COVE_PASSWORD`, `COVE_USERNAME`.

## [0.1.4] - 2026-08-17

### Security

- Go toolchain bumped to **go1.26.6**, which fixes **GO-2026-6218** (quadratic
  complexity in `net/url`, reachable from `cliutil.ProbeReachable`). The
  previously released binary was built with go1.26.5 and carried the advisory.
  CI could not catch this: the workflows request `go-version: "1.26"`, which
  resolves to the latest patched Go, so the security gate scanned a patched
  toolchain while the build honoured the pinned one. See issue #210.

## [0.1.3]

### Fixed
- Clarified that `COVE_PARTNER` must be the **full customer/partner string exactly as shown in the Cove Management Console customer dropdown** - usually including the account email in parentheses, e.g. `Acme Corp (admin@acme.com)`, not just the company name. Cove returns the same `2100 "Unknown partner/username or bad password"` error for a wrong `COVE_PARTNER` format as for a bad password, so the error message, `auth` help, and docs now call this out. Also decoded the `13501 "Operation failed because of security reasons"` visa error (the API User's role may not permit a method; use `cove-cli call <Method>`, which manages the session visa automatically) and documented that the raw generated endpoint commands (partners/devices/storage `list`·`get`, `promoted *`) need an explicit `--visa "$(cove-cli auth token)"` while `cove-cli call` injects it for you. Documentation and error-string only; no new flags or commands. Thanks to @AvlCompCo for the detailed report (#133).

## [0.1.2]

### Fixed
- Corrected the authentication guidance for N-able's current API model. Cove access now requires a dedicated **API User** (Cove Management Console > Users > API Users), not the removed per-user "API access" checkbox. Documented that `COVE_PARTNER` (the customer the API user was created for) is **required** for API Users, that `COVE_USERNAME`/`COVE_PASSWORD` are the API user's login name and API token, and that the token is the login *password* (not a bearer header, and not itself a visa, so passing it to `--visa` fails by design). Sharpened the `2100`/credential error hints to point at an empty `COVE_PARTNER` as the usual cause. No new flags or commands; the existing login path already supports API Users once `COVE_PARTNER` is set. Thanks to @AvlCompCo for the detailed report (#115).

### Changed
- Regenerated on the printing-press 4.24.0 engine: more reliable fleet sync, corrected pagination across large result sets, robust numeric-ID handling, and dependency security updates. Same commands and workflows, sturdier local mirror.

## [0.1.0]

### Added
- Initial msp-skills release: the `cove-cli` CLI and `cove-mcp` MCP server for
  N-able Cove Data Protection (backup.management JSON-RPC API).
- Fleet triage across the whole partner tree: `devices failures`, `devices stale`,
  and `fleet health` with F00 status codes decoded to plain names.
- Local snapshot history (`snapshot`) powering trend commands `storage growth`
  and `devices changes` the vendor console does not keep.
- Month-end billing: `billing usage` and `billing changes` with SKU and M365 seat
  column codes decoded.
- Offline SQLite mirror (`sync`), generic `call` escape hatch to every documented
  JSON-RPC method with automatic visa injection, and `--agent` JSON mode.
