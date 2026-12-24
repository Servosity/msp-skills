# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.12] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.11] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `FORTINET_MCP_READ_ONLY=1` for read-only access. To enable writes, set `FORTINET_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.10] - 2026-11-14

### Fixed
- **The `fortinet_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.9] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.8] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.7] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.6] - 2026-11-09

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).

## [0.1.5] - 2026-11-07

### Security
- **Rebuilt on Printing Press 4.35.1.** The MCP server's HTTP mode (`fortinet-mcp --transport http`) now refuses to start until `FORTINET_MCP_HTTP_TOKEN` is set to at least 32 characters, binds `127.0.0.1:7777` by default, needs `--tls-cert` and `--tls-key` for any other address, and refuses a browser `Origin` that is not loopback or listed in `FORTINET_MCP_HTTP_ALLOWED_ORIGINS`. The default stdio transport is unchanged. Remote agents (ChatGPT, Copilot Studio, the Gemini app) can use the hosted HTTPS path again; see [mcp-install.md](./mcp-install.md).
- HTTP mode also refuses to start when `FORTINET_MCP_HTTP_TOKEN` still holds the Claude Desktop extension's unfilled placeholder instead of a real token.
- **Credentials are filtered from every output.** The connector now runs on the shared credential kit: the API token, the FortiManager API key, the FortiGate Cloud password and its access and refresh tokens, each fleet device's token and the MCP HTTP token are withheld from terminal output, `--agent` and MCP results, written files and logs, even when a FortiGate or FortiManager echoes one back in an error. A token is sent only to the host it belongs to.
- **Fleet commands send each FortiGate only its own token.** A device listed in the devices file no longer receives any static header from the config file's `[headers]` table, or any other credential configured for the single `FORTINET_BASE_URL` device; it gets exactly the token from its own `token_file`.

### Fixed
- **`policies hygiene` reads Internet Service policies correctly.** A policy that matches by FortiOS Internet Service (the `internet-service`, `internet-service-src` and their IPv6 forms) instead of by address or service is no longer reported as an any-any accept.

### Added
- `local-data purge` lists the local store, response cache and learn journal and deletes them only with `--yes`; `FORTINET_NO_LOCAL_DATA=1` runs with no local copy, and `FORTINET_DATA_SOURCE` sets the `--data-source` default.
- `--ca-cert` / `FORTINET_CA_CERT` adds a PEM CA bundle for a FortiGate with a private CA, and `--tls-server-name` / `FORTINET_TLS_SERVER_NAME` sets the name checked against its certificate.
- `--csv` prefixes `'` on a cell that a spreadsheet would run as a formula; `--deliver webhook:` no longer follows redirects.

## [0.1.4] - 2026-10-23

### Fixed
- **Windows: two runs refreshing the FortiGate Cloud token at once no longer delete the cached token.** Saving the token cache failed with "Access is denied" while another run had it open, and the failure deleted the cache, so the next run had to log in again. The cache is now written the same way as the credentials file, with the same brief retry.

### Changed
- Internal: two tests of the learning journal's lock handling no longer depend on how fast the machine is (they failed on slow Windows CI runners). The connector itself behaves exactly as before.
- `cli/NOTICE` now names the product `fortinet-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name. No code change.

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an HTML page returned in place of JSON echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.3] - 2026-10-22

### Security
- The MCP server no longer passes `--devices` (on every fleet, audit and policies command) or `fleet changes --dir` to the CLI. A devices file names each device's API URL and token file, so a tool call could otherwise have pointed the CLI at a devices file of its choosing. Both flags, and FORTINET_DEVICES, still work on the command line.

## [0.1.2] - 2026-10-21

### Security
- **MCP tool calls can no longer read local files through `teach`.** Over MCP, `teach --playbook-file` / `--playbook-notes-file` and `teach-playbook --playbook-file` / `--notes-file` copied any file the MCP server's account could read into the local learning store, where the `playbook_list` and `recall` tools handed it back. The MCP server now leaves these four parameters out of the tool schemas and refuses a call that names them. Pass the content inline instead (`playbook-json`, `playbook-notes`, `notes`). The CLI is unchanged: run from your own shell, these flags still read your own files.
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.1.1] - 2026-10-15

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

## [0.1.0] - 2026-10-15

### Added
- Initial msp-skills release: Fortinet CLI (`fortinet-cli`) and MCP server
  (`fortinet-mcp`), read-only against FortiOS, FortiManager and FortiGate Cloud.
- Fleet posture audit: `fleet audit` grades every FortiGate in a `devices.toml`
  file PASS / WARN / FAIL / UNKNOWN for firmware, SSL-VPN exposure, admin accounts
  and FortiGuard / FortiCare license expiry; `--new` shows only findings the
  previous run did not have, `--fail-on` exits 6 for a scheduled job.
- Per-check audits with evidence: `audit firmware`, `audit sslvpn`,
  `audit admins`, `audit licenses`.
- `fleet health` (HA sync, IPsec and SD-WAN members down, CPU and memory,
  expiring certificates), `policies hygiene` (any-any accept, unused,
  logging-disabled, disabled policies), and `fleet backup` plus `fleet changes`
  for configuration diffs between backups.
- `fmg` commands for FortiManager ADOMs and managed devices (JSON-RPC `get`
  only) and `cloud` commands for the FortiGate Cloud inventory.
- Typed list / get / monitor / settings commands across the FortiOS 7.4 REST
  API, with a local SQLite mirror (`sync`, `search`).
- FortiOS-encrypted secrets (`ENC ...` values) are redacted from every read,
  sync, export and MCP result, and `plain-text-password` requests are refused;
  `fleet backup` keeps the full configuration on purpose.
  Redaction runs on the decompressed body and decodes every JSON escaping of
  the prefix.
- `audit sslvpn` resolves zones per VDOM, resolves named source addresses and
  groups, exclusions included (a list covering every address is as open as `all`), and grades a 404
  on a VDOM it cannot confirm as UNKNOWN; the FortiGate Cloud token cache is ignored when other users
  can read it.
- `fleet health` grades HA sync only from real checksum objects; `null` on every
  member is UNKNOWN, not in sync.
- Every client refuses a plain `http://` FortiGate URL (loopback test hosts
  excepted), and `--timeout` bounds each request rather than the whole fleet run,
  so large fleets finish and `fleet audit --new` keeps its history.
  `fleet backup` also times out on a device that never answers or stalls mid-file
  (five minutes per download with the default `--timeout`; one `--timeout` when
  you set it).
- A devices file named with `--devices` or `FORTINET_DEVICES` must exist and list
  `[[device]]` entries; a typo is an error, not a silent one-box audit.
- `doctor` makes one authenticated read (`GET /monitor/system/status`) and names
  `FORTINET_BASE_URL` when it is still the shipped placeholder.
