# Cork CLI

**Every Cork API operation, plus cross-client risk attribution, exploitability-first triage, and stale-connector detection that a stateless API mirror cannot do.**

Cork tells you a client's risk score moved but never why, and offers no way to ask a question across your whole book of business. This CLI mirrors the API into local SQLite, then answers the questions that need history and fan-out: score attribute explains what drove a score change, score regressions ranks every client by how far they slipped, vulnerabilities triage orders patching by what is actually being exploited rather than by CVSS, and integrations health catches the connector that reports healthy while its data quietly went stale.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `cork-cli` and `cork-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/cork-v0.1.13/skills/cork/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/cork-v0.1.13/skills/cork/install.ps1 | iex
   ```
3. Verify: `cork-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=cork). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/cork --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/cork --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `cork-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the cork skill from https://github.com/Servosity/msp-skills/tree/main/skills/cork. The skill defines how its required CLI (`cork-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle - Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=cork).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `CORK_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/cork-v0.1.13/skills/cork/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/cork-v0.1.13/skills/cork/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "cork": {
      "command": "cork-mcp",
      "env": {
        "CORK_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`cork-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CORK_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CORK_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CORK_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
cork-mcp --transport http
```

Set `CORK_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Cork uses a bearer API key. Mint one in the Cork platform under Admin then API Keys, choosing a name and an expiry. Set it as CORK_API_KEY, or store it with cork-cli auth set-token. One caveat worth knowing: an API key inherits the permissions of the user who created it, so a 403 on a distributor or integration endpoint usually means the key was minted by an operator without that scope, not that the key is wrong.

## Quick Start

```bash
# Confirms the API key is set and the Cork API answers with it
cork-cli doctor

# Mirrors clients, integrations, invoices and warranties into local SQLite
cork-cli sync

# Check data freshness before trusting any score
cork-cli integrations health --stale-after 24h --agent

# Which clients slipped this week, worst first
cork-cli score regressions --since 7d --min-drop 10 --agent

```

## Unique Features

### Risk that compounds locally
- **`score attribute`** - Explain why a client's Cork score moved, broken out by claims, compliance, coverage, and vulnerability impact.

  _Reach for this when someone asks why a client got worse, instead of pulling raw score points and eyeballing a trend._

  ```bash
  cork-cli score attribute 00000000-0000-0000-0000-000000000000 --since 30d --agent
  ```
- **`score regressions`** - Rank every client by score change over a window, worst movers first.

  _Use this to open a book-of-business review; it answers 'who moved backwards' in one call instead of one call per client._

  ```bash
  cork-cli score regressions --since 7d --min-drop 10 --agent
  ```

### Exploitability over CVSS
- **`vulnerabilities triage`** - Rank software products by exploitability (known-exploited first, then EPSS, then CVSS) with a blast-radius device count and client names resolved.

  _Pick this over a raw vulnerability list when deciding what to patch first. Live-only: Cork's vulnerability rows carry no id so they cannot be mirrored locally, --limit counts products rather than individual findings, and a capped scan sets scan_cap_hit._

  ```bash
  cork-cli vulnerabilities triage --kev-only --min-epss 0.3 --limit 25 --agent
  ```
- **`vulnerabilities exposure`** - List every affected client, device, product, and version for a single CVE id.

  _Use this the moment a specific CVE is named in an advisory or a client email; it is the only way to answer 'are we exposed'. Exit 3 means the scan succeeded and found no exposure, which is a negative answer rather than a failure. Live-only: vulnerability rows carry no id so there is no local mirror to read, and a capped scan sets scan_cap_hit, which is explicitly not a clean bill of health._

  ```bash
  cork-cli vulnerabilities exposure CVE-2026-1234 --agent
  ```

### Data you can actually trust
- **`compliance overdue`** - Surface compliance events that have blown their event type's remediation window, bucketed by age.

  _Choose this over listing a client's events when you need the ones that are actively costing score, ordered by how late they are._

  ```bash
  cork-cli compliance overdue --bucket --agent
  ```
