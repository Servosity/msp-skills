# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.28] - 2026-12-17

### Security
- **The MCP server's HTTP transport is stricter.** `--transport http` needs `NINJAONE_MCP_HTTP_TOKEN` set to a token of at least 32 characters and refuses to start with a shorter one. A browser request from an Origin other than loopback gets 403 unless that origin is listed in `NINJAONE_MCP_HTTP_ALLOWED_ORIGINS`.
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `NINJAONE_MCP_READ_ONLY=1` for read-only access. To enable writes, set `NINJAONE_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.27] - 2026-11-14

### Fixed

- **The `ninjaone_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.26] - 2026-11-13

### Fixed
- **`ninjaone_read` can now read every item of a long list from an endpoint that does not page.** An endpoint such as `alerts.get` (`/v2/alerts`) took no paging parameters, so it came back as the first 50 alerts with no way to read the rest. An answer cut for size now carries `next_cursor` (`_pp_next_cursor` when the list sits inside an object; the object's own fields are kept, except one too large to share an answer with any item, which is left out and named under `_pp_omitted_members`); pass it back as `params._pp_cursor` to read the following items. `_pp_cursor` is never sent to the API: the list is fetched again and read from where the last answer stopped, and an endpoint that pages on its own refuses it. A cursor continues only the request it came from: the same endpoint with the same params. An item too large for any answer is reported with a preview under `item_too_large` instead of disappearing. An answer that is not cut is unchanged (reported by @mcjon3z, [#704](https://github.com/Servosity/msp-skills/issues/704)).

## [0.1.25] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.24] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.23] - 2026-11-09

### Fixed
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.22] - 2026-11-04

### Fixed
- **The custom-fields reports sync again after the first run.** Since 0.1.21, an incremental `sync` sent its checkpoint as `updatedAfter=<date>` to `queries-custom-fields`, `queries-custom-fields-detailed`, `queries-scoped-custom-fields` and `queries-scoped-custom-fields-detailed`, and NinjaOne answered HTTP 400, so every sync after the first one failed those reports and their stored data stopped updating. These four reports are now read whole on every sync (a `sync_warning` event with reason `resource_not_incremental`), as in 0.1.20. The MCP server's query tips no longer suggest `updatedAfter` for incremental fetches (reported by @Xenith-B, #496).

## [0.1.21] - 2026-10-27

