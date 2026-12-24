# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.6.20] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.6.19] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `SERVOSITY_MSP_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `SERVOSITY_MSP_MCP_READ_ONLY=1` for read-only access. To enable writes, set `SERVOSITY_MSP_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.6.18] - 2026-11-14

### Fixed
- **The `servosity-msp_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.6.17] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.6.16] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.6.15] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **A withheld row no longer fails `sync`.** `sync` names the withheld row IDs on stderr and in its summary (`"withheld"`), still exits 0 when every other row stored, and keeps that resource's checkpoint, so the next run fetches the row again (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.6.14] - 2026-11-09

### Changed
- **Lower startup cost.** The credential check over the program's own fixed text and the local store's fixed SQL statements reads its verdict from a table built for this connector, instead of decoding that text again in every process (about 0.5 CPU-s at startup and 0.4 CPU-s on each store open). A credential in that text is withheld exactly as before (#662).

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).
- **One withheld row no longer stops a sync.** A row the credential check keeps out of the local store is skipped instead of failing its whole batch: every other row is stored, `sync` names the withheld row IDs and exits non-zero, and that resource's checkpoint stays put, so the next run fetches the row again (#612).
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.6.13] - 2026-11-05

### Fixed

- **A plain `sync` finishes.** It used to read the Windows installer behind `download` as if it were records, and memory grew until the process was killed. `download` is no longer a sync resource, and `sync --resources download` is refused before any request.
- **`sync` keeps only JSON records.** Under `sync` and `workflow archive`, a response whose Content-Type is not JSON is refused, a redirect to another host is not followed, and a body past the response size limit (`SERVOSITY_MSP_MAX_RESPONSE_BYTES`) is refused. The run carries on with the other resources. Each skipped resource gets a `sync_warning` event with reason `non_json_response`, `redirect_off_origin` or `response_too_large`. `sync` also lists it in its summary as `warned_resources`, and `sync --strict` exits non-zero when one was skipped.
- **`--all` asks for 100 rows a page.** Without `--page-size` it sent none, so the server paged 10 rows at a time. An explicit `--page-size` still wins.

## [0.6.12] - 2026-11-05

### Added
- **Issue changes as events.** `issues watch` polls your reseller's issue list (every page, read-only, every 5 minutes by default; `--once` for cron) and records each change as an event: `servosity.issue.created`, `servosity.issue.updated` (state, severity, priority, `updated_at` or `last_seen_at` changed), `servosity.issue.archived`, `servosity.issue.ignored` and `servosity.issue.reactivated`. The first poll records a baseline and no events. The list holds active issues only, so an active issue that leaves it is re-read to learn whether it was archived or ignored, and an ignored issue is re-read at most hourly to catch it being archived or changed. Events carry ids, numbers, the issue's state, severity and audience, and timestamps only, never the description or comments; an issue whose kept fields repeat a credential the CLI sends or holds (the token, an MFA code or another credential header, at any length and in any case) is not recorded. The first poll must read every page before it records the baseline, and a read older than the recorded one is ignored. Two watchers can share one store: a poll records nothing if the other recorded anything after it read the store, so a slow poll never deletes, overwrites or brings back what the other recorded meanwhile; the next poll picks it up. A failed poll waits twice as long each time, at most an hour; a refused token stops the watch. `events list --since <cursor>` and the read-only MCP tool `events_list` read the recorded events without calling Servosity. `issues watch` is CLI-only. Servosity has no issue webhooks yet; this is the bridge until it does.

### Fixed

- **`--all` reads every page of a list.** A page-number list asked for the page after the last one and failed on the API's "Invalid page." answer. `--all` now follows each page's `next` link until it is empty, keeps the API's row count in the output as `meta.total_count`, and never returns a partial list: when it ends with fewer rows than the count, it writes `{"event":"truncated","fetched":N,"count":M}` to stderr and exits non-zero. `attention --refresh` reads every page of open issues (page-number or cursor links) and fails instead of ranking from a partial count.

### Security

- **The learn journal keeps no credential you typed.** A `SERVOSITY_MSP_LEARN_SESSION` value is stored hashed, only flag names the command declares are recorded (any other is a placeholder, and nothing after `--`), a mistyped flag is never kept as typed, `teach.log` records argument counts instead of arguments, and a profile, teach, recall, feedback or learn-store write that repeats a credential the CLI is configured with (the token, or a credential header at any length) is refused, whether or not the command calls Servosity; `recall` refuses such a query and `learnings forget` does not echo it.
- **One shared layer now keeps credentials out of everything this connector writes.** The token, an MFA code and every other credential you configure are held from the moment either program starts, and nothing that repeats one reaches stdout, stderr, a file, the local store, the events list or an MCP result, in any encoding, in any case, or when the value is short. A command's parse errors are covered too. Credentials go only to the configured API host, over HTTPS.
- **A read that repeats your own credential prints a notice instead.** If a response carries the token this program is using, or a token you typed on the command line, the whole output unit is replaced by a notice. `current-user api-token-list --reveal-token` run with the same token you are authenticated with is one such read, and `contracts get-by-token` if the API echoes the token you passed.
- **A saved profile never prints a credential.** A value saved in a profile under a credential flag's name (`--password`, `--token`, `--key` and the rest) is held whenever the profile store is read, so `profile show`, `profile use` and every other output replace it with a notice. The value still applies to the command that uses the profile.
- **The MCP HTTP server refuses a foreign browser origin.** With `--transport http`, a request whose `Origin` header is not loopback and not listed in `SERVOSITY_MSP_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]`) gets HTTP 403, even with the bearer token. Requests with no `Origin`, such as an MCP client's, are unchanged.
- **`issues watch` skips only the issue that repeats a credential.** It is counted as `withheld`, its events are not recorded, and the rest of the poll still applies.

### Changed

- **A store's first open takes a few seconds.** That is the first run on a new store, and the first after an upgrade that changes its schema. Later opens skip the schema pass.

## [0.6.11] - 2026-10-24

Rebuilt on CLI Printing Press 4.34.0.

### Security
- **HTTP mode needs a token.** `servosity-mcp --transport http` serves `http://127.0.0.1:7777/mcp` by default and refuses to start until `SERVOSITY_MSP_MCP_HTTP_TOKEN` is set; every request must send `Authorization: Bearer <token>`, and any address other than loopback also needs `--tls-cert` and `--tls-key`. stdio stays the default. [mcp-install.md](./mcp-install.md) has the remote-agent setup.
- **The MCP server previews raw API writes.** `servosity-msp_execute` returns a preview and sends nothing unless the call passes `confirm: true` (a JSON boolean). `SERVOSITY_MSP_MCP_READ_ONLY=1` drops every tool not marked read-only and makes the execute tool refuse writes. `triage` mutations started from the MCP server need `--confirm`, and `qbr-all` (which writes one file per client) is no longer offered as an MCP tool.
- **A short MFA code is withheld when an error repeats it inside nested encodings** (for example percent-encoded twice, or base64 of base64), not only as written or in one encoding.
- The MCP library is `github.com/mark3labs/mcp-go` v0.57.0.
- **Credential fields stay off disk.** The local store and its search index drop credential fields (stored passwords, backup-set passwords, MFA codes, product keys, API and agent tokens) from every row, the MFA-code resources are not synced (and `sync` refuses them by name), and secret or non-JSON responses are never written to the response cache. The first open of an existing store or cache clears any such values.
- **Secret reads need a confirm over MCP.** Encryption keys, stored credentials, MFA codes, DRaaS passwords and agent, install, upload and download tokens are read through `servosity-msp_execute` with `confirm: true`; `servosity-msp_read` refuses them and `SERVOSITY_MSP_MCP_READ_ONLY=1` blocks them. Every other MCP tool result (`servosity-msp_read`, `sql`, `search`, `tail` and the mirrored commands) shows a secret field's value as `[withheld]`.

