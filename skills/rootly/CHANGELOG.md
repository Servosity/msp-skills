# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.12] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `ROOTLY_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one. A browser request from an Origin other than loopback gets 403 unless that origin is listed in `ROOTLY_MCP_HTTP_ALLOWED_ORIGINS`. Binding to an address other than loopback needs `--tls-cert` and `--tls-key`.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.

### Changed
- Reprinted the CLI and MCP server with CLI Printing Press 4.35.6. Existing MCP installs can continue using the read-only preset.

## [0.1.11] - 2026-11-14

### Fixed
- **`search` finds records named with three capital letters, such as `WEB`, `SQL` or `DNS`.** The local search index skipped every value that was exactly three capital letters, a rule meant for currency and country codes, so a record with that name, such as a server called `WEB`, never reached the index and both `search` and the MCP search tool returned nothing for it. Those values are indexed now. Run `sync` once after upgrading: the first read-write open rebuilds the search index from the records already on disk, and the MCP server opens the store read-only, so it cannot do the rebuild itself ([#464](https://github.com/Servosity/msp-skills/issues/464)).
- **The `rootly_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

### Security
- **New read-only switch for the MCP server: `ROOTLY_MCP_READ_ONLY`.** Setting `ROOTLY_MCP_READ_ONLY=1` used to change nothing; every write tool stayed listed and ran. With it set to exactly `1`, the server now lists only tools annotated `readOnlyHint=true`, so `rootly_execute`, `sync` and `import` are not offered. `rootly_execute` also refuses every non-GET endpoint before it builds a request, if a client calls it by name. Raw API reads through `rootly_execute` are not available while the switch is on; the typed read tools are. Any other value, or leaving it unset, keeps every tool.

## [0.1.10] - 2026-11-12

### Fixed
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.9] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.8] - 2026-11-09

### Fixed
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.7] - 2026-10-23

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.6] - 2026-10-22

### Security
- The MCP server no longer forwards a flag whose value names a file or directory on the machine that runs it (for example --db, --input, --output, --config, --home), and refuses any argument the tool schema does not list; both are dropped from the MCP tool schemas and refused by name, so a tool call can neither read or write a local path nor reach another command's file flag. The command line keeps every flag.

## [0.1.5] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `rootly-cli api-keys rotate create` ran `rootly-cli api-keys rotate api-key`, POST `/v1/api_keys/{id}/rotate`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `rootly-cli alerts resolve alert` (POST `/v1/alerts/{id}/resolve`; resolves the alert and, with resolve_related_incidents, every incident attached to it)
  - `rootly-cli api-keys rotate api-key` (POST `/v1/api_keys/{id}/rotate`)
  - `rootly-cli meeting-recordings leave meeting-recording` (POST `/v1/meeting_recordings/{id}/leave`)
  - `rootly-cli meeting-recordings pause meeting-recording` (POST `/v1/meeting_recordings/{id}/pause`)
  - `rootly-cli meeting-recordings stop meeting-recording` (POST `/v1/meeting_recordings/{id}/stop`)

### Security
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.1.4] - 2026-10-15

### Changed
- **Rebuilt with Go 1.26.9 (was 1.26.6).** Go 1.26.9 includes upstream Go security
  fixes, among them the `net/http` advisories GO-2026-6617, GO-2026-6613 and
  GO-2026-6612. The connector's own code is unchanged.
- **The Claude Desktop bundle now carries the companion CLI.** Every MCP tool runs the
  CLI under the hood, but this connector's previous `.mcpb` contained only the MCP
  server, so a one-click install on a machine without the CLI failed at the first tool
  call. This release's bundle ships both binaries side by side for macOS (universal),
  Windows x64 and Linux x64.
- **The MCP server reports its real version.** `serverInfo.version` read `0.0.0-dev` in
  the previous release because the release build stamped the version into the CLI
  only. The release now stamps both and checks the built server's `initialize` reply
  against the tag before publishing.
- **Installers verify what they download.** `install.sh` and `install.ps1` now require a
  sealed (immutable) release, verify both binaries against the release's SHA-256
  sidecars before touching anything, and replace the old binaries in a single
  transaction that is undone if any step fails. (Served from the repository, so this
  already applies to every install, not only this version.)

## [0.1.3] - 2026-09-10

### Fixed
- **A tool-call value could smuggle a refused flag past the MCP server.** The MCP server
  handed each tool argument to the CLI as two separate words, the flag and then its value.
  On a yes/no flag the CLI does not read the next word as a value, so a value that itself
  began with `--` was read as a brand-new flag, including flags the server deliberately
  refuses such as `--deliver`, which can send command output to a URL. Every argument that
  carries a value now travels glued to its flag as one word (`--flag=value`), so the CLI only
  ever reads it as the value of that one named flag, or rejects it, and it can never become a
  second flag. A plain yes/no flag is still a bare `--flag`, and an empty value is still left out.
  Reported privately through SECURITY.md; the same fix is in the pending DataGate connector.

## [0.1.2] - 2026-08-26

### Fixed
- **An agent could point this connector's local database at any file on the machine.**
  The MCP server forwarded a `db` argument straight through to `sync`, and the store runs a
  migration that drops and rebuilds its tables. A tool call naming another application's SQLite
  file would therefore rewrite that file. The MCP surface now refuses arguments that name a
  filesystem location - by name, and by what the flag's own help text says it does, so a newly
  generated path flag is refused before anyone has to notice it. Nothing an agent could
  legitimately call changed.

- **Every sync of the incident-permission-set `resources` collection warned and stored nothing
  in its own table.** Rootly has a sub-collection literally named `resources`, and the generated
  database gave its table that exact name - the same name the connector already uses for its
  general-purpose mirror of every record. The general-purpose table won, so each sync printed
  `warning: N/N resources items: typed-table upsert failed`, the per-collection table stayed
  empty, and looking those rows up by their parent permission set returned nothing. The
  per-collection table is now named `incident_permission_sets_resources`, matching how the
  connector already names `escalation_paths_escalation_levels`.

  What this means for an existing database: every record you have already synced is still in
  the general-purpose table and still returned by `list`, `search` and `sql` - the rename
  touches nothing there and no existing database needs converting. The new
  `incident_permission_sets_resources` table starts empty and fills on your next successful
  `sync`. Rows for records the vendor has since deleted will not reappear in it, because a
  sync only writes what the API still returns; those stay readable in the general-purpose
  table.

### Changed
- Every source file now carries one project copyright line (`Copyright 2026 Servosity Inc. and msp-skills contributors`) instead of the ten different strings the fleet had accumulated; individual contributor credit moved to the repository `NOTICE`. Source headers only, no behaviour changed.

## [0.1.1] - 2026-08-26

### Fixed
- **`doctor` reported health it had not established.** It treated any HTTP response to `GET /` as
  a healthy API, so a base URL aimed at the vendor's web UI - where every API path 404s - rendered
  exactly like a working install.
  A credential probe that came back 404 was reported as `ok (... but auth was accepted)`, which is a
  claim the probe never supported - it had not reached anything that could check the credential.
  That case now reports the base URL as wrong instead of the connector as healthy.
  `--fail-on` no longer scans hints and file paths for the word "error", which is what made it trip on
  healthy connectors.

- **The install prompted for the wrong credentials.** The binary reads environment variables that the
  Claude Desktop bundle never declared, so you were asked for the wrong set and the connector could not
  authenticate. Now declared on every install channel: `ROOTLY_BASE_URL`.

### Changed
- Regenerated on the printing-press 4.24.0 engine: more reliable fleet sync, corrected pagination across large result sets, robust numeric-ID handling, and dependency security updates. Same commands and workflows, sturdier local mirror.

## [0.1.0]

### Added
- Initial msp-skills release: the Rootly CLI + MCP server, covering the full
  Rootly incident, alert, on-call, schedule, and retrospective surface as typed
  commands.
- Local SQLite mirror (`sync`) with full-text `search`, so analytics and on-call
  views run offline and rate-limit-free.
- Incident intelligence: `related` (similar past incidents), `fixed-last-time`
  (resolution mining), and `war-room` (one screen for an active incident).
- On-call and reliability analytics: `oncall-now`, `coverage-gaps`,
  `escalation-trace`, `oncall-load`, `mttr`, `service-health`, and `sla-breach`.
- Operational helpers: `deploy-guard` (pre-deploy gate), `handoff` (end-of-shift
  summary), `postmortem-skeleton`, `action-items-overdue`, `alert-noise`,
  `config-diff`, and `digest`.
- Agent-ready: `--agent` JSON mode, `--dry-run` previews, and an AGENTS.md
  operating contract.
