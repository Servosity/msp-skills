# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.6] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.5] - 2026-12-16

### Security
- Updated the CLI and MCP server to Go 1.26.12, `golang.org/x/net` v0.64.0 and `mcp-go` v1.8.0.
- New MCP setup examples use `DOMAIN_CERT_TRACKER_MCP_READ_ONLY=1` to expose only read-only tools. To enable writes, set `DOMAIN_CERT_TRACKER_MCP_READ_ONLY=0` and restart the MCP host. Existing configurations that omit the setting keep their current tools.
- The CLI checks file permissions before loading a saved profile from either the current or legacy location. It refuses profiles that other users can modify.

### Fixed
- Dry runs now preview exports, searches and syncs without opening output files or local databases.
- `doctor` reports an HTML challenge from the API as an error.

## [0.1.4] - 2026-11-12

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
- **A withheld row no longer fails `sync`.** `sync` names the withheld row IDs on stderr and in its summary (`"withheld"`), still exits 0 when every other row stored, and keeps that resource's checkpoint, so the next run fetches the row again (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.1] - 2026-11-09

### Changed
- **Lower startup cost.** The credential check over the program's own fixed text and the local store's fixed SQL statements reads its verdict from a table built for this connector, instead of decoding that text again in every process (about 0.5 CPU-s at startup and 0.4 CPU-s on each store open). A credential in that text is withheld exactly as before (#662).

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).
- **One withheld row no longer stops a sync.** A row the credential check keeps out of the local store is skipped instead of failing its whole batch: every other row is stored, `sync` names the withheld row IDs and exits non-zero, and that resource's checkpoint stays put, so the next run fetches the row again (#612).
- **`sync --concurrency` above 1 no longer interleaves writes.** Its parallel workers shared one event writer that nothing serialized, so `--deliver`, `--receipt-file` and `--audit-dir` could crash or record a receipt hash that did not match the output. Writes are now serialized (#676).

## [0.1.0] - 2026-11-06

### Added
- Initial msp-skills release of the Domain and Certificate Tracker CLI and MCP
  server, built on cli-printing-press 4.34.2. No account or credential needed.
- Client inventory (`clients set`, `clients import`, `clients list`,
  `clients remove`) kept in a local SQLite store. `clients set` and
  `clients remove` preview and exit 2 until `--yes` (or MCP `confirm: true`).
- `sweep`: checks every inventoried domain and host over RDAP, Certificate
  Transparency (crt.sh), live TLS and DNS, stores each result and raises typed
  change events (`domain.expiring`, `cert.expiring`, `ct.new_cert`,
  `dns.changed`, `registrar.unlocked`). A failed check is listed as unverified
  and never replaces the last good result.
- `report`, `renewals`, `issuers audit` (CAA judged per name, RFC 8659) and
  `hosts discover` answer from the local store with no network call.
- `issuers audit` judges each certificate's own SAN list, which `sweep`
  downloads from crt.sh (at most 50 per sweep, once each); a certificate whose
  full name list is not known yet is `names_partial`, never routine. A CAA
  set with an issuer-critical property the audit does not interpret makes the
  certificate `caa_unverified`.
- `renewals` measures a stalled deploy from the earliest newer same-CA
  certificate this tool saw, and matches the served certificate to CT by
  issuer, serial and validity.
- `events list`: reads change events after a cursor, once each.
- Single lookups: `domain`, `nameserver`, `ip`, `autnum`, `bootstrap`,
  `certificates`, `tls probe` and `dns check`.
- Outbound guard: HTTP lookups and TLS probes connect only to public
  addresses, on port 443 unless the command line passes `--allow-port`; MCP
  calls cannot open other ports or read a file from the host.