### Added
- `retention-audit`: every protected host across the classic, restic and DR engines whose retention tier is below `--min`, or that is not eligible for the Servosity recovery guarantee, grouped by client. Reads the local store.
- `failure-clusters`: this month's restic and DR backup-failure text for every client, grouped by root cause and ranked by hosts and clients hit.
- `local-data purge` previews and deletes the local store, response cache and learn journal. `SERVOSITY_MSP_NO_LOCAL_DATA=1` turns off local copies; `SERVOSITY_MSP_DATA_SOURCE` sets the `--data-source` default.
- Runnable examples on most API commands (`--help` shows a real ID shape to copy).

### Fixed
- `doctor` no longer reports the real Servosity API root as a placeholder. With only `SERVOSITY_MSP_TOKEN` set it now dials the API and checks the credential.
- `backup-facts`, `attention`, `stale-backups`, `retention-audit`, `storage-trend` and the QBR report read DR backups from the current local store.
- Freshness: a failed lookup keeps the last known evidence, and rows for backups no longer in the inventory are dropped. `attention` reports `freshness_unknown`. `email-draft` without `--engine` drafts for every engine again (it returned nothing).
- QBR success rates name the backups they could assess and count the ones they could not.
- `bill --reconcile` sums repeated invoice rows, rejects short rows, and reports `servosity_cents` and `delta_cents` as null: the partner bill carries no prices, so the reconcile is a presence check (billed but not invoiced, invoiced with no billed backups). The help and docs now say so.
- `failure-clusters` counts hosts per client and follows every result page.
- `triage` accepts the UUID issue IDs that `triage` itself lists (it accepted only integers, so no real issue could be changed). An ID that is neither a UUID nor an integer is refused.
- `bill --reconcile` joins bill lines to invoice rows by the CSV's company names and, when no companies are synced, a live company list. Before, every client could appear twice.
- The QBR backup-success figure counts a backup as succeeding only if it had a successful run in the 7 days before the quarter end (or now, while the quarter runs), and is labelled as restic/DR backup success, not a job success rate. A backup with no recorded success evidence counts as unknown instead of dropping out of the total.
- `attention` names a client whose only problem is a stale backup.

