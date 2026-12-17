# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.18] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `HUNTRESS_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one. A browser request from an Origin other than loopback gets 403 unless that origin is listed in `HUNTRESS_MCP_HTTP_ALLOWED_ORIGINS`.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `HUNTRESS_MCP_READ_ONLY=1` for read-only access. To enable writes, set `HUNTRESS_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.17] - 2026-11-14

### Fixed
- **The `huntress_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.16] - 2026-11-13

### Fixed
- **`sync` no longer marks a fully fetched resource incomplete.** Huntress leaves out the next-page token on the last page. When that last page was exactly full, or an endpoint returned every row in one page, `sync` warned `pagination_cursor_missing`, recorded the resource as incomplete, and kept `store_status` at `partial` even though every row was stored. This hit `identities`, `reports` and `accounts_reports`. `sync` now treats the walk as finished once it has seen as many distinct records as the response's `total_count`, provided every page reported the same count. Fewer records than `total_count`, a count that changed during the walk, or a response with no count still records the resource as incomplete. A `sync --full` that could only prove its end from the count does not delete local rows for that resource, reports `reconcile_skipped` with reason `end_proven_by_count`, and local commands such as `drift` keep (and flag) any row that walk did not return rather than treat it as removed, because records added or removed during the walk can match the count while one was missed (reported by @Xenith-B, [#709](https://github.com/Servosity/msp-skills/issues/709)).

## [0.1.15] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.14] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.13] - 2026-11-09

### Fixed
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.12] - 2026-11-04

### Fixed
- **Pages of incident reports are no longer refused as a credential echo.** On 0.1.11 a page of five or more ordinary incident reports (`incident-reports list --all`, and the `incident-reports` and `accounts_incident_reports` resources in `sync`) failed with "text withheld: it repeated a secret value this program holds" although no credential was in it: the check ran out of work on a long page and withheld it the same way it withholds a real echo. A successful JSON answer is now checked in small pieces cut only between values, so every value is still checked whole and an answer that does repeat a credential is still refused (reported by @Xenith-B, #495).

## [0.1.11] - 2026-10-27

### Changed
- **Rebuilt on cli-printing-press 4.34.0.** The MCP server's `--transport http` mode refuses to start without `HUNTRESS_MCP_HTTP_TOKEN` and needs TLS off loopback; `HUNTRESS_MCP_READ_ONLY=1` (preset in every install channel) drops the write tools; `HUNTRESS_NO_LOCAL_DATA=1` keeps no local copy of API responses.
- **Two new local commands.** `signal-digest` groups SOC signals by type and organization over a time window with reported and closed counts. `escalation-queue` lists unresolved escalations, critical first and oldest first, with the organizations each one names.

### Fixed
- **Local rollups no longer count rows a later full sync removed.** The local commands read the account-level and reseller copies of each data type as one reconciled set. A row is left out only when a later sync walked its whole scope from the first page with no `--param`, `--global-param` or `--resource-param` filter and did not return it; a filtered or resumed sync never removes a row. Rows whose coverage cannot be established are counted and named in a `warning:` line. A store synced by an earlier release records no walk coverage, so its rows are kept with a warning until you run one `sync` with this release.
- **billing-reconcile keeps each invoice with its account.** An invoice's account is carried across every copy of it, so one account is never split in two; an invoice no copy attributes is listed under `unattributed_invoices` and the totals are withheld.
- **Unreadable values are shown as unknown, never as 0.** A missing list in an API answer, a null minimum, or an unreadable timestamp now shows as `null` with a `warning:` line in reseller-rollup, billing-reconcile, triage-age, fleet-summary, mttr, org-scorecard, coverage-gaps and signal-digest.
- **blast-radius matches addresses in any spelling, on both sides.** The `--indicator` value and the stored text are read the same way: an IP matches with or without a port, brackets, an IPv6 zone or the IPv4-mapped prefix, a MAC with any separator, and a domain only as that name or a subdomain, each with or without a label such as `ip:` or `host:` and a trailing dot. So `--indicator 203.0.113.5:443` finds 203.0.113.5. A part of an address (`113.22` in `ip:203.0.113.22`) is reported as a fragment, never exact; each row says how it matched.

### Security
- **Commands that change your tenant now need `--yes` or `--dry-run`.** Every command that changes your Huntress tenant (the create, update, delete, incident resolution, remediation approval and rejection, and subscription commands, plus `import`) now refuses and sends nothing unless you pass `--yes` (send it) or `--dry-run` (preview it), exiting 2 with `"confirmation_required": true` in the `--json`/`--agent` envelope. A `--yes` saved in a run profile does not count. `siem`, whose POST only reads, is unchanged. Scripts that run a write must add `--yes`.
- **Every successful answer passes the credential check, including cached ones.** A successful answer that repeats a credential this program holds is refused whole, whether it comes from the API or from the response cache; cache entries written by earlier builds are never read.

## [0.1.10] - 2026-10-23

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an HTML page returned in place of JSON echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.9] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `huntress-cli accounts incident-reports create` ran `huntress-cli accounts incident-reports post-v1-accounts-account-id-id-remediations-bulk-approval`, POST `/v1/accounts/{account_id}/incident_reports/{incident_report_id}/remediations/bulk_approval`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `huntress-cli accounts incident-reports post-v1-accounts-account-id-id-remediations-bulk-approval` (POST `/v1/accounts/{account_id}/incident_reports/{incident_report_id}/remediations/bulk_approval`; approves every pending remediation, which Huntress then carries out on the hosts)
  - `huntress-cli incident-reports remediations bulk-rejection-parameters` (POST `/v1/incident_reports/{incident_report_id}/remediations/bulk_rejection`; rejects every pending remediation on the incident report, so none is carried out)

### Security
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.1.8] - 2026-10-15

### Fixed
- **Windows: the built-in Administrator account can save credentials.** On the built-in
  local Administrator (common on MSP servers and jump boxes), saving credentials failed
  with `token file DACL grants access to a non-owner principal (LA)`, and reads refused
  the saved file. The token-file permission check compared security-descriptor text
  instead of account SIDs; it now resolves each trustee to a SID first. The allowed
  principals are unchanged: your account, BUILTIN\Administrators and SYSTEM.
- **Windows: a token file with a NULL DACL is now refused.** A NULL DACL (no access
  control at all, so any account on the machine can read the file) written with its
  flags first, which is how Windows Server 2025 renders it, passed the check. The check
  now parses the DACL exactly and refuses anything it cannot parse.

## [0.1.7] - 2026-10-13

### Changed
- Built with Go 1.26.9 (was 1.26.6). This fixes three Go `net/http` security advisories that `govulncheck` found reachable in the previous build: GO-2026-6617 (an HTTP/2 crash), GO-2026-6613 and GO-2026-6612. No commands, flags or output changed.

## [0.1.6] - 2026-09-28

Reprinted on cli-printing-press **4.32.5** (from 4.24.0). Every command, flag and
MCP tool that shipped in 0.1.5 is still here except the two named below; the list is
what changed for an operator or an agent.

### Upgrade warning
- **The local store upgrades one way.** The first run of 0.1.6 migrates the local
  SQLite store from schema 4 to schema 11. After that, a 0.1.5 or older binary refuses
  to open it ("database schema version 11 is newer than supported version 4"). If you
  may need to roll back, copy the data directory's `data.db` aside before the first run,
  or re-run `sync` after downgrading.

### Fixed
- **`doctor` never checked your credentials on a default install.** It treated the real
  Huntress API root (`https://api.huntress.io`, the only host there is) as an unset
  placeholder, so an operator who had not set `HUNTRESS_BASE_URL` was told the base URL
  was still the shipped placeholder and the credential was never probed. `doctor` now
  probes the default host, and the credential check bypasses the response cache, so a
  key revoked on the Huntress side can no longer read as valid from a cached answer.
