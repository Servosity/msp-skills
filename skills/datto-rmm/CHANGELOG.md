# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.18] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.17] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `DATTO_RMM_MCP_READ_ONLY=1` for read-only access. To enable writes, set `DATTO_RMM_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.16] - 2026-11-14

### Fixed
- **The `datto-rmm_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.15] - 2026-11-11

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.14] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.13] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.12] - 2026-11-09

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).

## [0.1.11] - 2026-11-07

### Changed
- Regenerated on CLI Printing Press 4.34.2 (security advisory [GHSA-jh26-vhqh-692c](https://github.com/advisories/GHSA-jh26-vhqh-692c)) with mcp-go v0.57.0. MCP HTTP mode needs `DATTO_RMM_MCP_HTTP_TOKEN` (32+ characters), binds `127.0.0.1:7777` by default and needs TLS on any other address. Every MCP write previews and sends only with `confirm: true`. `DATTO_RMM_MCP_READ_ONLY`, `DATTO_RMM_NO_LOCAL_DATA`, `DATTO_RMM_MCP_HTTP_TOKEN` and `DATTO_RMM_USER_AGENT` are declared on every install channel; `DATTO_RMM_TOKEN` is no longer required by the Claude Desktop prompt.

### Added
- `fleet udf`: rolls one device user-defined field up across every synced site, with each value's device and site counts and how many devices leave it empty.

### Security
- **Credential handling now runs through the shared credential kit.** One tested implementation replaces this connector's own layer. A held key, secret, token or minted token is withheld from every output, file, store write and MCP result, and is sent only to the API base URL in use, never over plain http or across a redirect to another host. The fixed Datto OAuth client stays out of the held set, so ordinary output naming the word "public" still prints. A saved run profile's base-url password and query values, and a saved proxy password, are held at startup and sent nowhere. The notice is now "[credkit: withheld from stdout: it carried a credential this program holds]".

### Fixed
- **Long exports arrive whole.** `export` hands records to the kit whole, so an export past 20 KiB is not cut off.
- **A site with a proxy password no longer fails `sync`.** The password is replaced by `[redacted]` before the record reaches the local store.
- **A key pair works on its own again.** API commands and the MCP server mint a token from `DATTO_RMM_API_KEY` and `DATTO_RMM_API_SECRET_KEY` on first use; before, they answered 401 until `auth login`.
- **`DATTO_RMM_PLATFORM` routes every request.** Before, it applied only in `auth login`, so a token minted on one platform was sent to the default.
- **Sync, `--all` and `export` read every page**, following Datto's `pageDetails.nextPageUrl`. Before, sync stored only the first page of every list, and stored 0 users.
- **One credential is in effect, and it decides everything.** `DATTO_RMM_TOKEN` in the environment comes first, then a configured API key, then what is stored. The `Authorization` sent and the local store used both follow that one choice, so a `[headers] Authorization` in a config file no longer goes out beside another credential, and two accounts no longer share a local store.
- **`fleet sprawl --refresh` states what is installed now.** An uninstalled app leaves the counts, and so does a device the synced fleet no longer has. A device whose read failed keeps its last list and is named in a warning.
- **A failure Datto reports inside a 200 response fails the read.** A populated `error` field, documented on activity log pages, now makes `fleet sync-gaps` report the partition incomplete, and fails a list read, with or without `--all`, and `export` instead of returning part of the list as all of it.
- `fleet av-gaps`, `fleet device-timeline`, `fleet scorecard` and the local partitions read the documented Datto shapes and enums; one alert counts once.

## [0.1.10] - 2026-10-23

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.9] - 2026-10-22

### Security
- The MCP server no longer forwards a flag whose value names a file or directory on the machine that runs it (for example --db, --input, --output, --config, --home), and refuses any argument the tool schema does not list; both are dropped from the MCP tool schemas and refused by name, so a tool call can neither read or write a local path nor reach another command's file flag. The command line keeps every flag.

## [0.1.8] - 2026-10-21

### Security
- **Rebuilt with Go 1.26.10, which distrusts compromised intermediate certificates in `crypto/x509` (GO-2026-6809).** Go now rejects those certificates itself when it verifies the vendor's HTTPS certificate, so the connector no longer depends on the system trust store having been updated to reject them. No other dependency changed.

## [0.1.7] - 2026-10-15

### Changed
- Rebuilt with Go 1.26.9 (was 1.26.6). Go 1.26.9 includes upstream Go security fixes,
  among them the `net/http` advisories GO-2026-6617, GO-2026-6613 and GO-2026-6612.
  No functional changes.

## [0.1.6] - 2026-09-18

### Changed
### Added
- **`DATTO_RMM_NO_CONFIG_WRITE=1` keeps credential material off disk.** The minted OAuth
  access token stays in memory for the running command and is never written to
  `config.toml`; `auth login` and `auth set-token` refuse to persist under the switch;
  wipes still run. Declared in the bundle prompt, the MCP Registry entry and the
  manual-install JSON.

### Fixed
- **The MCP server resolves its config the way the CLI does.** It used a hard-coded
  `~/.config/datto-rmm-cli/config.toml` and ignored `--config` and the switch above.
- **`workflow archive` no longer reports success when nothing was archived.** It reported
  the number of resources requested, not succeeded, and exited 0 even when every request
  failed. Zero of N now exits non-zero with the true count; partial success still exits 0.

### Changed
- **The Claude Desktop bundle now carries the companion CLI.** Every MCP tool runs the
  CLI under the hood, but the `.mcpb` used to contain only the MCP server, so a one-click
  install on a machine without the CLI failed at the first tool call. The bundle now ships
  both binaries side by side for macOS (universal), Windows x64 and Linux x64. Older
  bundles are unchanged; this release's bundle is the first to include it.
- **The MCP server reports its real version.** `serverInfo.version` used to read
  `0.0.0-dev` (or a hard-coded literal) in every released MCP binary because the release
  build stamped the version into the CLI only. The release now stamps both and checks the
  built server's `initialize` reply against the tag before publishing.
- **Installers verify what they download.** `install.sh` and `install.ps1` now require a
  sealed (immutable) release, verify both binaries against the release's SHA-256 sidecars
  before touching anything, and replace the old binaries in a single transaction that is
  undone if any step fails. (Served from the repository, so this applies to every install
  from now on, not only this version.)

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
  authenticate. Now declared on every install channel: `DATTO_RMM_BASE_URL`, `DATTO_RMM_PLATFORM`.

## [0.1.2] - 2026-08-19

### Fixed
- Open and resolved alerts now cache to the local SQLite mirror. Datto RMM
  identifies an alert only by `alertUid`, which the generic primary-key
  detection did not recognize, so every `sync` consumed alerts and stored none
  of them - `fleet storms`, alert search, and any offline alert query saw an
  empty table while live queries kept working. Reported with a full diagnosis by
  [@zendzipr](https://github.com/zendzipr) ([#258](https://github.com/Servosity/msp-skills/issues/258)).

### Changed
- Regenerated on the printing-press 4.24.0 engine: more reliable fleet sync, corrected pagination across large result sets, robust numeric-ID handling, and dependency security updates. Same commands and workflows, sturdier local mirror.

## [0.1.0]

### Added
- Initial msp-skills release: the Datto RMM CLI and MCP server with full v2 API
  coverage (sites, devices, alerts, jobs, audit, variables).
- Offline SQLite mirror of your whole multi-site fleet, with FTS5 full-text search.
- Fleet-wide analytics no single API call answers: `fleet stale`, `fleet storms`,
  `fleet patch-gaps`, `fleet av-gaps`, `fleet sprawl`, `fleet warranty`,
  `fleet scorecard`, `fleet agent-drift`, `fleet orphans`, and `fleet resolve-storm`.
- `fleet snapshot` and `fleet diff` so any number you report is reproducible later.
- `--agent` JSON mode and `--dry-run` previews for safe agent operation.