## [0.6.10] - 2026-10-23

### Changed
- `cli/NOTICE` now names the product `servosity-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name. No code change.

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.6.9] - 2026-10-22

### Security
- `qbr-all --quarter` now requires the exact form YYYY-QN (N in 1-4). The old parser read a leading year and ignored trailing text, so a crafted quarter could place the report outside the `--out` directory.

## [0.6.8] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `servosity-cli contracts finalize create` ran `servosity-cli contracts finalize contracts`, POST `/contracts/{identifier}/finalize/`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `servosity-cli companies agents companies-update-latest` (POST `/companies/{id}/agents/update-latest/`; upgrades every backup agent in the company to the latest build)
  - `servosity-cli contracts finalize contracts` (POST `/contracts/{identifier}/finalize/`)
  - `servosity-cli resellers agents resellers-update-latest` (POST `/resellers/{id}/agents/update-latest/`; upgrades every backup agent under the reseller to the latest build)
  - `servosity-cli restic-backups agent-service-stop restic-backups` (POST `/restic-backups/{id}/agent-service-stop/`)
  - `servosity-cli restic-backups agent-service-stop-error restic-backups` (POST `/restic-backups/{id}/agent-service-stop-error/`)
  - `servosity-cli restic-backups restic-interrupt restic-backups` (POST `/restic-backups/{id}/restic-interrupt/`)
  - `servosity-cli restic-backups restic-migrate restic-backups` (POST `/restic-backups/{id}/restic-migrate/`)
  - `servosity-cli restic-backups restic-prune restic-backups` (POST `/restic-backups/{id}/restic-prune/`)
  - `servosity-cli restic-backups restic-repair-index restic-backups` (POST `/restic-backups/{id}/restic-repair-index/`)
  - `servosity-cli restic-backups restic-repair-snapshots restic-backups` (POST `/restic-backups/{id}/restic-repair-snapshots/`)
  - `servosity-cli restic-backups start-restore restic-backups` (POST `/restic-backups/{id}/start-restore/`)

### Security
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.6.7] - 2026-10-15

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

### Changed
- **Rebuilt with Go 1.26.9 (was 1.26.6).** Go 1.26.9 includes upstream Go security
  fixes, among them the `net/http` advisories GO-2026-6617, GO-2026-6613 and
  GO-2026-6612.

## [0.6.6] - 2026-10-02

### Fixed

- Expose executor request schemas in MCP endpoint discovery, including required inputs, wire-key case, nested bodies, and known enum values. Search now finds request fields and exact short enum values (#351).
- Preserve separate path, query, header, and body inputs, including endpoints that reuse a name in more than one location. Existing CLI commands and custom workflows are retained.

## [0.6.5] - 2026-09-28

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

## [0.6.4] - 2026-09-10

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

## [0.6.3] - 2026-09-01

### Fixed
- **`recall` and `playbook list` no longer claim to be read-only.** Both open the writable
  learn store and record a row, but were annotated `mcp:read-only=true` - and that annotation
  is what an MCP host reads to decide what to auto-approve without asking you. They are now
  `mcp:local-write`, a tier this engine already defines and already uses for `teach`: writes
  land only in the CLI's own local store, never in external state and never in a user-visible
  file. Measured at the live MCP server, both tools moved from `readOnlyHint=true,
  openWorldHint=true` to `readOnlyHint=false, destructiveHint=false, openWorldHint=false`.
  No behaviour changed - both commands write exactly what they wrote before. The promise was
  the defect, not the write.

### Changed
- Install and remote-agent documentation corrected against the shipped binaries. The remote
  section named `mcp-remote`, which bridges the opposite direction and cannot publish a local
  stdio server at all; connectors that parse `--transport http` now point at the native flag
  and the rest at `supergateway`. The HTTP endpoint is `/mcp`, not the bare root the docs gave.
  The Windows install path and a fallback paragraph describing an `npx` install that is not
  offered were both wrong and are gone. A new `check_install_docs` gate holds these claims
  against the binaries and installers so they cannot drift again.

## [0.6.2] - 2026-08-26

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

## [0.6.1] - 2026-08-26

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
  authenticate. Now declared on every install channel: `PRINTING_PRESS_CLIENT_PROFILE`, `SERVOSITY_MSP_BASE_URL`, `SERVOSITY_MSP_RESELLER_ID`, `SERVOSITY_MSP_USER_AGENT`.

## [0.6.0] - 2026-08-24

### Security

- Retrieving the current user's live API token now requires the explicit,
  human-only `--reveal-token` flag. The endpoint is no longer available through
  MCP discovery or execution, default sync, or `workflow archive`. Live token
  reads bypass both response caching and SQLite write-through caching.
- During writable migration, store schema v10 deletes API-token resource rows,
  related typed rows, sync state, and rebuilt full-text index entries. MCP
  search and SQL refuse stores that require this security migration. The store
  also rejects future attempts to persist this sensitive resource.
- Older binaries, SQLite free pages and WAL files, response caches, backups,
  and prior MCP transcripts may still contain the credential. Users who ran
  sync, archive, or the MCP endpoint should upgrade, remove obsolete local
  stores and caches where appropriate, and rotate the Servosity token.

### Fixed

- `servosity-cli api` now prints the shipped binary name instead of the
  internal `servosity-msp-cli` mint name (#254, reported by @DamienStevens).

## [0.5.1] - 2026-08-24

### Fixed

- The MCP `context` tool no longer advertises the admin-only `issues archived`
  and `issues ignored` endpoints that were removed from the reseller-scoped
  connector. Regression coverage and the hand-fix ledger now protect this
  generated surface from future reprints (#253, reported by @DamienStevens).

## [0.5.0] - 2026-08-17

Regenerated the vendored `servosity-cli` / `servosity-mcp` source from
cli-printing-press 4.24.0 to 4.30.3 (engine swap). This release carries five
breaking changes. Read the `### Changed` section before upgrading a script.