- **`integrations health`** - Flag connectors that are down, degraded, or reporting healthy while their last sync has gone stale, and name the clients they feed.

  _Run this before trusting any risk number; a silently stale connector makes every downstream score fiction._

  ```bash
  cork-cli integrations health --stale-after 24h --agent
  ```
- **`coverage gaps`** - Diff the devices a connector reports against the devices attributed to the client to expose endpoints one tool sees and another misses.

  _Use this during onboarding verification or when coverage impact is dragging a score and you need the specific unmonitored endpoints. Exit 3 means there were no connector devices to diff, a negative answer rather than a failure; the command refuses outright rather than reporting gaps against a device baseline it could not read._

  ```bash
  cork-cli coverage gaps --client 00000000-0000-0000-0000-000000000000 --agent
  ```
- **`compliance exclusions-due`** - List compliance exclusions and silenced alert rules whose review date has passed or that are flagged for review, across every client, oldest first.

  _Run this before a compliance review or QBR: an exclusion nobody re-reviewed is a risk the score silently stopped counting. Live fan-out over clients; a capped scan sets scan_cap_hit and is not a clean bill of health._

  ```bash
  cork-cli compliance exclusions-due --agent
  ```

### Commercial signal
- **`warranties exposure`** - Rank unwarranted or lapsed clients by current risk so coverage conversations start with the ones that need it most.

  _Reach for this when preparing commercial outreach, rather than listing warranties and cross-checking risk by hand._

  ```bash
  cork-cli warranties exposure --limit 20 --agent
  ```

## Recipes

### Explain a score drop before a QBR

```bash
cork-cli score attribute 00000000-0000-0000-0000-000000000000 --since 30d --agent
```

Returns the four score impact components differenced across the window so you can name the cause instead of describing the trend.

### Narrow a deeply nested vulnerability payload for an agent

```bash
cork-cli vulnerabilities get-software --agent --select sw_vendor,sw_product,cves.cve_id,cves.epss,cves.is_kev --page-size 20
```

Vulnerability rows nest a full CVE array per product; selecting dotted paths keeps the exploitability signals and drops the rest of the payload.

### Answer an advisory the moment a CVE is named

```bash
cork-cli vulnerabilities exposure CVE-2026-1234 --agent
```

Scans the live vulnerability collection page by page and matches the CVE locally, because no Cork endpoint accepts a CVE filter. Exit 3 means the scan found no exposure; check scan_cap_hit before reading that as a clean bill of health.

### Verify a new client is fully monitored after onboarding

```bash
cork-cli coverage gaps --client 00000000-0000-0000-0000-000000000000 --agent
```

Diffs connector-reported devices against client-attributed devices to list endpoints that one tool sees and another is missing.

### Find a client by name without knowing its UUID

```bash
cork-cli search "Northwind" --type clients --limit 10
```

Full-text search over the local mirror resolves a human name to the UUID every other command takes.

## Usage

Run `cork-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CORK_CONFIG_DIR`, `CORK_DATA_DIR`, `CORK_STATE_DIR`, or `CORK_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CORK_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CORK_HOME=/srv/cork
cork-cli doctor
```

On Windows (PowerShell):

```powershell
$env:CORK_HOME = "C:\ProgramData\cork"
cork-cli doctor
```

Under `CORK_HOME=/srv/cork`, the four dirs resolve to `/srv/cork/config`, `/srv/cork/data`, `/srv/cork/state`, and `/srv/cork/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CORK_HOME = "C:\srv\cork"
cork-cli doctor
```

