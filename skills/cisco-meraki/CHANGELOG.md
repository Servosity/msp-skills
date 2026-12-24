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
- The MCP setup examples use `CISCO_MERAKI_MCP_READ_ONLY=1` for read-only access. To enable writes, set `CISCO_MERAKI_MCP_READ_ONLY=0` and restart your MCP host. Existing configurations that omit this setting keep their current tools.

### Fixed
- Brings in fixes from newer CLI Printing Press releases to search, pagination, dry-run previews, `doctor`, error output and command handling. The fixes this connector carries are listed in its `handfixes.json`.

## [0.1.9] - 2026-11-14

### Fixed
- **The `cisco-meraki_search` MCP tool's description now names this API's resources.** It used to be one sentence shared by every connector, so an MCP host that picks tools by matching words ranked other tools above it for a request like `<vendor> <resource>`. The description now ends with the resource families from the endpoint list, most endpoints first, at most 300 characters ([#629](https://github.com/Servosity/msp-skills/issues/629)).

## [0.1.8] - 2026-11-11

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

## [0.1.5] - 2026-11-09

### Fixed
- **`sync` memory no longer climbs.** The credential check on every row a sync stores no longer grows with each page or spikes on one large record: between records memory falls back to where it started, so a first sync of a large account finishes in a 1 GB container. The check is exactly as strict as before (#612).

## [0.1.4] - 2026-11-07

### Security
- **Rebuilt on Printing Press 4.35.1 ([GHSA-jh26-vhqh-692c](https://github.com/advisories/GHSA-jh26-vhqh-692c)).** The MCP server's HTTP mode now listens on `127.0.0.1:7777` by default, refuses to start until `CISCO_MERAKI_MCP_HTTP_TOKEN` is set (at least 32 characters), requires `Authorization: Bearer <token>` on every request, and needs `--tls-cert` and `--tls-key` for any address other than loopback. Remote agents (ChatGPT, Copilot Studio, the Gemini app) are supported again through a hosted HTTPS endpoint; see [mcp-install.md](./mcp-install.md).
- **Every MCP write previews first.** The MCP tools that mirror `fleet push --apply` and `import`, and every other mirrored write, return a preview and send nothing until they are called again with `confirm` set to boolean true. Raw API calls are split into a read tool (GET only) and an execute tool that previews until `confirm: true`.

### Added
- `CISCO_MERAKI_NO_LOCAL_DATA=1` keeps no local copy of API responses: reads go to the API, the response cache is off and `sync` refuses to run. It is optional and declared on every install channel. `local-data purge` previews what it would erase and deletes only with `--yes`.

### Fixed
- **`fleet push` selects exactly what you asked for.** Meraki matches network tags case-sensitively, but `fleet push` folded case on tags, network IDs and names, product types and organization names, so `--network-tag Managed` also pushed to networks tagged `managed`. Every selector is now an exact match.
- **Times are compared as instants.** `fleet admins` (latest sign-in), `fleet changes` (newest first) and grouped first/last times compared RFC 3339 timestamps as text, so two times with different UTC offsets could sort in the wrong order. They now compare the actual moment.
- `networks sm create-network-bypass-activation-lock-attempt` no longer answers to the hidden alias `create`.

## [0.1.3] - 2026-10-23

### Fixed
- `--json` turns on JSON output on `networks firmware-upgrades update-network-staged-stages` again: the command declared its own `--json` value flag for its body. The JSON array of staged upgrade groups is now `--stages-json`.

### Changed
- Internal: two tests of the learning journal's lock handling no longer depend on how fast the machine is (they failed on slow Windows CI runners). The connector itself behaves exactly as before.
- `cli/NOTICE` now names the product `cisco-meraki-cli`, the binary this connector installs, instead of the generator's internal `-pp-cli` name. No code change.

### Security
- **An error can no longer show a credential the server repeated back in an encoded form.** The CLI and the MCP server masked a key, token or password only as written or URL-escaped. When an API error or an HTML page returned in place of JSON echoed it HTML-entity-encoded, JSON-escaped, double URL-encoded, base64 or hex, it reached the terminal, `--json` and `--agent` output, and MCP tool results. Now any such text that still carries a credential this program holds, in any of those forms, is replaced whole by `[text withheld: it repeated a secret value this program holds]`; the HTTP status, the hint and the exit code are kept. The same check also runs on every error a command prints, including `--json` and `--agent` error output, and on every MCP error result; successful output is unchanged.

## [0.1.2] - 2026-10-21

### Fixed
- **Destructive commands no longer answer to `create`.** The generator had given these commands the hidden alias `create`, so typing `create` in their place ran a destructive or disruptive request (a delete, cancel, refund, stop, reboot, install or script run, for example) instead of creating anything. For example `cisco-meraki-cli devices reboot create` ran `cisco-meraki-cli devices reboot device`, POST `/devices/{serial}/reboot`. The alias is removed; each command still runs under its own name. If a script reached one of these through `create`, call it by the name below:
  - `cisco-meraki-cli devices appliance create-device-interfaces-ports-update` (POST `/devices/{serial}/appliance/interfaces/ports/update`; sets appliance port state, including enabled=false, which takes the port down)
  - `cisco-meraki-cli devices cellular create-device-uplinks-bands-masks-update` (POST `/devices/{serial}/cellular/uplinks/bands/masks/update`; sets which cellular bands the uplink may use; a narrow mask drops the uplink)
  - `cisco-meraki-cli devices reboot device` (POST `/devices/{serial}/reboot`)
  - `cisco-meraki-cli devices sensor create-device-command` (POST `/devices/{serial}/sensor/commands`; sends a command to a sensor (downstream power off or cycle, for example))
  - `cisco-meraki-cli networks bind network` (POST `/networks/{networkId}/bind`; binds a network to a template, replacing its configuration)
  - `cisco-meraki-cli networks firmware-upgrades create-network-rollback` (POST `/networks/{networkId}/firmwareUpgrades/rollbacks`)
  - `cisco-meraki-cli networks pii create-network-request` (POST `/networks/{networkId}/pii/requests`; submits a request to delete or restrict processing of a client's personal data)
  - `cisco-meraki-cli networks split network` (POST `/networks/{networkId}/split`)
  - `cisco-meraki-cli networks unbind network` (POST `/networks/{networkId}/unbind`)
  - `cisco-meraki-cli organizations action-batches create-organization-action-batch` (POST `/organizations/{organizationId}/actionBatches`; creates and, with confirmed=true, runs a batch of arbitrary actions, destroy included)
  - `cisco-meraki-cli organizations campus-gateway batch-organization-clusters-tunneling-update` (POST `/organizations/{organizationId}/campusGateway/clusters/tunneling/batchUpdate`; rewrites campus-gateway tunnel settings for many networks at once)
  - `cisco-meraki-cli organizations integrations disable-organization-xdr-networks` (POST `/organizations/{organizationId}/integrations/xdr/networks/disable`)
  - `cisco-meraki-cli organizations licensing move-organization-coterm-licenses` (POST `/organizations/{organizationId}/licensing/coterm/licenses/move`)
  - `cisco-meraki-cli organizations spaces remove-organization-integration` (POST `/organizations/{organizationId}/spaces/integration/remove`)
  - `cisco-meraki-cli organizations switch clone-organization-devices` (POST `/organizations/{organizationId}/switch/devices/clone`; overwrites the target switches' port and switch settings)

### Security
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
- Initial msp-skills release: Cisco Meraki CLI + MCP server covering all 1,035
  Dashboard API operations as typed commands.
- Cross-org `fleet` views over every organization the API key can see: `fleet health`
  (worst-first per org), `fleet down` (offline/alerting devices and failed MX uplinks
  with downtime), `fleet renewals` (co-term, per-device and subscription licenses plus
  end-of-sale/support hardware), `fleet changes` (one change log for every org),
  `fleet find` (MAC, IP, serial or name to org and network), `fleet admins` (2FA,
  API-key and stale-access audit, offboarding view), `fleet flaps`, `fleet blame`
  (config changes just before each outage), `fleet fanout` (any org-scoped GET across
  orgs, with completeness per org), and `fleet push` (one settings change to many
  networks via action batches, preview by default, sends only with `--apply`).
- Meraki `Link`-header pagination for `sync`, `--all` and every fleet command; array
  query parameters sent in Meraki's `name[]=value` form so filters are honored.
- `sync` mirrors org-level data into local SQLite for offline `search`, `fleet find`
  and `fleet changes --data-source local`. `search` reads the mirror by default:
  Meraki's only search endpoint is per organization, so the generated live lookup
  failed every time; `fleet find` is the live lookup.
- MCP recipe tool `locate_a_mac_from_a_soc_alert` refuses flag-like values, so a tool
  call cannot smuggle a root flag such as `--deliver` into the CLI.
- MCP `cisco-meraki_execute` reports `has_more` when Meraki has another page, with the
  `startingAfter` cursor when the whole page fit in the result (and, when it did not,
  tells the agent to shrink `perPage` rather than hand it a cursor that skips items),
  instead of returning page one as if it were the whole list. This covers both bare
  arrays and `{items: [...]}` envelopes, and a truncated last page.
- `sync` exits 0 on real orgs: rows with no id field (VPN and uplink statuses, packet
  loss and usage by device, network and SSID, sensor readings, wireless-controller
  views, API request logs) are keyed on the network, device, SSID or
  client they describe; `[{items, meta}]` responses are unwrapped into their records;
  and a generated date-detection pattern no longer misreads timestamp-plus-serial
  keys as dates. Before, each such resource dropped every row and `sync` exited 1.
- Local-mirror rows written by `sync` are keyed on serials and real IDs, not display
  names, so two switches both called "Core Switch", or "Data" VLANs in several
  networks, stay separate rows instead of silently merging. Intrusion rules are keyed on policy plus
  rule ID (not the Snort generator ID shared by nearly every rule), group-policy
  assignments on the assignment ID (not the policy they point at), MX port profile
  assignments on device plus port, and a renamed network or access point keeps its
  row instead of leaving a stale copy behind. Configuration changes made by Meraki
  support or automation (no admin) keep their page and label in the key, so two such
  changes in the same second no longer merge. MX warm-spare settings by network are
  stored whole, including networks with warm spare disabled.
- `export organizations` follows the `Link` header, so a key with more than 100
  organizations exports every one once (it used to re-request page one), and the
  MCP `cisco-meraki_execute` count for `[{items, meta}]` pages is the number of records.
- A `sync` of only dependent resources exits 0 when it stored rows, even if one
  organization has API access disabled; each failed organization is still reported.
  `sync --strict` exits non-zero when any resource failed or completed with warnings,
  including one that stopped before its last page (`--max-pages`, or an API that
  repeated a page or cursor).
- `fleet push --apply` exits 6 when a target network's change did not land: its
  action batch was rejected, failed, or is still pending after `--wait`, or its
  current settings could not be read, or an organization's network list could not be
  read (an org with API access disabled is reported as a warning, not counted). The
  error gives the true count and names the first 20 targets and why. A blank `--org " "`
  no longer counts as a target, so it cannot slip past the untargeted-push refusal.
- The MCP server reports its release version in `serverInfo` (it was fixed at
  `0.0.0-dev`).
- `fleet changes --data-source local` no longer says the mirror was never synced
  right after a sync.
- Write commands no longer store their response in the local mirror. A routine SSID
  update stored the PSK and RADIUS secret it echoes, a webhook payload template its
  `Authorization` header, and an SSID or VLAN from two networks merged into one row
  keyed on its name or number. Organization-level data a write changes is refreshed
  by the next `sync`; network and device settings such as SSIDs and VLANs are not in
  the mirror at all.
- The local mirror redacts credentials by field name and change-log label. The
  synced configuration change log records an API change's request body, and `search`,
  `analytics` and the MCP `sql` tool could return it. Every credential field (`psk`, `passphrase`, `password`, `secret`,
  `sharedSecret`, SNMP community strings and v3 passwords, API keys and tokens, and the
  value of a header pair named like a credential, such as `Authorization` or
  `x-functions-key`, and the base64 webhook `headersFile` and `bodyFile`) is now
  stored as `[redacted]`. Key names match with `_`, `-` and case ignored, and any key
  ending in `token` or `key` counts (`api_key`, `access_token`, a PagerDuty
  `routing_key`), except `licenseKey`. A change-log value that is cut-off JSON is
  withheld whole as `[redacted: cut-off JSON]`, a webhook change's old and new values
  (free-form payload templates, HTTP server URLs) are withheld whole, as is any change
  value that mentions a webhook and every string under a `callback` object, webhook
  HTTP server IDs (the base64 of the receiver URL) and `url=` query values in
  change-log labels and API request paths are replaced with `[redacted:<short hash>]`
  in the mirror, in row IDs and in `fleet changes` and `fleet blame`
  output, `sync` no longer mirrors webhook delivery logs (each row carries the receiver
  URL), and a credential is never used as a row ID (a newly generated
  API key used to become one). Change-log old and new values, which carry an API
  change's whole request body, are redacted in the mirror and in `fleet changes` and
  `fleet blame` output. License keys are kept.
- A `fleet push` preview prints current credential fields (`psk`, a RADIUS `secret`,
  `communityString`), and every current string under a webhook path, as `[redacted]`
  instead of the live value.
- An MCP call can switch a default-on flag off: an explicit `false` is passed as
  `--flag=false` (the MCP `fleet_renewals` tool's `include-expired` used to ignore it).
- The MCP server refuses local-file flags (`--notes-file`, `--playbook-file`,
  `--playbook-notes-file`, `--input`), and the MCP `fleet_push` tool takes `body` only
  as inline JSON, so a tool call cannot make the server read a file of its choosing.
- Single-record GET commands print the whole record. Commands such as
  `organizations action-batches get-organization-action-batch` and
  `organizations snmp get-organization` used to print only one array field, hiding a
  batch's `status.failed` and errors.
- `networks devices vmx-network-claim` is treated as the write it is: it is no longer
  labelled read-only and is never resent after an ambiguous network error (it could
  claim a vMX up to four times).
- `fleet changes` judges `--max-age` by the change log's own sync time once a sync has
  walked it completely.
- `fleet fanout` counts a network with warm spare disabled as one record, matching
  `sync`.
- `doctor` reports a 404 from its health check as a warning that names
  `CISCO_MERAKI_BASE_URL`, instead of calling a wrong base URL "reachable". The default
  base URL is the literal `https://api.meraki.com/api/v1`.
- Fleet commands name each failed org on a `warning:` line, so MCP agents see which
  org failed, not just how many.
