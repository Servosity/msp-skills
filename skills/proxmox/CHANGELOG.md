# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.10] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.9] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `PROXMOX_MCP_READ_ONLY=1` for read-only access. To enable writes, set `PROXMOX_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.8] - 2026-11-14

### Fixed
- **The `proxmox_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.7] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.6] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.5] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.4] - 2026-11-09

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).

## [0.1.3] - 2026-11-07

### Changed
- **Rebuilt on CLI Printing Press 4.35.1 (was 4.33.5).** See [GHSA-jh26-vhqh-692c](https://github.com/advisories/GHSA-jh26-vhqh-692c) for why the press was upgraded.
- **The MCP server has a token-protected HTTP mode for remote agents.** `proxmox-mcp --transport http` refuses to start until `PROXMOX_MCP_HTTP_TOKEN` (32 characters or more) is set, rejects any request without that bearer token, refuses a request body over 4 MiB or one slower than 30 seconds, serves `http://127.0.0.1:7777/mcp` by default and needs `--tls-cert` and `--tls-key` for any other address. stdio stays the default, and msp-skills does not support web-only AI apps (ChatGPT on the web, Copilot Studio, the Gemini app) on it yet; `mcp-install.md` documents the mode for reference.
- New install setting on every channel: `PROXMOX_NO_LOCAL_DATA` (set to `1` to keep no local copy: store writes off, `auto` reads go live, `sync` and `workflow archive` refuse to run). `local-data purge` previews what it would erase and deletes only with `--yes`.
- New `--ca-cert` (`PROXMOX_CA_CERT`) and `--tls-server-name` (`PROXMOX_TLS_SERVER_NAME`) trust a private CA for a Proxmox host that has no certificate fingerprint pin; a pinned host still accepts only its pin.
- `--csv` prefixes `'` on a cell that a spreadsheet would run as a formula. `--deliver file:` writes a private 0600 file; `--deliver webhook:` no longer follows redirects.
- `sync` no longer has the `ceph-metadata` and `cluster-config-nodes` partitions, and its `cluster` partition now reads `/cluster/config/nodes`. No fleet command (posture, backup coverage, verify-health, failures, capacity, restore-points, rpo) reads the local store, so their answers are unchanged.

### Security
- **Adopts the shared credential kit.** Nothing the CLI or the MCP server prints, writes to a file or to the local store, or sends to another host can carry the secret of a Proxmox token (from `PROXMOX_API_TOKEN`, `PROXMOX_PBS_API_TOKEN`, a clusters.toml entry, `config.toml` or `credentials.toml`), `PROXMOX_MCP_HTTP_TOKEN` or `SPACEFAST_TOKEN`; the kit prints a withheld notice in its place. Each token goes only to its own service or cluster host, over https. A token's id (`USER@REALM!TOKENID`) is not secret and still prints, so task lists that name it read in full.

### Fixed
- A NAS or PBS named by host name in one client's cluster and by IP address in another is recognized as one server, so a backup archive on it is no longer credited to the wrong client. A host name this machine cannot resolve is treated as possibly any server of that type and path: its archives are reported as shared, with the unresolved name, instead of being credited to one client.

## [0.1.2] - 2026-10-23

### Changed
- Internal: two tests of the learning journal's lock handling no longer depend on how fast the machine is (they failed on slow Windows CI runners). The connector itself behaves exactly as before.

## [0.1.1] - 2026-10-21

### Security
- **Rebuilt with Go 1.26.10, which distrusts compromised intermediate certificates in `crypto/x509` (GO-2026-6809).** Go now rejects those certificates itself when it verifies the vendor's HTTPS certificate, so the connector no longer depends on the system trust store having been updated to reject them. No other dependency changed.

## [0.1.0] - 2026-10-19

### Added
- Initial msp-skills release: `proxmox-cli` + `proxmox-mcp` for Proxmox VE and
  Proxmox Backup Server. Read-only by construction: every request sent to
  Proxmox is a GET, and a few read endpoints that return stored secrets are
  excluded.
- Backup assurance across every client cluster: `posture` (one verdict per
  guest from enabled-job coverage, real archive age, PBS verify state and the
  last vzdump attempt), `backup coverage`, `failures`, `verify-health`,
  `capacity`, `restore-points` and `rpo`.
- Multi-client setup with `clusters add` / `clusters list`: one entry per
  cluster, tokens referenced by env var name, never stored in the file.
- PBS calls routed to the PBS host with the `PBSAPIToken=` scheme, and SHA-256
  certificate pinning per service for self-signed Proxmox certificates.