### Changed

- **BREAKING. Positional argument order changed on 15 commands.** 4.24 bound
  path parameters alphabetically; 4.30 binds them in URL path order, which is
  the correct order and what the API expects. Every affected command takes
  same-typed IDs on both sides of the swap, so an existing script does not
  error - it silently addresses a different resource. Five of the 15 are
  `DELETE`:

  | Command | Old order | New order |
  | --- | --- | --- |
  | `backup-job-report` | `<backup_destination_id> <backup_id> <backup_job_id> <backup_set_id>` | `<backup_id> <backup_set_id> <backup_job_id> <backup_destination_id>` |
  | `backup-job-report-summary` | same as above | same as above |
  | `companies c2c companies-delete` (DELETE) | `<backup_type> <id>` | `<id> <backup_type>` |
  | `companies restore-queues companies-jobs-delete` (DELETE) | `<company_pk> <id> <resticrestorequeue_pk>` | `<company_pk> <resticrestorequeue_pk> <id>` |
  | `companies restore-queues companies-jobs-order-first` | same as above | same as above |
  | `companies restore-queues companies-jobs-order-last` | same as above | same as above |
  | `companies restore-queues companies-jobs-partial-update` | same as above | same as above |
  | `companies restore-queues companies-jobs-update` | same as above | same as above |
  | `restic-backups backup-sets restic-backups-delete` (DELETE) | `<id> <resticbackup_pk>` | `<resticbackup_pk> <id>` |
  | `restic-backups backup-sets restic-backups-exclude-paths-delete` (DELETE) | `<id> <resticbackup_pk> <resticbackupset_pk>` | `<resticbackup_pk> <resticbackupset_pk> <id>` |
  | `restic-backups backup-sets restic-backups-exclude-paths-toggle-case-sensitive` | same as above | same as above |
  | `restic-backups backup-sets restic-backups-partial-update` | `<id> <resticbackup_pk>` | `<resticbackup_pk> <id>` |
  | `restic-backups backup-sets restic-backups-read` | same as above | same as above |
  | `restic-backups backup-sets restic-backups-source-paths-delete` (DELETE) | `<id> <resticbackup_pk> <resticbackupset_pk>` | `<resticbackup_pk> <resticbackupset_pk> <id>` |
  | `restic-backups backup-sets restic-backups-update` | `<id> <resticbackup_pk>` | `<resticbackup_pk> <id>` |

  Only `companies c2c companies-delete` pairs differently-typed arguments (a
  UUID and an enum string), so it is the one case likely to 404 instead of
  hitting the wrong record. Re-read `<command> --help` before re-running any
  stored invocation.