Rebuilt on CLI Printing Press 4.34.0 (the press upgrade that carries the fix for [GHSA-jh26-vhqh-692c](https://github.com/mvanhorn/cli-printing-press/security/advisories/GHSA-jh26-vhqh-692c)).

### Security
- **HTTP mode needs a token.** `ninjaone-mcp --transport http` refuses to start until `NINJAONE_MCP_HTTP_TOKEN` is set, every request must send it as `Authorization: Bearer <token>`, the server listens on `127.0.0.1:7777` by default, and any other address also needs `--tls-cert` and `--tls-key`. The interim advice not to use HTTP mode is removed from the docs; remote agents (ChatGPT, Copilot Studio, the Gemini app) can be wired up again through a hosted HTTPS endpoint.
- **The MCP server is split into a read tool and an execute tool.** A state-changing call through `ninjaone_execute` sends nothing until the call also passes `confirm: true`.
- **New operator switches**, declared in the Claude Desktop bundle, the MCP Registry entry and every config in mcp-install.md: `NINJAONE_MCP_READ_ONLY=1` exposes only read-only tools and makes the execute tool refuse writes; `NINJAONE_NO_LOCAL_DATA=1` keeps no local copy of API responses; `NINJAONE_MCP_HTTP_TOKEN` (above).

### Added
- `low-disk`: every synced volume under a free-space floor (`--min-free-pct`, default 10, or `--min-free-gb`), worst first, with device and organization.
- `bitlocker-gaps`: every synced volume whose BitLocker protection is not PROTECTED, grouped by organization; Windows devices only unless `--all-os`.

### Changed
- **Two command paths were renamed by the press.** `alert reset alert-set-activity-data <uid>` is now `alert item-reset alert-set-activity-data <uid>`, and `document-templates archive document-template <id>` / `document-templates restore document-template <id>` are now `document-templates item-archive document-template <id>` / `document-templates item-restore document-template <id>`. Each still calls the same endpoint; update scripts that used the old paths. (`document-templates archive` and `document-templates restore` on their own, which act on several templates, are unchanged.)

### Fixed
- **Every list is read to the end.** NinjaOne lists that page by the last item id (`/v2/devices`, `/v2/organizations` and others) and the `/v2/queries/*` reports that page by a cursor object are now followed to the last page by `sync`, `export`, the `--all` reads and the MCP tools, instead of stopping after the first page.
- **Report rows keep their own identity.** In the local store, rows of a `/v2/queries/*` report whose rows carry no id of their own (disks, antivirus status, logged-on users, processors, software, volumes, Windows services) are kept apart per device and per position in the report, so two processors with the same name stay two rows; such rows carry a `_ninja_row_ordinal` field, and those reports are always synced from the first page. Every documents row of an organization is kept instead of collapsing into one. A complete, unfiltered `sync` of a report now replaces that report's stored rows, so a title that was uninstalled no longer lingers and an upgraded version replaces the old one. For the reports above, whose rows are keyed by position, a sync writes rows only when it walked the whole report, and then replaces the stored report in one step (`workflow archive` too); a capped sync (`--max-pages`, `--latest-only`) writes nothing, leaves the stored rows exactly as they were and says so (event `report_not_stored`), and a sync that fails on a page writes nothing and fails that resource, and `--no-prune` does not apply to them, because a row with no id has nothing to keep (event `no_prune_not_applicable`). For every other report, `--no-prune` keeps rows the report stopped returning, and a filtered, resumed, capped or failed sync deletes nothing; `pageSize` is not a filter.
- **A filtered sync of the position-keyed reports is refused.** Any parameter other than `pageSize` (and `include` on volumes), for example `--resource-param queries-software:installedAfter=2026-01-01` or `queries-windows-services:state=STOPPED`, makes `sync` refuse that report before sending a request, name the parameter, and exit non-zero; the other resources of the run still sync. Use the live `queries get-...` command for a filtered question.
- **`backup-coverage` reads the documented backup usage report**, and `bitlocker-gaps`, `low-disk` and the volume reports sync the BitLocker data the report only returns on request.
- **An error from the token endpoint is shown with every credential withheld,** like every other error.

## [0.1.20] - 2026-10-23

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an OAuth token endpoint error echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.
- **The token request no longer follows a redirect to another server.** `auth login` and the automatic sign-in sent the token request, with your client secret, on to whatever host a redirect from the token URL named. A redirect off the token server now fails instead.

### Fixed
- **`--dry-run` sends nothing, not even a token request.** With no saved token, a dry run used to request one first, sending your client ID and secret to the token URL and saving the token, although a dry run promises that no request is sent. `auth login --dry-run` now also only shows the request it would make, and `auth set-token --dry-run` and `auth logout --dry-run` no longer save or clear your stored credentials.

## [0.1.19] - 2026-10-22

### Security
- The MCP server no longer forwards a flag whose value names a file or directory on the machine that runs it (for example --db, --input, --output, --config, --home), and refuses any argument the tool schema does not list; both are dropped from the MCP tool schemas and refused by name, so a tool call can neither read or write a local path nor reach another command's file flag. The command line keeps every flag.
- The MCP server no longer opens a local file named by a binary multipart (upload) field and sends it to the vendor; run such an upload with the CLI.

## [0.1.18] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `ninjaone-cli alert reset create` ran `ninjaone-cli alert reset alert-set-activity-data`, POST `/v2/alert/{uid}/reset`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `ninjaone-cli alert reset alert-set-activity-data` (POST `/v2/alert/{uid}/reset`)
  - `ninjaone-cli checklist archive-template` (POST `/v2/checklist/archive`)
  - `ninjaone-cli device patch submit-ospatch-apply` (POST `/v2/device/{id}/patch/os/apply`)
  - `ninjaone-cli device reboot devices` (POST `/v2/device/{id}/reboot/{mode}`)
  - `ninjaone-cli device script run-on-device` (POST `/v2/device/{id}/script/run`; runs a script or built-in action on a device)
  - `ninjaone-cli device windows-service control` (POST `/v2/device/{id}/windows-service/{serviceId}/control`)
  - `ninjaone-cli devices node-approval-operation` (POST `/v2/devices/approval/{mode}`; approves or, with mode REJECT, rejects the listed devices waiting for approval)
  - `ninjaone-cli document-templates archive document-template` (POST `/v2/document-templates/{documentTemplateId}/archive`)
  - `ninjaone-cli knowledgebase archive-knowledge-base-articles` (POST `/v2/knowledgebase/articles/archive`)
  - `ninjaone-cli organization archive-checklists` (POST `/v2/organization/archive`)

### Security
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.1.17] - 2026-10-13

### Changed
- Built with Go 1.26.9 (was 1.26.6). This fixes three Go `net/http` security advisories that `govulncheck` found reachable in the previous build: GO-2026-6617 (an HTTP/2 crash), GO-2026-6613 and GO-2026-6612. No commands, flags or output changed.

## [0.1.16] - 2026-10-02

### Fixed

- Expose executor request schemas in MCP endpoint discovery, including required inputs, wire-key case, nested bodies, and known enum values. Search now finds request fields and exact short enum values (#351).
- Preserve separate path, query, header, and body inputs, including endpoints that reuse a name in more than one location. Existing CLI commands and custom workflows are retained.

## [0.1.15] - 2026-09-28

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

## [0.1.14] - 2026-09-10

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

## [0.1.13] - 2026-09-01

### Added
- **`NINJAONE_NO_CONFIG_WRITE=1` keeps every credential off disk.** Set it and the CLI mints a token per
  invocation instead of caching one in `config.toml`. The MCP server honours the same switch,
  which it previously could not: it resolved its own config path and ignored `--config`
  entirely, so a Claude Desktop setup kept a plaintext token cache even when the CLI had been
  told not to write one. `auth logout` still clears a config that already exists - the switch
  suppresses credential writes, not the erase.

### Changed
- Install and remote-agent documentation corrected against the shipped binaries. The remote
  section named `mcp-remote`, which bridges the opposite direction and cannot publish a local
  stdio server at all; connectors that parse `--transport http` now point at the native flag
  and the rest at `supergateway`. The HTTP endpoint is `/mcp`, not the bare root the docs gave.
  The Windows install path and a fallback paragraph describing an `npx` install that is not
  offered were both wrong and are gone. A new `check_install_docs` gate holds these claims
  against the binaries and installers so they cannot drift again.

## [0.1.12] - 2026-08-26

### Changed
- Every source file now carries one project copyright line (`Copyright 2026 Servosity Inc. and msp-skills contributors`) instead of the ten different strings the fleet had accumulated; individual contributor credit moved to the repository `NOTICE`. Source headers only, no behaviour changed.

## [0.1.11] - 2026-08-26

### Fixed
- **An agent could point this connector's local database at any file on the machine.**
  The MCP server forwarded a `db` argument straight through to `sync`, and the store runs a
  migration that drops and rebuilds its tables. A tool call naming another application's SQLite
  file would therefore rewrite that file. The MCP surface now refuses arguments that name a
  filesystem location - by name, and by what the flag's own help text says it does, so a newly
  generated path flag is refused before anyone has to notice it. Nothing an agent could
  legitimately call changed.

## [0.1.10] - 2026-08-26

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
  authenticate. Now declared on every install channel: `NINJAONE_BASE_URL`, `NINJAONE_TOKEN_URL`.

## [0.1.9] - 2026-08-22

### Fixed
- `doctor`, the CLI's HTTP 400/401/403 error hints and the MCP server's tool-error
  hints no longer tell operators to run `ninjaone-cli auth setup`. This CLI's `auth`
  parent defines `login`, `status`, `set-token` and `logout`; it has never defined
  `setup`. Cobra does not reject an unknown subcommand of a non-root parent, and the
  generated parent returns `cmd.Help()` with a nil error, so `ninjaone-cli auth setup`
  printed the auth help and exited 0 - no "unknown command" error and no non-zero
  exit anywhere in the journey. An operator followed doctor's advice, saw a success
  code and was no closer to configured credentials; because these are agent-first
  CLIs with typed exit codes and an `--agent` mode, an agent performing setup read
  exit 0 as success and moved on unauthenticated. The hints fire exactly when they
  matter - fresh install, rotated secret, new machine, expired token - and this skill
  emits no `auth_instructions` field, so they were the only setup guidance it gave.
  `doctor` now names the variables `auth login` actually reads (`NINJAONE_CLIENT_ID` and `NINJAONE_CLIENT_SECRET`, plus `NINJAONE_OAUTH_SCOPE`
  when the instance needs a scope), and the
  CLI and MCP error paths point at `ninjaone-cli auth login` to re-authenticate. Seven
  occurrences across three files; the same defect affected appdirect, crowdstrike,
  halopsa and ninjaone, the four connectors that scaffold `auth login` rather than
  `auth setup`. Reported by @geekbrownbear (#277).

## [0.1.8] - 2026-08-19

### Fixed
- OAuth client credentials supplied through the environment (`NINJAONE_CLIENT_ID` and
  `NINJAONE_CLIENT_SECRET`) are no longer written to
  `~/.config/ninjaone-cli/config.toml`. `Load()` marks env-supplied values so
  `configForSave()` can keep them off disk, but `SaveTokens()` cleared those
  markers before saving, so every token mint - including the automatic one on an ordinary
  authenticated command, with no `auth login` step involved - rewrote the live client ID and secret into
  the config file in cleartext. That defeats the setups this is meant to
  support, where the secret lives only in the OS credential store (Keychain,
  Windows Credential Manager) and reaches the process as an environment
  variable at launch. The minted access token is still cached there, and an
  explicit `auth login --client-id <id> --client-secret <secret>` still stores
  what you passed it. **Deliberate behaviour change:** credentials that came
  from the environment are no longer persisted by `auth login` either, so a
  shell that later drops those variables must set them again or pass the flags.
  Thanks to @Xenith-B for the report (#266).

## [0.1.7] - 2026-08-17

### Security

- Go toolchain bumped to **go1.26.6**, which fixes **GO-2026-6218** (quadratic
  complexity in `net/url`, reachable from `cliutil.ProbeReachable`). The
  previously released binary was built with go1.26.5 and carried the advisory.
  CI could not catch this: the workflows request `go-version: "1.26"`, which
  resolves to the latest patched Go, so the security gate scanned a patched
  toolchain while the build honoured the pinned one. See issue #210.

## [0.1.6] - 2026-07-10

### Fixed
- Device tagging now works through the MCP server. The code-orchestration executor substituted only numeric path parameters, leaving string-typed ones (e.g. `{assetType}`, `{entityType}`) as literal template tokens in the request URL - which broke `tag.set-for-asset`, `tag.batch-update`, and the `custom-fields` endpoints that carry a string path segment. String path parameters are now resolved and URL-escaped like numeric ones. Reported by @livewire-it (#186).

### Changed
- Bumped the Go toolchain to go1.26.5 (clears the `crypto/tls` standard-library advisory GO-2026-5856).

## [0.1.5] - 2026-07-07

### Changed

- fix(ninjaone): keep query object cursor paging advancing

## [0.1.4] - 2026-06-18

### Changed

- fix(ninjaone): store the queries-custom-fields* report variants (#137) (#142)

## [0.1.3]

### Fixed
- `sync` now stores correct rows for the device-scoped `/v2/queries/*` report
  endpoints. Every row in this family is keyed by its `deviceId` first, so rows no
  longer collapse. This fixes two distinct symptoms:
  - The endpoints the reporter hit - `queries-antivirus-status`,
    `queries-device-health`, `queries-network-interfaces`,
    `queries-logged-on-users`, `queries-policy-overrides`,
    `queries-raid-controllers`, `queries-raid-drives` - return objects with no
    top-level `id`, so they cached **zero** rows (`all_items_failed_id_extraction`).
  - A second, broader set silently dropped rows **across devices** because the
    generic key fell back to a patch `id` or a `name`: `queries-os-patches`,
    `queries-os-patch-installs`, `queries-software-patches`,
    `queries-software-patch-installs`, `queries-software`,
    `queries-operating-systems`, `queries-computer-systems`, `queries-processors`,
    `queries-volumes`, `queries-windows-services`, `queries-antivirus-threats`
    (e.g. every device running "Windows 11" collapsed to one stored row).
  Each row now keys on `deviceId` plus a per-row discriminator where the resource
  returns many rows per device (`productName`, `threatId`, `interfaceIndex`,
  `userName`, `controllerIndex`, `driveId`, the patch `id`, or `name`); single-row
  reports key on `deviceId` alone. Offline SQL, full-text `search`, and rollups
  like `av-sweep`, `software-audit`, `patch-compliance`, and `os-eol` now see the
  full per-device data. (The four `queries-custom-fields*` report variants are
  tracked separately - their row shape is not yet confirmed, see #137.)
- `sync` now follows the **object-valued** pagination cursor these same
  `/v2/queries/*` endpoints return (`"cursor": {"name": "<token>", …}`). The loop
  previously read only a string cursor, so it stopped after the first page and
  capped each resource at 100 rows (`pagination_cursor_missing`); it now follows
  the `cursor.name` token. String-cursor endpoints are unaffected.
  Thanks to @Xenith-B for the report (#136).

## [0.1.2]

### Fixed
- `sync` now fetches **every** page for NinjaOne's after-id (keyset) endpoints
  (`/v2/devices`, `/v2/organizations`, `/v2/locations`, …). These return a bare
  JSON array and paginate via `?after=<lastEntityId>` with no envelope cursor;
  the loop previously stopped at the first full page and reported a truncated
  dataset (e.g. 1,000 of 1,115 devices) as complete, and `--max-pages 0` had no
  effect. The loop now follows the after-id cursor to completion. Envelope-cursor
  endpoints (`/v2/queries/*`) are unaffected.
  Thanks to @AndrewITLive for the report (#88).

### Changed
- Regenerated on the printing-press 4.24.0 engine: robust numeric-ID handling
  and dependency security updates. Same commands and workflows, sturdier local
  mirror.

## [0.1.0]

### Added
- Initial msp-skills release: the `ninjaone-cli` CLI and `ninjaone-mcp` MCP server
  for the NinjaOne RMM public API, with OAuth2 client-credentials auth.
- Offline SQLite mirror (`sync`, incremental + resumable) with FTS5 full-text
  `search` so fleet-wide reads run with zero API calls.
- Fleet-wide rollups no single API call returns: `patch-compliance`,
  `backup-coverage`, `av-sweep`, `fleet-health`, `stale-devices`, `os-eol`,
  `software-audit`, and week-over-week `drift`.
- Agent-native output across every command: `--agent`/`--json`/`--select`/`--csv`,
  typed exit codes, and an `agent-context` introspection surface.
