# Changelog

All notable changes to this skill are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/); versions follow
[semantic versioning](https://semver.org/).

## [0.1.11] - 2026-12-23

### Fixed
- **A result that mentions someone else's sign-in token is no longer withheld.** When your own credential is a signed token (a JWT), its first two parts are readable text that every such token shares. The credential check counted that shared text as your credential, so one unrelated token in a link, such as an unsubscribe link in a ticket or an email, replaced the whole answer with `[credkit: withheld ...]`. Only the token whole, or any piece of its signature, is withheld now. Every other kind of credential is checked exactly as before ([#799](https://github.com/Servosity/msp-skills/issues/799)).
- **A slow reader gets the whole answer.** When the program reading a large result was slow, the rest was cut off 10 seconds after the command had finished, with exit status 74. The command now waits as long as the reader keeps taking output.

## [0.1.10] - 2026-12-17

### Security
- **Built with Go 1.26.12**, which fixes the standard-library advisories [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037), [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052).
- Updated the MCP library `mcp-go` to v1.8.0, with its `golang.org/x` dependencies.
- **Every MCP tool that can change vendor data is marked destructive.** An MCP client that honours the `destructiveHint` annotation asks before it runs one.
- **A stored credential in an MCP tool result is masked in place.** Only the fields that carry it read `[redacted]`; the rest of the result comes back, where before the whole result was withheld. A credential shorter than 8 characters is matched only as a whole word, so ordinary output is no longer withheld by chance.
- **A saved run-profile store that other users can change is refused.** `--profile` reads `profiles.json` through the same permission check as the config file, on the current and the legacy path. If `--profile` now refuses your store, run `chmod 600` on `profiles.json` and make sure your own user owns it.
- The MCP setup examples use `JIRA_SERVICE_MANAGEMENT_MCP_READ_ONLY=1` for read-only access. To enable writes, set `JIRA_SERVICE_MANAGEMENT_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.9] - 2026-11-14

### Fixed
- **The `jira-service-management_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.8] - 2026-11-12

