# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.7] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.6] - 2026-12-16

### Security
- Updated the CLI and MCP server to Go 1.26.12 and `mcp-go` v1.8.0.
- The MCP setup examples use `ESET_PROTECT_MCP_READ_ONLY=1` for read-only access. To enable writes, set `ESET_PROTECT_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- The `scans` command preserves the page token returned by ESET, including a token of `0`, when fetching the next page.

## [0.1.5] - 2026-11-13

### Fixed
- **The `eset-protect_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.4] - 2026-11-11

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.3] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.2] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.1] - 2026-11-09

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).

## [0.1.0] - 2026-11-07

### Added
- Initial msp-skills release: `eset-protect-cli` and `eset-protect-mcp` for
  ESET PROTECT through the ESET Connect API, covering all 101 operations across
  device, incident, automation, vulnerability, patch, policy, quarantine,
  installer and IAM services, in the eu, de, us, ca and jpn regions.
- Sign-in with an ESET Connect API user (OAuth2 password grant): one-hour tokens
  are minted, cached per region and user, and refreshed on their own; requests
  ESET answers with 202 and a response id are polled until the request
  `--timeout` runs out.
- Per-customer views over a local SQLite mirror of the ESET PROTECT tree:
  `fleet health`, `fleet gaps`, `fleet stale`, `triage` and `detections spread`,
  each row attributed to the customer (COMPANY group) the device belongs to.
- Live per-customer reports: `exposure` (who has a CVE or vulnerable app),
  `patches backlog`, `report customer` (QBR one-pager) and
  `report vulnerabilities`.
- One-call lookups: `devices profile`, `incidents context`, `detections latest`,
  `executables find` and `policies decode` (base64 and LZMA policy settings to
  JSON).
- `respond scan`, `respond isolate` and `respond release` resolve a device by
  name and print the exact ESET task; they send it only with `--yes`, and over
  MCP they only preview. `policies clone` previews the same way.
- The bearer token is sent only to `*.eset.systems` hosts of the configured
  region or to the configured base URL, token requests never follow redirects,
  and `ESET_PROTECT_MCP_READ_ONLY=1` keeps an MCP agent to reads.
- Credentials are held by the shared credential kit from the first instruction of
  each binary: a password, token or MCP HTTP token never reaches stdout, stderr,
  an MCP result, a file, the local store or a request to another host, in any of
  the encodings the kit reads.
- Over MCP, `eset-protect_read` runs reads (including the three POST search and
  batch-get reads) and `eset-protect_execute` previews every state-changing
  call, sending it only when the call carries `confirm: true`.
- HTTP mode (`eset-protect-mcp --transport http`) refuses to start without an
  `ESET_PROTECT_MCP_HTTP_TOKEN` of at least 32 characters, binds loopback by
  default and needs TLS for any other address.
- `--dry-run` sends nothing: no token request, no API call, no `--deliver`
  webhook. `ESET_PROTECT_NO_LOCAL_DATA=1` runs without a local copy of API
  responses, and `local-data purge` erases the mirror, cache and learn journal.
- Built on CLI Printing Press 4.34.2.
