# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.20] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.19] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `AVANAN_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one. A browser request from an Origin other than loopback gets 403 unless that origin is listed in `AVANAN_MCP_HTTP_ALLOWED_ORIGINS`.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `AVANAN_MCP_READ_ONLY=1` for read-only access. To enable writes, set `AVANAN_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.18] - 2026-11-14

### Fixed
- **The `avanan_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.17] - 2026-11-11

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.16] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.15] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **A withheld row no longer fails `sync`.** `sync` names the withheld row IDs on stderr and in its summary (`"withheld"`), still exits 0 when every other row stored, and keeps that resource's checkpoint, so the next run fetches the row again (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.14] - 2026-11-09

### Changed
- **Lower startup cost.** The credential check over the program's own fixed text and the local store's fixed SQL statements reads its verdict from a table built for this connector, instead of decoding that text again in every process (about 0.5 CPU-s at startup and 0.4 CPU-s on each store open). A credential in that text is withheld exactly as before (#662).

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).
- **One withheld row no longer stops a sync.** A row the credential check keeps out of the local store is skipped instead of failing its whole batch: every other row is stored, `sync` names the withheld row IDs and exits non-zero, and that resource's checkpoint stays put, so the next run fetches the row again (#612).
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.13] - 2026-11-05

### Fixed
- Output that holds no credential is no longer replaced by "withheld ... it carried a credential". Long or rich text, such as HTML email with Outlook Safe Links or long incident reports, ran out the shared credential kit's checking budget and was withheld as if it carried a credential. A credential the program holds is still withheld ([#571](https://github.com/Servosity/msp-skills/pull/571)).

## [0.1.12] - 2026-11-05

### Security
- **Rebuilt on CLI Printing Press 4.34.0** ([GHSA-jh26-vhqh-692c](https://github.com/advisories/GHSA-jh26-vhqh-692c)). The MCP server's HTTP mode refuses to start until `AVANAN_MCP_HTTP_TOKEN` is set, every request must send that token as a bearer header, and any address other than loopback also needs `--tls-cert` and `--tls-key`. The default stdio transport is unchanged. Dependencies: `mark3labs/mcp-go` v0.57.0, `golang.org/x/text` v0.42.0.
- Every credential the CLI and the MCP server hold is withheld from every output by the shared credential kit, whatever its source: the config file (including its `[headers]` table), the credentials file, environment variables, the `auth login` flags, session tokens either one mints or re-mints, and the MCP HTTP token. Stdout and stderr, every MCP tool result, `--deliver` copies, run receipts, the response cache, the local store, the job ledger, feedback log, teach logs, saved profiles and the learn journal all check each write: a write that repeats a credential is replaced by a withheld notice or not stored. Short values are withheld too, so a short credential or `[headers]` value can withhold more output than strictly needed.
- Vendor error bodies are masked for every credential the client holds, including session tokens it obtained itself. The token handshake refuses plain `http://` to any non-loopback host, never follows a redirect, and reports only the status, never the vendor's response body. `auth login` output no longer includes the application ID.
- A credentials-file value replaced by an environment variable is withheld as well, and so is a session token in a handshake answer that the CLI then rejects. The CLI and the MCP server never request the auth endpoints as data, including through a redirect.
- A held credential is found in base64, base32 or hex, ROT13, JSON, HTML or percent escapes, including one encoding inside another. The CLI and the MCP server refuse to send a held credential to any host other than the configured Avanan API, and start no child process that carries one in its arguments or environment. Credentials in every config and credentials file a run could select (including one under `--home` or the last of several `--config` flags, even after a `--` taken as a flag value), written in any TOML form, and in a malformed or legacy file (TOML escapes decoded), are held when the program starts, so an early error such as a mistyped flag cannot print one.
- A value under a credential flag or `base-url` in `profiles.json` is withheld from every output, every duplicate and nested value included, and from a file that does not parse.
- The credential fields of an `import` record or a typed `--stdin` body are withheld from the `--dry-run` preview.
- A `--stdin` body is held whole before anything prints, so a preview or a result that repeats it is withheld.
- `feedback --stdin` records its note again; a held credential pasted into it is still withheld.
- The learn journal stores `AVANAN_LEARN_SESSION` hashed, records flag names the command does not declare as `<undeclared>`, and withholds a whole entry that repeats a held credential.

