# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.8] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.7] - 2026-12-16

### Security
- Updated the CLI and MCP server to Go 1.26.12 and `mcp-go` v1.8.0.
- The MCP setup examples use `ZOOM_PHONE_MCP_READ_ONLY=1` for read-only access. To enable writes, set `ZOOM_PHONE_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Operation log reports preserve the next page token, including a token of `0`, when fetching more results.

## [0.1.6] - 2026-11-14

### Fixed
- **The `zoom-phone_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).
- **Signing in again after a token expires no longer fails.** Once the saved access token expired, the next run's token request could be refused with `credkit: withheld from outbound request`, and every call failed until the saved token was removed from the config file. The token request sent the client pair as HTTP Basic, whose encoding can match a piece of the expired token, and that token may go only to the Zoom API. Both token requests (`auth login` and the automatic one) now send `client_id` and `client_secret` in the form body, which Zoom accepts; the pair still goes only over https to Zoom's token endpoint ([#698](https://github.com/Servosity/msp-skills/issues/698)).

## [0.1.5] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.4] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.3] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **A withheld row no longer fails `sync`.** `sync` names the withheld row IDs on stderr and in its summary (`"withheld"`), still exits 0 when every other row stored, and keeps that resource's checkpoint, so the next run fetches the row again (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.2] - 2026-11-09

### Changed
- **Lower startup cost.** The credential check over the program's own fixed text and the local store's fixed SQL statements reads its verdict from a table built for this connector, instead of decoding that text again in every process (about 0.5 CPU-s at startup and 0.4 CPU-s on each store open). A credential in that text is withheld exactly as before (#662).

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).
- **One withheld row no longer stops a sync.** A row the credential check keeps out of the local store is skipped instead of failing its whole batch: every other row is stored, `sync` names the withheld row IDs and exits non-zero, and that resource's checkpoint stays put, so the next run fetches the row again (#612).
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.1] - 2026-11-06

### Fixed
- Windows: finishing with a saved account's profile lock now closes the lock file before the command carries on, so the accounts folder can be renamed or removed straight afterwards instead of failing with "Access is denied".

## [0.1.0] - 2026-11-06

### Added
- Zoom Phone CLI and MCP server covering the Zoom Phone API (420 MCP tools), with a local SQLite mirror filled by `sync`.
- `e911 audit`: users, common areas and sites with a missing or unverified emergency address, sites with no emergency service location, BYOC numbers needing a carrier update.
- `routing trace` and `routing audit`: where one number rings for business and closed hours, and an account-wide sweep for dead IVR targets, empty call queues, orphaned auto receptionists and missing holiday hours.
- `numbers inventory`, `devices health`, `footprint` and `callbacks`: number and desk-phone hygiene by site, everything one user holds, and external callers still waiting for a call back.
- `offboard`: an ordered removal plan for a departing user; `--apply` sends it after a live re-check of the user and of every group family.
- `accounts connect` and `fleet`: one saved profile per client Zoom account, and any read (or sync) run across all of them with an account column.
- Server-to-Server OAuth (`account_credentials` grant) with the Account ID, Client ID and Client Secret.
- The shared credential kit on both binaries: output, local files, the local store, child processes and outbound requests all pass it, and a credential only goes to the configured API origin and Zoom's token hosts.
