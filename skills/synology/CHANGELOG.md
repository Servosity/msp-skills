# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.7] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.6] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `SYNOLOGY_MCP_READ_ONLY=1` for read-only access. To enable writes, set `SYNOLOGY_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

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

## [0.1.1] - 2026-11-05

### Fixed
- Output that holds no credential is no longer replaced by "withheld ... it carried a credential". Long or rich text, such as HTML email with Outlook Safe Links or long incident reports, ran out the shared credential kit's checking budget and was withheld as if it carried a credential. A credential the program holds is still withheld ([#571](https://github.com/Servosity/msp-skills/pull/571)).

## [0.1.0] - 2026-11-05

### Security
- Credentials go through the shared credential kit: a line, MCP result, export or
  stored row that carries a credential the CLI holds is withheld whole, and a
  credential is sent only over https to the NAS the process was started for.
  `fleet sync` runs one process per NAS, each with only that NAS's credentials.
- A credential may go only to the address of the config this run really uses: the
  last `--config`, else `SYNOLOGY_CONFIG`, else the default. Other configs on the
  machine are read only so their values cannot print.
- A run profile keeps only flags a command really declares, and a credential in any
  profile field is held. A credential field in a `feedback` body is held, and that
  feedback is withheld rather than stored.
- `credkit_verify` exits 0: nothing that writes runs before the kit starts, and every
  site it cannot see routed is listed with its reason in `credkit-sites.json`.

### Added
- Initial msp-skills release: Synology CLI (`synology-cli`) and MCP server
  (`synology-mcp`) for Synology DSM and Active Backup for Business.
- Multi-NAS fleet: `fleet add` registers each client NAS with its own login
  (read from environment variables, never stored), two-factor sign-in via a
  cached trusted-device token, and certificate pinning for DSM's self-signed
  certificate (`--tls-fingerprint`, with the value checked in DSM; `--pin-cert`
  only displays the fingerprint the NAS presents and saves nothing).
- `fleet sync` mirrors Active Backup tasks, job results, per-device runs and a
  Storage Manager snapshot from every registered NAS into one local SQLite
  database; one unreachable NAS does not stop the others.
- Fleet reports from the mirror: `fleet status` (one row per NAS), `abb failures`
  (failed, partial and missed runs), `abb stale` (devices with no recent good
  backup), `abb device` (find a machine by host name), `abb trend` (success rate,
  run duration and overruns), `fleet health` (degraded pools, bad SMART disks,
  hot disks, nearly full volumes with days to full), `abb unprotected` (machines
  and tasks that dropped out of protection), `fleet capacity` (growth per day and
  days until full for every volume) and `abb change-rate` (devices whose newest
  backup moved far more data than usual, or nothing). A NAS that did not sync reads
  as not synced, never as OK, and the reports exit 6 when anything needs attention.
- `abb triage`: why one task failed, from its newest failed run's detail lines and
  the Active Backup log for that window.
- Live per-NAS reads for Active Backup, Hyper Backup, storage, SMART, system
  health, logs, packages, shared folders, users and groups.
- `abb backup` and `abb cancel` to start or cancel a backup, previewable with
  `--dry-run`; over MCP `abb_backup`, `abb_cancel` and `session_logout` return a
  preview until called with `"confirm": true`, and every MCP tool refuses an
  argument it does not declare. `SYNOLOGY_MCP_READ_ONLY=1` removes every write
  tool from the MCP server, and `SYNOLOGY_NO_LOCAL_DATA=1` keeps no local copy
  (`sync` and `fleet sync` refuse to run).
- Credential safety: the DSM password goes only to an address that answers
  SYNO.API.Info as DSM, never across a redirect; a plain `http://` address on
  any host, loopback included, is refused before anything is sent; every credential the CLI holds is withheld, in any encoding, from
  stdout, stderr, MCP results, the response cache, the local store, exports,
  `--deliver` files and receipts, and secret-named
  fields (passwords, tokens) are redacted in the cache, the store and exports
  (live reads show what the NAS returned).
- Sessions: a cached session is reused only for the exact NAS address and
  account it came from, and no session or credential is sent before the
  address answers SYNO.API.Info as DSM.
- Operator-only registry: `fleet add` and `fleet remove` are CLI commands, not
  MCP tools, and `fleet add <name> --tls-fingerprint <sha256>` re-pins a NAS
  whose certificate was renewed, keeping its history. Re-running `fleet add`
  on a registered NAS changes only the fields you pass and lists them.
- `auth logout` forgets the whole session file of the NAS it names (or every
  NAS with `--all`), lists what it removed, and refuses when no NAS is named.
- `auth logout --all` removes only session files the CLI wrote, and lists
  any other file it kept.
- Fleet and abb reports print one complete card per row in a terminal.
- A missing required argument (`abb triage <task>`, `abb device <host-name>`)
  is a usage error (exit 2) on the CLI and over MCP.
- TLS: `--ca-cert` / `SYNOLOGY_CA_CERT` for a NAS certificate from your own CA,
  and `--tls-server-name` / `SYNOLOGY_TLS_SERVER_NAME`.
- Built on CLI Printing Press 4.34.2; the config file is `config.toml`.
- Reports never show an unknown as zero: rows about a NAS that did not sync
  carry null counts, and unknown durations are null with a note.
