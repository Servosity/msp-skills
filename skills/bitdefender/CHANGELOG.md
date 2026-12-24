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
- The MCP setup examples use `BITDEFENDER_MCP_READ_ONLY=1` for read-only access. To enable writes, set `BITDEFENDER_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.10] - 2026-11-28

### Fixed
- **An MCP tool result that carries a credential in a JSON field now keeps its other fields.** The credential kit used to withhold every MCP tool result that held a credential this program knows. When the result is JSON and the credential sits inside field values, each such value is now replaced with `[redacted]` and the rest of the result reaches the agent. A result that cannot be redacted safely (plain text, a credential in a key or spread across fields, or a result over the size limits) is still withheld whole. Thanks to @rodolphobrock for the report and the original change ([#729](https://github.com/Servosity/msp-skills/pull/729), [#730](https://github.com/Servosity/msp-skills/pull/730)).
- **Ordinary output that happens to contain a short credential's characters is no longer withheld.** A held value under 8 characters is now matched only as a whole word, in raw and substituted text, never inside encoded or decoded readings. A short secret that is echoed only base64- or hex-encoded is the accepted trade-off ([#733](https://github.com/Servosity/msp-skills/pull/733)).

### Security
- **A run-profile store that other users can change is refused.** `--profile` used to apply a `profiles.json` that was group- or world-writable. Such a store could set `--ca-cert`, `--tls-server-name` or `--deliver` for your commands. It is now read the way the config file is and refused when other users can change it ([#736](https://github.com/Servosity/msp-skills/pull/736)).

## [0.1.9] - 2026-11-14

### Fixed
- **The `bitdefender_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.8] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.7] - 2026-11-10

### Fixed
- **Writing to the local store costs almost no CPU.** The credential check on rows written to the local store read every row through each decoder it knows. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).

## [0.1.6] - 2026-11-09

### Fixed
- **Local store memory no longer climbs.** The credential check on rows written to the local store no longer grows with each page or spikes on one large record. The check is exactly as strict as before (#612).

## [0.1.5] - 2026-11-07

### Security
- **Rebuilt on press 4.35.1.** The MCP server's HTTP mode (`--transport http`, for remote agents) now serves `127.0.0.1:7777` by default, refuses to start until `BITDEFENDER_MCP_HTTP_TOKEN` is set (at least 32 characters), rejects any request without that bearer token, refuses browser origins other than loopback unless listed in `BITDEFENDER_MCP_HTTP_ALLOWED_ORIGINS`, and needs TLS for any address other than loopback. Web-only AI apps (ChatGPT on the web, Microsoft 365 Copilot, the Gemini app) are not supported by msp-skills yet; the ChatGPT desktop app runs the connector locally ([mcp-install.md](./mcp-install.md)).
- **One credential guard for every output.** The CLI and the MCP server now share the fleet's credential kit: every key, token and password the program holds (environment, config file, credential store, saved profiles, piped `--stdin` bodies) is held before anything prints, and any output that would carry one, in any common encoding, is replaced by a notice. This covers the terminal, `--json`, MCP tool results and confirmation previews, files, the local store, the learn journal and child processes. GravityZone fields that carry secrets (license keys, push receiver authorization, uninstall and policy passwords) are withheld in command output and MCP results. A held credential is sent only to the configured GravityZone API over https, never to another host or across a redirect to one.
- **MCP writes preview first.** Reads now go through `bitdefender_read`. `bitdefender_execute` runs only data-changing GravityZone methods, and it returns a preview and sends nothing until the agent repeats the call with `confirm` set to true.
- With `BITDEFENDER_MCP_READ_ONLY=1`, `bitdefender_execute`, `import` and the tools that write the local learn store are removed, and `bitdefender_read` runs only the listed GravityZone read methods: the Credential-tier reads (push settings, license key, package, policy and integration settings, install links, inventory) stay refused.
- `--deliver file:` writes a private 0600 file and never follows a planted symlink; `--deliver webhook:` no longer follows redirects. `--csv` escapes cells a spreadsheet would run as a formula.

### Added
- `BITDEFENDER_NO_LOCAL_DATA=1` keeps no local copy of GravityZone data (no response cache, no store writes, live reads), declared on every install channel. `local-data purge` previews and, with `--yes`, erases the local store, cache and learn journal.
- `--ca-cert` / `BITDEFENDER_CA_CERT` and `--tls-server-name` / `BITDEFENDER_TLS_SERVER_NAME` for an on-premises Control Center with a private CA.

### Fixed
- `usage billing --agreements`: rows for the same company by id and by name now add up instead of the second being ignored, and a name row more than one child company carries is applied to none of them and flagged `agreement_name_ambiguous`.

## [0.1.4] - 2026-10-23

### Changed
- Internal: two tests of the learning journal's lock handling no longer depend on how fast the machine is (they failed on slow Windows CI runners). The connector itself behaves exactly as before.
- `cli/NOTICE` now names the product `bitdefender-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name. No code change.

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an HTML page returned in place of JSON echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.3] - 2026-10-22

### Security
- The MCP server no longer passes `import --input` to the CLI, so a tool call cannot point the import at a file on the machine that runs the server.

## [0.1.2] - 2026-10-22

### Security
- The MCP server no longer passes `fleet rmm-gap --devices` or `usage billing --agreements` to the CLI, so an MCP tool call cannot point either command at a file on the machine that runs the server. Both flags still work on the command line.

## [0.1.1] - 2026-10-21

### Security
- **MCP tool calls can no longer read local files through `teach`.** Over MCP, `teach --playbook-file` / `--playbook-notes-file` and `teach-playbook --playbook-file` / `--notes-file` copied any file the MCP server's account could read into the local learning store, where the `playbook_list` and `recall` tools handed it back. The MCP server now leaves these four parameters out of the tool schemas and refuses a call that names them. Pass the content inline instead (`playbook-json`, `playbook-notes`, `notes`). The CLI is unchanged: run from your own shell, these flags still read your own files.
- **Rebuilt with Go 1.26.10 (was 1.26.9).** Go 1.26.10 fixes GO-2026-6809 in `crypto/x509` (it distrusts compromised intermediate certificates), which the security gate reports for every connector still built on Go 1.26.9. No other dependency moved.

## [0.1.0] - 2026-10-19

### Added
- Initial msp-skills release: `bitdefender-cli` and `bitdefender-mcp` for the
  Bitdefender GravityZone Public API (JSON-RPC), cloud or on-premises Control
  Center, authenticated with a Control Center API key.
- 140 GravityZone Partners and Cloud Public API methods as commands:
  endpoints, companies, policies, incidents, quarantine, isolation, scan and
  investigation tasks, patches, PHASR, reports, packages, license and usage.
- Cross-customer views that walk the whole partner tree: `fleet health`,
  `fleet incident-queue`, `fleet threats`, `fleet locate`, `fleet rmm-gap`,
  `fleet changes` (diffs saved snapshots), `companies tree` and `usage billing`
  (own share after the partner rollup, with PSA agreement checks).
- `BITDEFENDER_MCP_READ_ONLY=1` lets the MCP server's generic execute tool run
  GravityZone read methods only; writes and the Credential-tier reads are
  refused (incident reads stay allowed).
- An environment `BITDEFENDER_BASE_URL` is a per-run override and is never saved
  to config.toml.