- **BREAKING. `--agent` no longer implies `--yes`.** In 4.24 the `--agent`
  bundle silently set `--yes`, so a confirmation-gated command run by an agent
  never prompted. In 4.30 `--agent` expands to `--json --compact --no-input
  --no-color` only, and `profile delete`, `client delete` and `client cache
  clear` refuse without an explicit `--yes`. This is the safer default but it
  changes the write-gating contract: any agent script relying on `--agent`
  alone now exits non-zero instead of proceeding. `SKILL.md`, `README.md` and
  `governance.md` still described the old behavior and are corrected here.

- **BREAKING. Two sync resources no longer resolve, and `reports` points
  somewhere new.** `sync --resources reports-account` and `sync --resources
  companies-fully-managed-ng` now fail with `unknown sync resource`. Their
  replacements are `reports` and `fully_managed_companies` respectively. The
  quiet half: `reports` used to sync `/reports/usage/` and now syncs
  `/reports/account/`, so it still resolves but mirrors different data. Usage
  reporting moved to the new `reports-usage` bucket. `contracts-get-by-token`
  is also new.

- **BREAKING. MCP `endpoint_id` `companies.fully-managed-ng` was renamed to
  `fully_managed_companies.companies-fully-managed-ng`.** Both point at
  `GET /companies/fully-managed-ng/`. Anything that hardcoded the old id in a
  `servosity-msp_search` / `servosity-msp_execute` call breaks.

