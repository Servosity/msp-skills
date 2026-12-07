# Blumira CLI

**Every Blumira finding, detection, and agent across your direct org and every MSP sub-account  -  in one offline-searchable store with cross-account triage and over-time trends no single API call can answer.**

Blumira's API and the community MCP return per-account, point-in-time snapshots. This CLI syncs findings, evidence, detection rules, and agent devices from your org and every MSP client account into a local SQLite store, so you get one ranked cross-account triage queue (triage), what-changed-since-last-sync (drift), MTTR and velocity trends (velocity), SLA aging (sla), detection coverage drift vs the MSP basis (coverage), and domain-controller exposure (exposure). It also mints and auto-refreshes its own JWT from your Client ID and Secret instead of making you bring your own.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `blumira-cli` and `blumira-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/blumira-v0.1.11/skills/blumira/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/blumira-v0.1.11/skills/blumira/install.ps1 | iex
   ```
3. Verify: `blumira-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=blumira). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/blumira --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/blumira --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `blumira-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the blumira skill from https://github.com/Servosity/msp-skills/tree/main/skills/blumira. The skill defines how its required CLI (`blumira-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=blumira).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `BLUMIRA_API_TOKEN` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the five platform binaries the builder downloads - macOS (`darwin-arm64`, `darwin-amd64`), Linux (`linux-arm64`, `linux-amd64`) and Windows (`windows-amd64`). Windows on ARM is released as a standalone binary but is not bundled, so use the manual config below there.