### Fixed
- **`store_status` no longer stays `partial` for good when your token cannot read a resource.** A resource the vendor refuses this token (HTTP 403) is now recorded as skipped. `search` and `sql` report `complete_with_skips` when everything else finished and name what was skipped under `skipped_forbidden`. A resource that failed still leaves the store `partial` and is named under `incomplete_resources`, and the `sync` summary names both. The `sync` exit code is unchanged ([#692](https://github.com/Servosity/msp-skills/issues/692)).
- **`sync` progress reports the rate it measured.** `rate_rps` in the `sync_progress` event used to be the request pacer's ceiling. It now carries the measured rows per second over the last 30 seconds, the same value as the new `rows_per_sec`. The ceiling, when one is active, is the new `limiter_ceiling_rps`, and the progress line reads like `[33.0 rows/s, limit 4.9 req/s]` ([#694](https://github.com/Servosity/msp-skills/issues/694)).
- **`sync` spends far less CPU on progress output.** Every line the CLI prints goes through the credential check, and that check costs about the same whether the line is long or short. `sync` printed one progress line per page. It now prints the first page's line and then at most one every 5 seconds per resource; each line still carries the measured rate, and the final count still arrives in `sync_complete` and the done line ([#696](https://github.com/Servosity/msp-skills/issues/696)).

## [0.1.7] - 2026-11-11

### Security
- **Rebuilt with Go 1.26.11, which fixes a crash in Go's HTTP/1 server (GO-2026-6859).** A race in `net/http`'s `MaxBytesReader` could crash a Go HTTP server on a crafted request. No dependency changed.

## [0.1.6] - 2026-11-10

### Fixed
- **`sync` costs milliseconds of CPU per row, not about a second.** The credential check on rows written to the local store read every row through each decoder it knows, which pinned a CPU for hours on a large first sync. It now refuses a row only when the row carries a secret a vendor response returned (raw or JSON-escaped) and stores every other row unread: a 1,177-record first sync went from 354 CPU-s to under 1. The local store is no longer searched for this program's own credentials; what the CLI prints, writes to other files or sends is checked exactly as before (#612).
- **`sync` progress shows a real request rate.** On an API that sends no rate-limit headers, `rate_rps` in sync progress climbed without bound (6.6e24 was seen), because the request pacer kept raising a rate no request reached; after that a rate-limit answer could no longer slow requests down. The pacer now raises its rate only while it is holding requests back.

## [0.1.5] - 2026-11-08

### Changed
- Rebuilt on CLI Printing Press 4.35.1.
- HTTP mode (`jira-service-management-mcp --transport http`) for remote agents is documented again. It refuses to start until `JIRA_SERVICE_MANAGEMENT_MCP_HTTP_TOKEN` is set to at least 32 characters, every request must send that token as a bearer header, any address other than loopback also needs `--tls-cert` and `--tls-key`, and browser origins other than loopback are refused unless listed in `JIRA_SERVICE_MANAGEMENT_MCP_HTTP_ALLOWED_ORIGINS`.
- New `local-data purge` previews and, with `--yes`, erases the local store, response cache and learn journal. `JIRA_SERVICE_MANAGEMENT_NO_LOCAL_DATA=1` runs every read live and writes nothing locally.
- `--csv` prefixes `'` on cells that a spreadsheet would run as a formula. `--deliver file:` writes a private 0600 file; `--deliver webhook:` does not follow redirects.
- `sync` stores Assets object type attributes in their own table.
- Six POST commands that do not create anything (`request approval answer`, `request transition perform`, `request feedback post`, `importsource token generate`, `objecttype position change`, `servicedesk attach-temporary-file upload-temporary-file`) no longer answer to the `create` alias.

### Fixed
- A one-page list read whose JSM or Assets page says more pages follow now reports the result as truncated and suggests `--all`.
- `export` and `sync` read the rows inside JSM's paged `values` envelope, and Assets object schemas, schema usage, request type groups, SLAs and transitions keep one row per item.
- The local store is kept per Atlassian site. A store saved before site scoping, or one no site has claimed, is left in place and not adopted by whichever site runs first; that site syncs fresh.

### Security
- MCP tools mirrored from CLI write commands, such as `request_note`, return a preview and send nothing unless the call passes `confirm: true`.
- No MCP tool takes `--path-context`, so a tool call cannot point the configured credential at another site.
- Headers from the config file are sent only to the configured site: a redirect to another origin drops them, and a request carrying one is refused over plain HTTP to a non-loopback host.
- Both binaries run on the shared msp-skills credential kit: the API token, config-file credentials and headers, the MCP HTTP token and saved profile credentials are held from startup and kept out of every output (stdout, stderr, MCP results, the local store, response cache and learn journal), and a credential is sent only to the configured site and `api.atlassian.com`, over HTTPS, never across a redirect to another origin.

## [0.1.4] - 2026-10-23

### Changed
- Internal: two tests of the learning journal's lock handling no longer depend on how fast the machine is (they failed on slow Windows CI runners). The connector itself behaves exactly as before.
- `cli/NOTICE` now names the product `jira-service-management-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name. No code change.

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an HTML page returned in place of JSON echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.3] - 2026-10-22

### Security
- The MCP server no longer opens a local file named by a binary multipart (upload) field and sends it to the vendor; run such an upload with the CLI.

## [0.1.2] - 2026-10-22

### Security
- The MCP server no longer passes `cmdb reconcile --file` to the CLI, so an MCP tool call cannot point it at a file on the machine that runs the server. The flag still works on the command line.

## [0.1.1] - 2026-10-21

### Security
- **Rebuilt with Go 1.26.10, which distrusts compromised intermediate certificates in `crypto/x509` (GO-2026-6809).** Go now rejects those certificates itself when it verifies the vendor's HTTPS certificate, so the connector no longer depends on the system trust store having been updated to reject them. No other dependency changed.

## [0.1.0] - 2026-10-19

### Added
- Initial msp-skills release: Jira Service Management Cloud CLI + MCP server covering the
  request API (servicedeskapi) and Assets (CMDB), with a local SQLite copy for offline search.
- `breaches`: open tickets across every queue ranked by SLA time remaining, breached first,
  each ticket counted once.
- `request note`: agent-only internal notes that always post public=false and error if JSM
  stores the comment as public; `request timeline` labels every comment PUBLIC or INTERNAL.
- `roster` and `client`: client organization hygiene and a per-client open-ticket view.
- `sla-report`: breach rate and median time vs goal per desk, request type or SLA metric.
- `cmdb discover`, `cmdb tickets` and `cmdb reconcile`: find the Assets workspace, join Assets
  objects to their tickets, and diff an object type against an RMM or PSA export.
- Assets calls are refused unless their cloudId and workspaceId belong to the current site
  (`JIRA_SERVICE_MANAGEMENT_SITE`), so ids left over from another client never reach that
  client's CMDB.
- Pagination sends the real wire names (`start` for JSM; `startAt` and `resultPerPage` for
  Assets), clamps JSM page size to 50, and follows a page the server capped short
  (`isLastPage: false`) to the end, in sync, export, `--all` and the built-in commands.
- Windows builds: `cmdb reconcile` opens its input file through per-OS code, so the connector
  ships Windows binaries.