### Changed
- A saved run profile keeps only output, data-source and read-filter flags: `profile save` refuses any other, and a credential, base URL, `--deliver` sink or `--yes` left in `profiles.json` by an older version or a hand edit is ignored. Run `auth login` with the credential directly.
- Credentials go only to the base URL the run really uses: `auth login --region` or `--base-url`, then `AVANAN_BASE_URL`, then the selected config. A vendor host beside it no longer counts.
- `remediate` refuses to send anything without `--yes`; `--dry-run` previews the request. A restore counts as applied only when Avanan reports it restored or the message moves out of quarantine.
- `msp fleet` reads the tenant list: run `avanan-cli sync --resources msp-tenants` (was `--resources msp`). In `sync`, `msp` now mirrors MSP partners and the new `msp-usage` mirrors usage.
- `import --dry-run` is now the global `--dry-run` flag; the same spelling still works.
- `msp list-tenants`, `list-users`, `list-daily-usages` and `list-monthly-usages` no longer offer `--request-data-msp-id` or `--request-data-scroll-id`: neither flag was ever sent.
- New: `local-data` and `local-data purge` (shows, then with `--yes` erases, this machine's local store, cache and learn journal), `AVANAN_MCP_READ_ONLY=1` (read-only MCP tools) and `AVANAN_NO_LOCAL_DATA=1` (no local copy of responses).

### Fixed
- An HTTP 200 whose `responseEnvelope.responseCode` reports a failure is now a failure in every command and MCP tool, not a success.
- `action post-entity --wait` and `action post-event --wait` poll every task Avanan returns and exit non-zero when a target has no task, never finishes, or fails. `remediate --wait` does the same per target.
- `mirror` fails, and records nothing as fresh, when any resource is incomplete. It now mirrors the spam blacklist (ten exception tables), drops exceptions Avanan no longer lists, and `exceptions find` / `exceptions audit` ask you to re-run `mirror` when the store holds rows from an older version.
- `exceptions find` matches domains on label boundaries (`example.com` no longer matches `badexample.com`), keeps every selector of a multi-field exception, and `exceptions audit` compares entries within one tenant only.
- `campaign` counts recipients from the `to`, `recipients`, `cc` and `bcc` arrays; `msp fleet` reports real seat counts; `doctor` treats the default US gateway as configured.
- `remediate --event` sends the event action field Avanan's event endpoint expects (`eventActionName`).
- With `AVANAN_NO_LOCAL_DATA=1`, `mirror` refuses like `sync`, and `remediate` keeps no local action log.
- A gzip-compressed HTTP 200 whose envelope reports a failure is now a failure as well.

## [0.1.11] - 2026-10-23

### Fixed
- The `api` command's follow-up hints now tell you to run `avanan-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name, which is not installed.

## [0.1.10] - 2026-10-22

### Security
- The MCP server drops the flags whose values name a file or directory on the machine that runs it (for example --db, --output) from its tool schemas and refuses them by name, instead of advertising them and ignoring them silently. The command line keeps every flag.

## [0.1.9] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `avanan-cli exceptions delete create` ran `avanan-cli exceptions delete ap-exception`, POST `/v1.0/exceptions/{exc_type}/delete/{exc_id}`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `avanan-cli action post-entity` (POST `/v1.0/action/entity`; dispatches an action (quarantine, restore, ...) on a mail or file entity)
  - `avanan-cli exceptions delete ap-exception` (POST `/v1.0/exceptions/{exc_type}/delete/{exc_id}`)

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

## [0.1.6] - 2026-10-02

### Fixed

- Expose executor request schemas in MCP endpoint discovery, including required inputs, wire-key case, nested bodies, and known enum values. Search now finds request fields and exact short enum values (#351).
- Preserve separate path, query, header, and body inputs, including endpoints that reuse a name in more than one location. Existing CLI commands and custom workflows are retained.
- Install the existing Avanan signing transport for MCP requests so they use the same authenticated request path as the CLI.

## [0.1.5] - 2026-09-28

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

## [0.1.4] - 2026-09-10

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

## [0.1.3] - 2026-09-01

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

## [0.1.2] - 2026-08-26

### Fixed
- **An agent could point this connector's local database at any file on the machine.**
  The MCP server forwarded a `db` argument straight through to `sync`, and the store runs a
  migration that drops and rebuilds its tables. A tool call naming another application's SQLite
  file would therefore rewrite that file. The MCP surface now refuses arguments that name a
  filesystem location - by name, and by what the flag's own help text says it does, so a newly
  generated path flag is refused before anyone has to notice it. Nothing an agent could
  legitimately call changed.

- **The MCP Registry listing was being rejected.** The one-line description was 107 characters
  against a 100-character limit, so every publish failed validation after the release itself
  had already succeeded. Shortened, and the whole fleet is now checked against the registry's
  own schema before publishing.

### Changed
- Every source file now carries one project copyright line (`Copyright 2026 Servosity Inc. and msp-skills contributors`) instead of the ten different strings the fleet had accumulated; individual contributor credit moved to the repository `NOTICE`. Source headers only, no behaviour changed.

## [0.1.1] - 2026-08-26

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
  authenticate. Now declared on every install channel: `AVANAN_BASE_URL`, `AVANAN_TOKEN`, `AVANAN_USER_AGENT`, `PRINTING_PRESS_CLIENT_PROFILE`.

## [0.1.0]

### Added
- Initial msp-skills release of the Avanan connector: `avanan-cli` and the
  `avanan-mcp` MCP server for Avanan (Check Point Harmony Email and
  Collaboration), covering the documented API surface: security events, SaaS
  entities, scopes, actions and their async tasks, anti-phishing and spam
  exceptions, all five sectool exception families, MSP tenants, users, licenses,
  add-ons, and monthly and daily usage, mis-classification reporting, SOAR entity
  fetch and notify, and both `.eml` download paths.
- The sectool exception surface and the SOAR and download helpers that the
  published SwaggerHub spec omits entirely, reconstructed from the vendor
  reference guide and cross-checked against the shipping Cortex XSOAR and
  Microsoft Sentinel integrations (about 15 operations).
- Dual-mode authentication chosen from the configured host: the legacy
  `*.avanan.net` signed handshake and the Infinity Portal bearer exchange. The
  signed handshake implements the `requestString` term the published docs leave
  out, signing and sending through one code path so a mismatch cannot surface as
  a 401 that looks like a bad credential. `--region` covers all seven isolated
  legacy farms plus the two confirmed Infinity Portal gateways (`infinity`,
  `infinity-us`); a tenant on any other Infinity gateway points `auth login` at
  it with `--base-url` or `AVANAN_BASE_URL`, since guessing an unverified
  gateway host fails identically to a bad credential.
- `remediate --wait` can actually observe the thing it waits for. Both poll
  loops read through the response cache, which is keyed on path and params, so
  every iteration after the first saw the pre-action state: an entity that
  flipped three seconds after submission was still reported unchanged two
  minutes later. They now bypass the cache.
- A submission that returns no task id is confirmed against the entity's own
  state rather than assumed applied. Google Mail applies these actions
  asynchronously without a task, so a 200 means accepted, not landed.
- The mirror walks every page instead of stopping at two. Avanan's `scrollId` is
  a stable server-side cursor handle that repeats on every page while the
  records advance, and the walk treated an unchanged value as a looping server.
  A 24-hour window that previously reported 605 records now stores 3,788.
- `remediate quarantine` and `remediate restore` work at all. They sent a
  hardcoded `entityType: "email"`, which the API answers with HTTP 500
  `internal_error[KeyError]`; the type is per-platform and per-entity, so it is
  now read from the entity itself (with `--entity-type` to override).
- `remediate --wait` polls with the scope the task endpoint requires in its
  query string, reports a poll that could not be made instead of silently
  timing out, treats a synchronous action that returns no task id as applied,
  and no longer implies failure when a task lags an entity that already moved.
- Entity records are stored instead of silently dropped. Their identifier is
  nested at `entityInfo.entityId` and absent from the top level, so the flat
  identifier lookup skipped every one: a live mirror fetched 343 entities,
  stored none, and exited 0, leaving every offline command that reads entities
  answering from a table that had never been written.
- `mirror` also fails when a resource returns records and stores none of them.
  That is a record-shape mismatch rather than a thin day of data, and it is what
  hid the entity bug above behind a successful-looking run.
- The signing transport authenticates only the configured host. It runs once
  per redirect hop and after `CheckRedirect`, so a cross-host 3xx previously got
  a freshly signed request even though `CheckRedirect` had just stripped the
  token - and because the Infinity handshake endpoint was derived from the
  redirect target and the host test was a `cloudinfra` substring match, a
  redirect to a lookalike host was POSTed the raw client secret. `IsInfinityHost`
  is now anchored to `.portal.checkpoint.com`, and a cross-host hop is refused
  with the target host named rather than followed unauthenticated.
- `mirror` exits non-zero, and leaves the sync stamp alone, when the credential
  is rejected or when every requested resource fails and nothing is stored.
  Previously an expired credential 401'd every call, the command exited 0, and
  zero rows were stamped as freshly synced - so every offline command answered
  confidently from an empty mirror.
- Offline SQLite mirror with `sync`, `mirror`, and full-text `search`, so
  cross-tenant and what-changed questions answer from local data instead of an
  O(tenants) API fan-out against an endpoint that rate-limits and publishes no
  quota.
- Seven commands the Avanan API cannot answer in one call:
  - `triage` buckets a window of detections by threat type, severity, and state,
    with the sender domains driving the volume.
  - `campaign` clusters detections into candidate phishing campaigns by sender
    domain and normalized subject, with recipient spread and how many are still
    un-remediated.
  - `timeline` reconstructs one message's history from the local mirror, in order: detection, state
    changes, the actions this CLI submitted, task outcomes, and restore disposition, which
    otherwise spans three endpoints and a task record that ages out.
  - `exceptions find` asks whether a domain, sender, URL, or hash is excepted
    anywhere across all seven engines and nine exception tables at once.
  - `exceptions audit` flags exceptions that contradict each other across
    sub-systems, exact duplicates, and entries that have not matched
    traffic in the mirrored window.
  - `msp fleet` joins licensed seats, add-ons, usage, and detection volume into
    one ranked table across every tenant.
  - `remediate` submits a quarantine or restore, waits for the async task to
    reach a terminal state, and reports the real per-item outcome. It also turns
    the action endpoints' single-scope HTTP 400 into an error naming the scopes
    the credential actually covers.
- `--agent` mode (JSON, non-interactive), `--dry-run` previews on every mutating
  command, typed exit codes, and `export`/`import` for JSONL backup and migration.

### Fixed
- `x-av-date` is now sent as microsecond precision with no zone suffix. The
  server parses this header rather than echoing it, so the previous
  millisecond-plus-`Z` layout made the parse fail and the API answered HTTP 500
  on every request, including requests carrying a deliberately fabricated app
  id. That made a client-side format bug present as a vendor outage or an
  unprovisioned credential. The new layout matches Avanan's own MSP sample
  client (`datetime.datetime.utcnow().isoformat()`) and is recorded in
  `handfixes.json` so a reprint cannot silently revert it.
- Commands no longer refuse to run without `--x-av-req-id` or `--scopes`. The
  press had promoted both to required flags on 32 commands: `x-av-req-id` is a
  transport header the client already generates per request, and `--scopes` was
  required on the `scopes` command itself, so listing your scopes required
  already knowing one. The API remains the enforcement point and answers a
  multi-scope client with an HTTP 400 that names the requirement. Both flags
  are still available for pinning a scope or correlating a request id.
- The entity mirror now sends `requestData.entityFilter` with a `saas` value and
  the window inside it, one pass per platform. It previously reused the event
  query's flat body, so `/v1.0/search/query` answered HTTP 422 "entityFilter
  Field required" and entities stored zero rows while the run still reported
  success. A platform the tenant does not license no longer empties the whole
  entity mirror.
- `mirror` resolves an empty `--scope` to the credential's real scope list
  before fanning out. `Options.Scopes` documented empty as "every scope the
  credential can reach", but an empty list produced one unscoped request, which
  a multi-scope app client rejects on all nine exception sub-systems and the
  sectool paths with HTTP 400. Discovery failure warns and continues, since a
  single-scope credential does not need it.