- **MCP `search` and `sql` now find the data `sync` wrote on a fresh install.** 4.32.5
  names a new local store after a hash of the configured credential, but the generated
  MCP tools still looked for the old `data.db`. On a new install they reported no data
  even after a successful sync. They now resolve the store exactly as the CLI does; an
  existing `data.db` is still used as before.

### Changed
- **Engine 4.32.5.** Runtime and MCP layers regenerated on the current press. The 0.1.5
  security fix (every MCP tool-call value joined to its flag as one word, `--flag=value`)
  is now generated code rather than a hand-fix that had to survive a reprint.
- **`auth set-token` is replaced by `auth set-credentials <api_key> <api_secret>`**, which
  saves both halves of the Basic credential to an owner-only (0600) credentials file in
  the CLI's data directory. Environment variables keep working unchanged.
- **`--agent` no longer implies `--yes`.** It still sets `--json --compact --no-input
  --no-color`; a command that asks for confirmation now needs an explicit `--yes`.
- **New global flags:** `--receipt` / `--receipt-file` / `--audit-dir` write a private run
  receipt, `--client-profile` selects a tenant-gated client profile, `--home` relocates
  config and data, `--no-learn` turns off the local learning journal, and `--rate-limit`
  now defaults to `auto` (paces to the server's rate-limit headers).
- **New commands:** `export`, `recall`, `teach` / `teach-lookup` / `teach-pattern` /
  `teach-playbook`, `learnings` and `playbook`. The API resource groups (`agents`,
  `organizations`, `incident-reports`, `signals`, ...) are now listed in `--help`; they
  existed before but were hidden.
- **MCP tool surface:** 26 -> 40 tools. Added `export`, `huntress_get`, `recall`, the
  `teach*`, `learnings_*` and `playbook_*` tools. The `workflow` parent tool, which only
  returned its own help text, is gone; the CLI `workflow` command is unchanged.
- **Remote MCP recipe:** `huntress-mcp --transport http` now binds `127.0.0.1:7777` by
  default and refuses a non-loopback `--addr` without `--tls-cert`/`--tls-key`, so the
  documented launch line drops `--addr :7777`; put the loopback listener behind your
  HTTPS tunnel as before.
- **Two new optional install prompts** on every channel (`.mcpb`, MCP Registry,
  `mcp-install.md`): `HUNTRESS_MCP_HTTP_TOKEN` (bearer token, only for `--transport http`)
  and `PRINTING_PRESS_CLIENT_PROFILE`, plus `HUNTRESS_USER_AGENT`. The key, secret and base
  URL prompts are unchanged.
- **Release artifacts:** first huntress release cut after the 2026-09-18 pipeline change,
  so the `.mcpb` bundle carries the companion `huntress-cli` and `huntress-mcp` reports its
  real version (`0.1.6`) instead of `0.0.0-dev`.

## [0.1.5] - 2026-09-10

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

## [0.1.4] - 2026-08-26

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

## [0.1.3] - 2026-08-26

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
  authenticate. Now declared on every install channel: `HUNTRESS_BASE_URL`.

## [0.1.2] - 2026-08-17

### Security

- Go toolchain bumped to **go1.26.6**, which fixes **GO-2026-6218** (quadratic
  complexity in `net/url`, reachable from `cliutil.ProbeReachable`). The
  previously released binary was built with go1.26.5 and carried the advisory.
  CI could not catch this: the workflows request `go-version: "1.26"`, which
  resolves to the latest patched Go, so the security gate scanned a patched
  toolchain while the build honoured the pinned one. See issue #210.

## [0.1.1] - unreleased

### Changed
- Regenerated on the printing-press 4.24.0 engine: more reliable fleet sync, corrected pagination across large result sets, robust numeric-ID handling, and dependency security updates. Same commands and workflows, sturdier local mirror.

## [0.1.0]

### Added
- Initial msp-skills release: `huntress-cli` and the `huntress-mcp` MCP server,
  covering the full Huntress API - accounts, organizations, agents, incident
  reports, remediations, signals, escalations, identities, external recon,
  reports, invoices, reseller subscriptions, and SIEM ES|QL.
- Offline SQLite mirror with `sync` and FTS5 `search` for instant, repeatable
  queries that cost zero API calls.
- Cross-tenant rollups the per-org API and portal can't return: `fleet-incidents`,
  `fleet-summary`, `coverage-gaps`, `blast-radius`, `billing-reconcile`,
  `triage-age`, `org-scorecard`, and `reseller-rollup`.
- History the point-in-time API throws away: `drift`, `mttr`, `handoff`, and
  `canary-watch`.
- Agent-native output everywhere: `--json`, `--select`, `--agent`, `--dry-run`,
  and typed exit codes.