- **BREAKING. 79 read commands lost their offline fallback.** They flipped
  `resolveRead` strategy from `auto` to `live`, so `--data-source local` now
  hard-errors with `no local data source for this command` (exit 5) instead of
  reading the mirror, and the default `auto` no longer falls back to local when
  the API is unreachable. All 79 are nested sub-resource reads under
  `companies` (30), `dr-backups` (14), `restic-backups` (13), `resellers` (11),
  `backups` (5) plus `backup-sets read`, `credentials versions credentials`,
  `issues events issues`, `backup-job-report`, `backup-job-report-summary` and
  `backup-job-status`. The 57 flat list and read commands keep `auto`.

- **The local store schema moved from 4 to 9, one way.** Once a 0.5.0 binary
  opens `data.db`, a 0.4.0 binary refuses it with `database schema version 9 is
  newer than supported version 4`. Keep `servosity-cli` and `servosity-mcp` on
  the same version; downgrading means deleting the store and resyncing.

- **`sync --full` now prunes.** A full resync reconciles deletions and removes
  local rows the API no longer returns for a fully enumerated partition. It was
  purely additive before. Pass `--no-prune` for the old behavior.

- **30 flags across 23 commands changed type from string to int**, including
  `agent-login create --company-id`, `companies create --reseller-id`, the
  `company-notes` and `credentials` create/update trio, and the
  `restic-backups backup-sets` id flags. Two consequences: a non-numeric value
  is now rejected by the flag parser, and the JSON request body carries a
  number where it carried a string (`"reseller_id": 42`, not `"reseller_id":
  "42"`).

- **Errors now print a JSON envelope on stdout under `--agent` / `--json`.**
  API and usage failures emit `{"code":N,"error":"..."}` to stdout in addition
  to the human message on stderr; stdout used to be empty on error. A script
  that treats non-empty stdout as success needs to check the exit code instead.

- **`meta.source` reports `dry-run` under `--dry-run`**, where it previously
  reported `live`.

### Added

- **18 new command paths (9 new top-level commands).** `export <resource>
  [id]` writes JSONL or JSON for backup, migration and analysis.
  `fully-managed-companies` is the fleet-wide fully-managed list. The remaining
  16 are the self-learning loop: `recall`, `teach`, `teach-pattern`,
  `teach-lookup`, `teach-playbook`, `playbook` (`list`, `amend`) and
  `learnings` (`list`, `candidates`, `stats`, `confirm`, `reject`, `forget`,
  `purge`).

- **`fully-managed-companies` recovers an endpoint that had no command.**
  `GET /companies/fully-managed-ng/` existed only in the MCP endpoint table and
  the sync map; the CLI could reach the single-company read but not the list.
  Press 4.30 added a declared-API-surface conformance test that fails the build
  when a declared path has no Cobra command, which is what surfaced it.

- **26 `--x-servosity-mfa` flags** on the MFA-gated endpoints: every
  destructive delete plus every encryption-key and API-token read or write,
  across `restic-backups` (6), `backups` (5), `dr-backups` (5), `current-user`
  (3), `companies` (3), `users` (2), `credentials` (1) and `resellers` (1). The
  flag sets the `X-Servosity-Mfa` request header. Additive: no existing
  invocation changes.