Under `$env:CORK_HOME = "C:\srv\cork"`, the four dirs resolve to `C:\srv\cork\config`, `C:\srv\cork\data`, `C:\srv\cork\state`, and `C:\srv\cork\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "cork": {
      "command": "cork-mcp",
      "env": {
        "CORK_HOME": "/srv/cork"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CORK_DATA_DIR` overrides an explicit `--home` for that kind. Use `CORK_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CORK_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `cork-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `cork-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `cork-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `CORK_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CORK_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### clients

Manage clients

- **`cork-cli clients`** - List clients with their financial protection status (`warranty_status`), associated integration tenants, and the 10 most recent Cork Cyber Scores (`score_history`, newest first). For older scores, such as quarter-over-quarter trends or filtering by a date range, use `Get Client Score History`. Client UUIDs from this response are required by `Get Client Devices`, `Get Client Inboxes`, `Get Client Domains`, `Get Compliance Events`, and vulnerability tools. _note: If API user is a distributor, use partner_uuid to scope results to a specific partner._

### compliance

Manage compliance

- **`cork-cli compliance get-event-notification-settings`** - List the notification and alerting rules configured for compliance events on client assets. Shows which event types trigger alerts and how they are routed.
- **`cork-cli compliance get-event-types`** - List all compliance event types with their descriptions and cure periods. Use this to discover valid event_type values before filtering `Get Compliance Events`.
- **`cork-cli compliance get-events`** - List policy violations and risk events detected for a client's assets. Filter by event_type (use `Get Compliance Event Types` for valid values), device, inbox, or domain UUID. Use at_risk=true to show only currently active risks. Resolved events are excluded by default; set show_resolved=true to include them.

### distributor

Manage distributor

- **`cork-cli distributor get-partners`** - List partner sub-accounts managed by this distributor. Returns partner UUIDs that can be passed as partner_uuid to `Get Clients` and other tools to scope results to a specific partner. _note: distributor accounts only_
- **`cork-cli distributor provision-partner`** - Provision a new Partner account in the system. _note: Requires distributor privileges._

### integrations

Manage integrations

- **`cork-cli integrations connect`** - Connect an API-based integration. This creates a new integration that will immediately begin syncing data. Requires valid API credentials.
- **`cork-cli integrations delete`** - Delete an integration and stop all data collection from it. _note: Only API-created integrations can be deleted._
- **`cork-cli integrations get-available`** - List integration types that can be connected to Cork, including required credential fields. Use this before `Connect an Integration` to determine which vendor keys and credential schemas are supported.
- **`cork-cli integrations get-connected`** - List integrations that have been connected to Cork, including their vendor, connection status, and sync details. RMM integrations also carry an `installer` block describing whether software installs can run through them (`capable`, `requires_manual_setup`, `authorized`, `configured_package_managers`). Use it with `Get Client Devices` (`associated_endpoints[].integration`) to decide which integration an `Install Software` call will route through and whether it needs setup. Use this to discover integration UUIDs needed by `Get Integration Devices`, `Get Integration Users`, and `Get Integration Tenants`.
- **`cork-cli integrations update`** - Update an API-created integration's display name and/or credentials. _note: Only API-created integrations can be updated. When updating credentials, all credential fields must be provided._

### invoices

Manage invoices

- **`cork-cli invoices`** - List billing invoices. Returns invoice UUIDs required by `Get Invoice Line Items`. _note: If API user is a distributor, use partner_uuid to scope results to a specific partner._

### me

Manage me

- **`cork-cli me`** - Information on the authenticated user

### software

Manage software

- **`cork-cli software get-installer-history`** - List past software install attempts (most recent first) with their dispatch state, target client/device, package, and any errors. Every `Install Software` call appears here once dispatched. Filter by `client_uuid` or `device_uuid` to scope to a single client or device. `state` is one of queued, running, success, partial, error; 'success' means the RMM accepted the job, not that the on-device install finished.
- **`cork-cli software get-installer-setup`** - Get the one-time setup steps for an RMM vendor that requires manual setup before software installs work. Returns the script to create in the RMM, the exact name to give it, the settings to match, and the variables to declare. Use this when a connected integration shows `installer.requires_manual_setup=true` (and the package manager is missing from `installer.configured_package_managers`), or when `Install Software` returns `setup_required`. Vendors that auto-provision their script (e.g. Intune) report `requires_manual_setup=false` and need no setup.
- **`cork-cli software get-packages`** - List software packages available to install across supported package managers (WinGet, Chocolatey). Filter by `package_manager_key` to scope to a single manager, or `search` to substring-match name/publisher. Returns package_id values to pass to `Install Software`.
- **`cork-cli software install`** - Install a software package on a single mapped device via the device's RMM integration. The install is dispatched asynchronously through the RMM (Intune, NinjaRMM, Datto RMM); check `Get Installer History` for completion state. The device must have `can_install_software=true` in `Get Client Devices`. Required inputs: `mapped_device_uuid`, `package_manager_key`, `package_id`, `interpreter_key` (use `PS` for PowerShell). If this returns `setup_required` or `not_authorized`, the routing RMM integration needs setup; see `Get Installer Setup Instructions`.

### vulnerabilities

Manage vulnerabilities

- **`cork-cli vulnerabilities get-software`** - List individual software vulnerabilities with full CVE details including CVSS score, EPSS score, KEV (known exploited) status, and impacted version. Filter by minimum_cvss_score, minimum_epss_score, minimum_priority, or only_known_exploited=true to focus on the highest-risk findings. Scope by client_uuid or device_uuid.
- **`cork-cli vulnerabilities get-software-vulnerability-summary`** - Get a rollup of CVEs grouped by software product, showing number of impacted devices, impacted versions, and highest severity rating. Use client_uuid to scope to a single client. Follow up with `Get Software Vulnerabilities` to drill into specific CVEs for a product.

### warranties

Manage warranties

- **`cork-cli warranties`** - List active cyber warranty packages. To identify which clients lack coverage, check the warranty_status field in `Get Clients` results - clients with 'unwarranted' status have no active warranty.


### compliance


- **`cork-cli compliance overdue`** - Surface compliance events that have blown their event type's remediation window, bucketed by age.

- **`cork-cli compliance exclusions-due`** - List compliance exclusions and silenced alert rules whose review date has passed or that are flagged for review, across every client, oldest first.


### coverage


- **`cork-cli coverage gaps`** - Diff the devices a connector reports against the devices attributed to the client to expose endpoints one tool sees and another misses.


### integrations


- **`cork-cli integrations health`** - Flag connectors that are down, degraded, or reporting healthy while their last sync has gone stale, and name the clients they feed.


### score


- **`cork-cli score attribute`** - Explain why a client's Cork score moved, broken out by claims, compliance, coverage, and vulnerability impact.

- **`cork-cli score regressions`** - Rank every client by score change over a window, worst movers first.


### vulnerabilities


- **`cork-cli vulnerabilities triage`** - Rank software products by exploitability (known-exploited first, then EPSS, then CVSS) with a blast-radius device count and client names resolved.

- **`cork-cli vulnerabilities exposure`** - List every affected client, device, product, and version for a single CVE id.


### warranties


- **`cork-cli warranties exposure`** - Rank unwarranted or lapsed clients by current risk so coverage conversations start with the ones that need it most.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`cork-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`cork-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`cork-cli learnings list`** - Inspect taught rows
- **`cork-cli learnings forget <query>`** - Undo a teach
- **`cork-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`cork-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`cork-cli teach-pattern`** - Install a query/resource template up front
- **`cork-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `CORK_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `cork-cli` opens the database, older binaries refuse it with a version error - upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
cork-cli clients

# JSON for scripting and agents
cork-cli clients --json
# Filter to specific fields
cork-cli clients --json --select associated_tenants,created_at,hidden

# Dry run - show the request without sending
cork-cli clients --dry-run

# Agent mode - JSON + compact + no prompts in one flag
cork-cli clients --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
cork-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `cork-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/cork-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\cork-cli\config.toml` on Windows; `--home`, `CORK_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CORK_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CORK_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `CORK_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `cork-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `cork-cli doctor` to check credentials
- Verify the environment variable is set: `echo $CORK_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **403 on a distributor or integration endpoint** - An API key inherits the permissions of the user who created it; mint the key from a user with that scope
- **401 Unauthorized** - Set CORK_API_KEY to a current key (Cork platform: Admin, then API Keys) and run cork-cli doctor
- **score attribute or score regressions return nothing** - Run cork-cli sync first; both read the local mirror