> **Claude Desktop bundle:** the `.mcpb` launches on macOS (Intel and Apple Silicon), Windows x64 and Linux x64. Every tool shells out to the companion `blumira-cli`. Releases cut from 2026-09-18 on ship that CLI inside the bundle; older bundles contain only the MCP server, so if yours lacks the companion, run the installer above first (or set `BLUMIRA_CLI_PATH` to an existing binary). Details: [#331](https://github.com/Servosity/msp-skills/issues/331).

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/blumira-v0.1.11/skills/blumira/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/blumira-v0.1.11/skills/blumira/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "blumira": {
      "command": "blumira-mcp",
      "env": {
        "BLUMIRA_API_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`blumira-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `BLUMIRA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `BLUMIRA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export BLUMIRA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
blumira-mcp --transport http
```

Set `BLUMIRA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Blumira uses OAuth2 client-credentials. Generate a Client ID + Client Secret in Settings > Organization > Generate API Credentials, then run `auth login --client-id <id> --client-secret <secret>`  -  the CLI exchanges them at https://auth.blumira.com/oauth/token (audience=public-api) for a ~30-day JWT, caches it, and refreshes it automatically. You can also export a pre-minted token as BLUMIRA_API_TOKEN. Keys are read-write by default; scope them read-only in the Blumira UI for safe read access. MSP tenants address sub-orgs by account_id; nothing is baked in.

## Quick Start

```bash
# Mint and cache a JWT from your API credentials.
blumira-cli auth login --client-id "$BLUMIRA_CLIENT_ID" --client-secret "$BLUMIRA_CLIENT_SECRET"

# Confirm auth + API reachability before syncing.
blumira-cli doctor

# List your MSP client accounts (sub-orgs).
blumira-cli msp get-accounts --json

# Pull findings, detections, and agents from the org and every account into the local store.
blumira-cli sync --full

# See the ranked open-findings queue across all clients.
blumira-cli triage --priority high --status open

# See what changed since the last sync.
blumira-cli drift --since 24h

```

## Unique Features

### Cross-account & over-time intelligence
- **`triage`**  -  One globally-ranked open-findings queue across every MSP client account.

  _Reach for this to start MSP triage: it answers 'what is on fire across all my clients right now' in one ranked list instead of one account at a time._

  ```bash
  blumira-cli triage --priority high --status open --agent
  ```
- **`drift`**  -  New, status-changed, and newly-resolved findings since the last sync, per account.

  _The shift-handoff / morning-standup answer  -  pick this when the user asks what is new or changed, not the full current state._

  ```bash
  blumira-cli drift --since 24h --agent
  ```
- **`velocity`**  -  Mean-time-to-resolve and open-rate per account or overall.

  _Use for reporting and trend tracking  -  it is the only way to get response-time trends Blumira's API does not expose._

  ```bash
  blumira-cli velocity --window 30d --by account --agent
  ```
- **`sla`**  -  Findings about to breach an age-based SLA across all accounts, ranked.

  _Pick this to catch findings slipping past SLA before they breach, instead of discovering breaches after the fact._

  ```bash
  blumira-cli sla --breach-in 4h --priority high --agent
  ```
- **`coverage`**  -  Detection rules missing or disabled in your org versus the MSP basis ruleset.

  _Use to find detection rules that silently drifted away from the MSP basis baseline._

  ```bash
  blumira-cli coverage --against basis --agent
  ```
- **`exposure`**  -  Cross-account agent rollup that flags stale or unprotected domain controllers.

  _Reach for this for billing/coverage reviews and to spot unprotected domain controllers across the whole MSP fleet._

  ```bash
  blumira-cli exposure --flag-dc-stale --agent
  ```
- **`audit`**  -  Findings that were resolved and then re-fired (reopened).

  _Use to catch premature or low-quality resolutions that re-fired._

  ```bash
  blumira-cli audit --min-reopens 2 --agent
  ```
- **`recurring`**  -  The same detection firing repeatedly across accounts and time.

  _Pick this to find the noisy detection or unfixed root cause that keeps generating findings._

  ```bash
  blumira-cli recurring --window 90d --min-count 3 --agent
  ```
- **`overview`**  -  One-screen per-account rollup: open findings by priority, agent coverage, and detection-coverage drift across every client.

  _Run this first each morning: it answers 'which client needs attention' before triage answers 'which finding'._

  ```bash
  blumira-cli overview --agent
  ```
- **`reconcile`**  -  Flat finding-to-org-to-assignee-to-status table for diffing against ConnectWise, Jira, or Zendesk.

  _Use when reconciling Blumira findings against an external ticketing system - one command replaces the manual cross-account export._

  ```bash
  blumira-cli reconcile --status open --csv
  ```
- **`evidence-search`**  -  Full-text search over synced finding evidence to find which findings mention an IOC, hostname, or user.

  _Reach for this during threat hunting when you have an indicator but not a finding ID._

  ```bash
  blumira-cli evidence-search "rdp brute force" --agent
  ```
- **`dc-roster`**  -  Every domain controller across all accounts with last check-in and protected/stale state.

  _Use for fleet and billing reviews needing the full DC inventory; use exposure instead for the prioritized stale/unprotected action list._

  ```bash
  blumira-cli dc-roster --agent
  ```
- **`workload`**  -  Open assigned findings grouped by owner across all accounts, with age buckets.

  _Use when balancing analyst assignments or reviewing team load before sprint or shift planning._

  ```bash
  blumira-cli workload --agent
  ```

### Access that beats the incumbent
- **`auth login`**  -  Mints, caches, and auto-refreshes the Blumira JWT from a Client ID + Secret.

  _Use once to authenticate; every other command then just works without manually exchanging or refreshing tokens._

  ```bash
  blumira-cli auth login --client-id "$BLUMIRA_CLIENT_ID" --client-secret "$BLUMIRA_CLIENT_SECRET"
  ```

## Recipes

### Morning MSP triage

```bash
blumira-cli sync --full && blumira-cli triage --priority high --status open --json
```

Sync every account, then pull the ranked high-priority open queue across all clients as JSON for a dashboard or agent.

### Shift-handoff drift report

```bash
blumira-cli drift --since 12h --json --select account,name,change
```

Show only what changed since the last sync with a narrow field set so an agent does not parse full finding payloads.

### Monthly velocity by account

```bash
blumira-cli velocity --window 30d --by account --csv
```

Export per-account MTTR and open-rate for a 30-day report.

### Find unprotected domain controllers

```bash
blumira-cli exposure --flag-dc-stale --json
```

List domain controllers across all accounts whose agent check-in is stale or missing.

### Hunt an indicator across every client's evidence

```bash
blumira-cli evidence-search "rdp brute force" --agent --select matches.finding_id,matches.name
```

Greps the locally cached evidence corpus plus synced finding payloads for an IOC/hostname/term and returns just the fields an agent needs  -  impossible upstream, where evidence is only retrievable per known finding ID. Pass --fetch to populate the evidence cache live first (bounded by --max-fetch).

## Usage

Run `blumira-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `BLUMIRA_CONFIG_DIR`, `BLUMIRA_DATA_DIR`, `BLUMIRA_STATE_DIR`, or `BLUMIRA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `BLUMIRA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export BLUMIRA_HOME=/srv/blumira
blumira-cli doctor
```

On Windows (PowerShell):

```powershell
$env:BLUMIRA_HOME = "C:\ProgramData\blumira"
blumira-cli doctor
```

Under `BLUMIRA_HOME=/srv/blumira`, the four dirs resolve to `/srv/blumira/config`, `/srv/blumira/data`, `/srv/blumira/state`, and `/srv/blumira/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:BLUMIRA_HOME = "C:\srv\blumira"
blumira-cli doctor
```

Under `$env:BLUMIRA_HOME = "C:\srv\blumira"`, the four dirs resolve to `C:\srv\blumira\config`, `C:\srv\blumira\data`, `C:\srv\blumira\state`, and `C:\srv\blumira\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "blumira": {
      "command": "blumira-mcp",
      "env": {
        "BLUMIRA_HOME": "/srv/blumira"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `BLUMIRA_DATA_DIR` overrides an explicit `--home` for that kind. Use `BLUMIRA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `BLUMIRA_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `blumira-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `blumira-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `blumira-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `BLUMIRA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `BLUMIRA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### health

Manage health

- **`blumira-cli health`** - Get API health

### msp

Manage msp

- **`blumira-cli msp add-account-finding-comment`** - Add a comment to a finding for your MSP sub-account
- **`blumira-cli msp get`** - Get a specific MSP sub-account by ID
- **`blumira-cli msp get-account-agents-devices`** - Get or search agents devices for your MSP sub-account
- **`blumira-cli msp get-account-agents-keys`** - Get or search agents keys for your MSP sub-account
- **`blumira-cli msp get-account-finding`** - Get a specific finding by ID for your MSP sub-account
- **`blumira-cli msp get-account-finding-comments`** - Get comments for a specific finding for your MSP sub-account
- **`blumira-cli msp get-account-finding-evidence`** - Returns evidence keys and a paginated first page of evidence rows for the finding in one call. Same contract as GET /org/findings/{finding_id}/evidence; finding must belong to the sub-account (account_id).
- **`blumira-cli msp get-account-findings`** - Get or search findings for your MSP sub-account
- **`blumira-cli msp get-accounts`** - Get or search sub-accounts for your MSP
- **`blumira-cli msp get-accounts-findings`** - Get or search findings for all your MSP sub-accounts
- **`blumira-cli msp get-agents-device`** - Get a specific agents device by ID for your MSP sub-account
- **`blumira-cli msp get-agents-key`** - Get a specific agents key by ID for your MSP sub-account
- **`blumira-cli msp get-detection-rule-by-account`** - Get a detection rule by ID for your MSP sub-account
- **`blumira-cli msp get-detection-rules-by-account`** - List detection rules for your MSP sub-account
- **`blumira-cli msp get-msp-detection-rule`** - Get a basis detection rule by ID (for MSP bulk detail)
- **`blumira-cli msp get-msp-detection-rules`** - List basis detection rules (catalog) for MSP bulk
- **`blumira-cli msp list-users`** - Get or search users for your MSP sub-account
- **`blumira-cli msp resolve-finding`** - Resolve a finding for your MSP sub-account
- **`blumira-cli msp set-finding-owners`** - Assign owners to a finding for your MSP sub-account

### org

Manage org

- **`blumira-cli org controller-direct-add-comment`** - Add a comment to a finding in the org
- **`blumira-cli org controller-direct-get`** - Get a specific finding by ID
- **`blumira-cli org controller-direct-get-agents-device`** - Get a specific agents device by ID
- **`blumira-cli org controller-direct-get-agents-devices`** - Get or search agents devices
- **`blumira-cli org controller-direct-get-agents-key`** - Get a specific agents key by ID
- **`blumira-cli org controller-direct-get-agents-keys`** - Get or search agents keys
- **`blumira-cli org controller-direct-get-by`** - Get or search findings for your organization
- **`blumira-cli org controller-direct-get-comments`** - Get comments for a specific finding
- **`blumira-cli org controller-direct-get-details`** - Get details for a specific finding
- **`blumira-cli org controller-direct-get-detection-rule`** - Get a detection rule by ID
- **`blumira-cli org controller-direct-get-detection-rules-by`** - List detection rules for your organization
- **`blumira-cli org controller-direct-get-evidence`** - Returns evidence keys (schema) and a paginated first page of evidence rows for the finding in one call. Resolves the finding to its match and orchestrates evidence_key + evidence from bdf-matches. Use query params for pagination (e.g. page=2 for subsequent pages).
- **`blumira-cli org controller-direct-list-users`** - Get or search users for your organization
- **`blumira-cli org controller-direct-resolve-finding`** - Resolve a finding
- **`blumira-cli org controller-direct-set-owners`** - Assign owners to a finding

### resolutions

Manage resolutions

- **`blumira-cli resolutions`** - Get resolution options for findings


### audit


- **`blumira-cli audit`** - Findings that were resolved and then re-fired (reopened).


### auth


- **`blumira-cli auth login`** - Mints, caches, and auto-refreshes the Blumira JWT from a Client ID + Secret.


### coverage


- **`blumira-cli coverage`** - Detection rules missing or disabled in your org versus the MSP basis ruleset.


### dc-roster


- **`blumira-cli dc-roster`** - Every domain controller across all accounts with last check-in and protected/stale state.


### drift


- **`blumira-cli drift`** - New, status-changed, and newly-resolved findings since the last sync, per account.


### evidence-search


- **`blumira-cli evidence-search`** - Full-text search over synced finding evidence to find which findings mention an IOC, hostname, or user.


### exposure


- **`blumira-cli exposure`** - Cross-account agent rollup that flags stale or unprotected domain controllers.


### overview


- **`blumira-cli overview`** - One-screen per-account rollup: open findings by priority, agent coverage, and detection-coverage drift across every client.


### reconcile


- **`blumira-cli reconcile`** - Flat finding-to-org-to-assignee-to-status table for diffing against ConnectWise, Jira, or Zendesk.


### recurring


- **`blumira-cli recurring`** - The same detection firing repeatedly across accounts and time.


### sla


- **`blumira-cli sla`** - Findings about to breach an age-based SLA across all accounts, ranked.


### triage


- **`blumira-cli triage`** - One globally-ranked open-findings queue across every MSP client account.


### velocity


- **`blumira-cli velocity`** - Mean-time-to-resolve and open-rate per account or overall.


### workload


- **`blumira-cli workload`** - Open assigned findings grouped by owner across all accounts, with age buckets.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`blumira-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`blumira-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`blumira-cli learnings list`** - Inspect taught rows
- **`blumira-cli learnings forget <query>`** - Undo a teach
- **`blumira-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`blumira-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`blumira-cli teach-pattern`** - Install a query/resource template up front
- **`blumira-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `BLUMIRA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `blumira-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
blumira-cli health

# JSON for scripting and agents
blumira-cli health --json
# Filter to specific fields by name
blumira-cli health --json --select <field>[,<field>...]

# Dry run  -  show the request without sending
blumira-cli health --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
blumira-cli health --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
blumira-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `blumira-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/blumira-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\blumira-cli\config.toml` on Windows; `--home`, `BLUMIRA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `BLUMIRA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `BLUMIRA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `BLUMIRA_API_TOKEN` | per_call | No | Set to your API credential. |
| `BLUMIRA_CLIENT_ID` | auth_flow_input | No | Blumira API Client ID (Settings > Organization > Generate API Credentials). Used with BLUMIRA_CLIENT_SECRET by `auth login` to mint a JWT. |
| `BLUMIRA_CLIENT_SECRET` | auth_flow_input | No | Set during initial auth setup. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `blumira-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `blumira-cli doctor` to check credentials
- Verify the environment variable is set: `echo $BLUMIRA_API_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401/403 'Key not authorized' or 'Authorization field missing'**  -  Run `auth login` again  -  the JWT is missing or expired (tokens last ~30 days). Check `doctor`.
- **Empty results from triage/drift/velocity**  -  Run `sync --full` first; the cross-account and over-time commands read the local store, which needs at least one sync (drift/velocity need two).
- **429 / rate limited**  -  The client backs off automatically (MSP limit is 100 req/s); rerun, or narrow with finding filters like --priority or --status.
- **MSP command returns nothing for an account**  -  Confirm the account_id with `msp get-accounts`; per-account endpoints require a valid sub-org UUID.