- **Six new global flags** - `--home`, `--client-profile`, `--no-learn`,
  `--receipt`, `--receipt-file`, `--audit-dir` - and the `SERVOSITY_MSP_NO_LEARN`
  environment variable. No global flag was removed.

- **The MCP server went from 37 to 155 tools.** Every non-endpoint CLI command
  now has a shell-out tool alongside the existing
  `servosity-msp_search` / `_execute`, plus a new `servosity-msp_get`. Additive,
  but it is a much larger tool list for a connecting agent to hold.

- `agent-context` schema_version moved from 3 to 4 and gained top-level `paths`
  and `learn_protocol` sections.

### Fixed

- **`auth logout` reported success while the token stayed live, and
  `auth set-token` silently kept using the old one.** The credentials layer was
  config-path-aware on read but not on write: `config.Load` prefers the
  credentials store colocated with an explicit `--config` /
  `SERVOSITY_MSP_CONFIG` file, but `SaveCredentials` and `RemoveCredentials`
  always resolved the default data-directory store. So `auth logout` printed
  `Logged out. Credentials cleared.` while the sibling token stayed on disk and
  kept reaching the wire, and `auth set-token` wrote the rotated token to the
  default store while the sibling kept serving the superseded one - a revoked or
  leaked credential kept being used with nothing to say so. Both paths now
  resolve the same store the read path prefers, `auth set-token` names the file
  it actually wrote, and `auth logout` clears the sibling and the default store
  because either can authenticate the same config (#248).

- **The MCP server let a tool caller choose filesystem paths.** The shell-out
  gate blocked four destination flags and missed `--db` (every local-store
  command), `--out` (`qbr`, `qbr-all`), `--input` (`import`), `--notes-file` /
  `--playbook-file` / `--playbook-notes-file` (`teach`) and `--reconcile`
  (`bill`): 28 of 155 tools forwarded one, so an MCP caller could direct a read
  or a write anywhere the server account could reach. The gate now refuses any
  flag whose usage text names a filesystem location, matched on the description
  rather than the name so the generated API body fields `--path`,
  `--seed-path`, `--source-paths`, `--exclude-paths`, `--filename` and
  `--working-dir` stay callable (#248).

- **A cross-host redirect stripped only `Authorization`.** With the new
  `X-Servosity-Mfa` header there is a second live credential on the wire, and
  `config.headers` lets an operator put an API key in any header name, all of
  which Go replayed to whatever host a 3xx named. Every credential-classed
  header is now deleted on a host change. Same-host redirects are unchanged and
  still re-derive `Authorization` (#248).

- `--dry-run` no longer prints the last four characters of the token. The
  Authorization preview is now a bare `****`.

- Documentation: `guide.md` and `SKILL.md` printed the old positional order for
  `backup-job-report` and `backup-job-report-summary`, and `SKILL.md`,
  `README.md` and `governance.md` claimed `--agent` implies `--yes`. All
  corrected against the binary.

### Removed

- The `reports-account` and `companies-fully-managed-ng` sync resources. See
  the `### Changed` entry above for the replacements.

### Security

- `golang.org/x/text` bumped to v0.39.0 (GO-2026-5970).

### Known limitations

- This release is not live-verified. The 2026-06-05 badge was earned against
  the 4.24.0 binary and the engine swap invalidated it, so the connector is
  back to `awaiting`. Nothing in this release has been exercised against a real
  Servosity tenant.

## [0.4.0] - 2026-07-06

### Removed
- `issues archived` (`GET /issues/archived/`) and `issues ignored`
  (`GET /issues/ignored/`) are removed from the partner surface. Both endpoints
  are admin-scoped and return HTTP 403 for the reseller-scoped
  `SERVOSITY_MSP_TOKEN` this connector ships, so they never worked here. The
  removal spans every surface: the two CLI subcommands, the MCP code-orchestration
  endpoint table (the `servosity-msp_search` / `servosity-msp_execute` tools),
  the `sync` resource map + store primary-key map, and the `guide.md` / `SKILL.md`
  docs. Admin functionality lives in Servosity's separate internal admin CLI
  (admin-token-scoped), not this partner connector. The
  reprint-durability requirement is documented in `docs/reprint-survival.md` and
  machine-pinned in `handfixes.json`. `issues attention`,
  `archive`/`ignore`/`reactivate` and the `issues` table's `ignored_until` field
  are partner-scoped and unaffected (#178).

## [0.3.1] - 2026-06-16

### Fixed
- Authentication: `servosity-cli` / `servosity-mcp` now send the partner token
  with the required `Token ` scheme on the `Authorization` header. The Servosity
  API authenticates `SERVOSITY_MSP_TOKEN` via Django REST Framework's
  `TokenAuthentication`, which rejects a bare token value with HTTP 403 on every
  data endpoint; the documented bare-token setup now works as written. The MSP
  token path normalizes to the `Token ` scheme, so a value that already carries
  a scheme prefix (the `SERVOSITY_MSP_TOKEN="Token <token>"` workaround) is not
  double-prefixed. Thanks to @sonofcar102 for the detailed report (#78).

### Changed
- Regenerated the vendored `servosity-cli` / `servosity-mcp` source from
  cli-printing-press 4.24.0 and re-rendered the templated skill surfaces. No
  changes to command names or flags; the fleet mirror, snapshot history, search,
  and the reporting/revenue commands (`qbr`, `fleet-health`, `email-draft`,
  `backup-facts`, `storage-trend`, `unprovisioned`, `triage`) behave as before.

## [0.2.0]

### Changed
- Engine upgrade from the 2026-06-05 reprint: the fleet CLI grows a reporting and
  revenue surface on top of the morning-sweep commands.

### Added
- `qbr` / `qbr-all`: the backup section of a client's Quarterly Business Review as
  Markdown, HTML, or PDF - one client or the whole book in one pass.
- `email-draft --stale`: ready-to-paste follow-up email bodies for every client
  with a stale backup, filled from the local store.
- `fleet-health`: one fleet-wide scorecard (24h job success rate, stale companies,
  open issues) with week-over-week deltas.
- `bill --reconcile`: line-by-line comparison of your monthly Servosity bill
  against a CSV of what you invoice your clients - surfaces over/under-charges.
- `unprovisioned`: agents installed at clients but not yet pulling backups,
  ranked by client - the lost-revenue surface.
- `storage-trend`: linear-regression forecast of when a client hits a storage
  capacity threshold, from locally captured measurements.
- `restore-queue watch`: one terminal pinned on every client's restore queue
  during a DR event, printing diffs per tick.
- `backup-facts`: one row-per-backup view across every backup type with
  freshness-derived health.

### Removed
- `clear`, `stale-issues`, `company show`, `find`, and `restore-queue list` from
  the previous engine. `triage` now carries the batch issue mutations
  (ignore/archive/reactivate/comment) with the opt-in `--dry-run` preview;
  `search` replaces `find`; `restore-queue watch --once` replaces
  `restore-queue list`.

## [0.1.1] - 2026-06-02

### Changed
- First marketplace-ready release: one-click `.mcpb` install, validated plugin
  manifest, and registry metadata aligned for submission. No CLI/behavior change
  from 0.1.0.

## [0.1.0] - 2026-05-26

### Added
- Initial msp-skills release: Servosity CLI (`servosity-cli`) + MCP server
  (`servosity-mcp`).
- Fleet-wide backup triage, stale-backup detection, and cross-engine analytics.
- Local fleet mirror with snapshot history so the partner portal's per-page
  views become one query.
- Cross-agent install: Claude Desktop `.mcpb`, Claude Code / Codex / Cowork,
  GitHub Copilot, Gemini CLI, ChatGPT (remote), Microsoft 365 Copilot (remote),
  Hermes, and OpenClaw.
