# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.2.9] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. On macOS the check includes the file's access-control list and runs on the same open file that is read. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `CONNECTWISE_MANAGE_MCP_READ_ONLY=1` for read-only access. To enable writes, set `CONNECTWISE_MANAGE_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

## [0.2.8] - 2026-11-14

### Fixed
- **`search` finds records named with three capital letters, such as `WEB`, `SQL` or `DNS`.** The local search index skipped every value that was exactly three capital letters, a rule meant for currency and country codes, so a record with that name, such as a server called `WEB`, never reached the index and both `search` and the MCP search tool returned nothing for it. Those values are indexed now. Run `sync` once after upgrading: the first read-write open rebuilds the search index from the records already on disk, and the MCP server opens the store read-only, so it cannot do the rebuild itself ([#464](https://github.com/Servosity/msp-skills/issues/464)).
- **The `connectwise-manage_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

### Security
- **New read-only switch for the MCP server: `CONNECTWISE_MANAGE_MCP_READ_ONLY`.** Setting `CONNECTWISE_MANAGE_MCP_READ_ONLY=1` used to change nothing; every write tool stayed listed and ran ([#688](https://github.com/Servosity/msp-skills/issues/688)). With it set to exactly `1`, the server now lists only tools annotated `readOnlyHint=true`, so `connectwise-manage_execute`, `sync` and `import` are not offered. `connectwise-manage_execute` also refuses every non-GET endpoint before it builds a request, if a client calls it by name. Raw API reads through `connectwise-manage_execute` are not available while the switch is on; the typed read tools are. Any other value, or leaving it unset, keeps every tool.

## [0.2.7] - 2026-11-11

### Fixed
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.2.6] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.2.5] - 2026-11-09

### Fixed
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.2.4] - 2026-10-23

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.
- **Credentials no longer follow a redirect to another server.** If the API answered with a redirect to a different host or port, or from https down to http, the connector forwarded the Basic authorization header built from your public and private keys to it. It now removes every credential header on such a redirect, and refuses to resend a request body (which can carry a secret) anywhere but the server you configured.

## [0.2.3] - 2026-10-22

### Security
- The MCP server no longer forwards a flag whose value names a file or directory on the machine that runs it (for example --db, --input, --output, --config, --home), and refuses any argument the tool schema does not list; both are dropped from the MCP tool schemas and refused by name, so a tool call can neither read or write a local path nor reach another command's file flag. The command line keeps every flag.

## [0.2.2] - 2026-10-21

### Security
- **Rebuilt with Go 1.26.10, which distrusts compromised intermediate certificates in `crypto/x509` (GO-2026-6809).** Go now rejects those certificates itself when it verifies the vendor's HTTPS certificate, so the connector no longer depends on the system trust store having been updated to reject them. No other dependency changed.

## [0.2.1] - 2026-10-15

### Changed
- Rebuilt with Go 1.26.9 (was 1.26.6). Go 1.26.9 includes upstream Go security fixes,
  among them the `net/http` advisories GO-2026-6617, GO-2026-6613 and GO-2026-6612.
  No functional changes.

## [0.2.0] - 2026-09-28

### Added
- **Product catalog.** The connector could not read the ConnectWise PSA product catalog: none
  of the `/procurement/catalog` endpoints were exposed, so an agent searching for "catalog"
  only found `/procurement/products`, and `procurement.get-catalog` was an unknown endpoint.
  Three read-only commands, also reachable through the MCP search and execute tools, now
  cover it: `procurement get-catalog`, `procurement get-catalog-by-id <id>` and
  `procurement get-catalog-count`. `sync --resources procurement-catalog` stores the
  catalog locally, including items never added to an opportunity, agreement, ticket or
  project, with fields like the inactive flag, category, cost and price. It is opt-in, so a
  default `sync` makes no new calls. The API Member's security role needs Product Catalog
  inquire rights. Existing `procurement` commands, their `list`/`get` aliases and the
  `procurement` sync resource (products) are unchanged. Reported by @Xenith-B (#335).

## [0.1.8] - 2026-09-10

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

## [0.1.7] - 2026-09-01

### Fixed
- **Credentials supplied through the environment were written to disk in cleartext.** This CLI
  authenticates with a composite HTTP Basic credential - `CW_COMPANY_ID` plus `CW_PUBLIC_KEY`
  as the username, `CW_PRIVATE_KEY` as the password, `CW_CLIENT_ID` as a header - and every one
  of those is also a persisted config field, with the composed `Authorization: Basic ...`
  header persisted too. Any command that saved the config wrote whatever it had picked up from
  those variables into the config file in cleartext, and wrote the private key a second time
  base64-encoded under `[headers] Authorization`. `auth logout` was the worst case: it saves
  unconditionally, so logging out could CREATE a plaintext credential file where none had
  existed. The save path now restores the config file's own value for any credential that came
  from the environment. **If you have ever run this CLI with those variables set, a cleartext
  copy may already be on disk. Upgrading does not remove it, and neither does `auth logout`** -
  it clears `client_id` and the token fields and reports `Config cleared.`, but leaves
  `company_id`, `public_key`, `private_key` and the `[headers] Authorization` line untouched.
  Delete the file and rotate the API member's keys.

### Changed
- Install and remote-agent documentation corrected against the shipped binaries. The remote
  section named `mcp-remote`, which bridges the opposite direction and cannot publish a local
  stdio server at all; connectors that parse `--transport http` now point at the native flag
  and the rest at `supergateway`. The HTTP endpoint is `/mcp`, not the bare root the docs gave.
  The Windows install path and a fallback paragraph describing an `npx` install that is not
  offered were both wrong and are gone. A new `check_install_docs` gate holds these claims
  against the binaries and installers so they cannot drift again.

## [0.1.6] - 2026-08-26

### Fixed
- **An agent could point this connector's local database at any file on the machine.**
  The MCP server forwarded a `db` argument straight through to `sync`, and the store runs a
  migration that drops and rebuilds its tables. A tool call naming another application's SQLite
  file would therefore rewrite that file. The MCP surface now refuses arguments that name a
  filesystem location - by name, and by what the flag's own help text says it does, so a newly
  generated path flag is refused before anyone has to notice it. Nothing an agent could
  legitimately call changed.

- **The `sync` documentation showed an argument the command does not take.** The README, SKILL, guide and docs page all wrote `sync <resource>`; `sync` takes flags only and syncs every resource, so the documented form failed. Corrected everywhere it appeared.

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
  authenticate. Now declared on every install channel: `CONNECTWISE_MANAGE_BASE_URL`, `CW_API_VERSION`.

## [0.1.4] - 2026-07-10

### Fixed
- The `.mcpb` extension now installs via Claude Desktop → Settings → Extensions. The published manifest previously failed to install for three reasons, all corrected: (1) non-spec top-level keys (`printing_press_version`, `press_provenance`) made Claude Desktop's validator reject the whole manifest - provenance now lives under the spec's `_meta` slot; (2) only one of the required credentials was declared - all five (`CW_COMPANY_ID`, `CW_PUBLIC_KEY`, `CW_PRIVATE_KEY`, `CW_CLIENT_ID`, `CW_SITE`) are now in `user_config` and wired into the MCP server env; (3) the server command pointed at a binary name the release never ships (`ENOENT`) - `platform_overrides` now select the correct per-OS binary. Reported by @jborello (#185).

### Changed
- Bumped the Go toolchain to go1.26.5 (clears the `crypto/tls` standard-library advisory GO-2026-5856).

### Known limitations
- MCPB `platform_overrides` has no CPU-architecture axis, so this release covers Apple-Silicon macOS and amd64 Linux/Windows; Intel macOS and arm64 Linux still need a launcher shim or universal binaries (tracked upstream in cli-printing-press).

## [0.1.3] - 2026-06-22

### Fixed
- `workload` no longer times out on tenants with years of ticket history: it now loads **only open tickets** (filtered in SQL via `cwLoadOpenTickets`) instead of the full history, so it scales with open-ticket count. Reported by @Xenith-B (#146).
- `search` in auto mode no longer hangs on a slow live API for a large tenant: the live-search leg is now bounded and falls back to local FTS on a timeout (not only on a network error). Reported by @Xenith-B (#146).

### Changed
- Documented the **large/historical tenant playbook** across SKILL.md, guide.md, README, and the MCP `context` tool's `query_tips`: scope a heavy sync with a conditions filter (`sync --param "conditions=lastUpdated > [<iso>]"`), keep reads local (`--data-source local` / `--type`), and raise `--timeout` on big datasets. Corrected the prior claim that sync is incremental - ConnectWise list endpoints declare no temporal-filter parameter, so a plain sync re-fetches in full and `--since` has no effect on the sync itself (#146).
- Regenerated on the printing-press 4.24.0 engine: more reliable fleet sync, corrected pagination across large result sets, robust numeric-ID handling, and dependency security updates. Same commands and workflows, sturdier local mirror.

## [0.1.1] - 2026-06-06

### Changed

- skill: connectwise-manage - ConnectWise Manage PSA connector UPDATE to 4.22.0 reprint, zero-review pipeline (#33)
- fix(install): honor GITHUB_TOKEN/GH_TOKEN in fetch_stdout across all skills (#31)
- feat(surfaces): generate every skill-enumerating surface; media on GitHub; Servosity live-verified (#21)

## [0.1.0]

### Added
- Initial msp-skills release: `connectwise-manage-cli` + `connectwise-manage-mcp` covering
  the ConnectWise PSA (Manage) REST surface - service, time, company, finance, project,
  sales, procurement, and system - as typed subcommands and MCP tools.
- Cross-entity views the portal can't compose: `unbilled` (closed/touched tickets with no
  time logged), `account` (company 360 card), `agreement-burn` (hours vs allotment with
  over-limit flag), `board` (grouped triage view), `stale` (no-update tickets, oldest
  first), `workload` (open count + oldest age per tech).
- Typed conditions query builder: `condition build` assembles a validated ConnectWise
  conditions expression from flags; `condition explain` breaks an existing one into clauses.
- Offline SQLite sync (incremental, resumable) with FTS5 full-text `search` and
  `analytics` (count / group-by) over synced data.
- Agent ergonomics: `--agent` mode (JSON, non-interactive), `--dry-run` previews,
  `--select`/`--compact` field control, `profile` saved flag sets, `doctor` health check.
