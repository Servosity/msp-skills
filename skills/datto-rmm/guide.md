# Datto RMM CLI

**Every Datto RMM API operation, plus a local SQLite fleet store and fleet-wide analytics no other Datto tool has.**

datto-rmm-cli mirrors the full Datto RMM v2 API (sites, devices, alerts, jobs, audit, variables) and syncs your whole multi-site fleet into local SQLite. That unlocks questions no single API call can answer: stale devices, alert storms, software sprawl, warranty cliffs, patch and AV gaps, and one-shot QBR scorecards  -  all offline, agent-native, and composable with jq.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `datto-rmm-cli` and `datto-rmm-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/datto-rmm-v0.1.16/skills/datto-rmm/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/datto-rmm-v0.1.16/skills/datto-rmm/install.ps1 | iex
   ```
3. Verify: `datto-rmm-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=datto-rmm). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/datto-rmm --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/datto-rmm --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `datto-rmm-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the datto-rmm skill from https://github.com/Servosity/msp-skills/tree/main/skills/datto-rmm. The skill defines how its required CLI (`datto-rmm-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=datto-rmm).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `DATTO_RMM_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/datto-rmm-v0.1.16/skills/datto-rmm/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/datto-rmm-v0.1.16/skills/datto-rmm/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "datto-rmm": {
      "command": "datto-rmm-mcp",
      "env": {
        "DATTO_RMM_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`datto-rmm-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DATTO_RMM_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DATTO_RMM_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DATTO_RMM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
datto-rmm-mcp --transport http
```

Set `DATTO_RMM_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Datto RMM uses OAuth 2.0. You have an API key and an API secret key (Setup > Users > generate API keys in the Datto RMM web UI). The first API call mints a bearer token for you from DATTO_RMM_API_KEY + DATTO_RMM_API_SECRET_KEY (no manual token handling) and caches it in the 0600 credential store, bound to that key and host. Pick your region with DATTO_RMM_PLATFORM (pinotage, merlot, concord, vidal, zinfandel, syrah) or set DATTO_RMM_API_URL directly. Tokens last about 100 hours; a fresh one is minted 5 minutes before the cached one expires (run auth logout to drop a revoked token).

## Quick Start

```bash
# Confirm your API key/secret and platform mint a valid token and the API is reachable.
datto-rmm-cli doctor

# Pull every site, device, and alert into the local SQLite store.
datto-rmm-cli sync

# First payoff: every device that hasn't checked in for 30 days, across all sites.
datto-rmm-cli fleet stale --days 30

# Every endpoint with antivirus disabled or not running, fleet-wide.
datto-rmm-cli fleet av-gaps --status not-running

# Full-text search the synced fleet for a site, device, or alert.
datto-rmm-cli search "acme"

```

## Unique Features

### Fleet hygiene that compounds
- **`fleet stale`**  -  Lists every device across all customer sites that hasn't checked in within a chosen window, so you catch dead agents before the customer does.

  _Reach for this when you need the authoritative list of unreachable or abandoned endpoints across the entire fleet, not just one site._

  ```bash
  datto-rmm-cli fleet stale --days 30 --agent --select hostname,siteName,lastSeen,online
  ```
- **`fleet sprawl`**  -  Rolls up audited software across the whole fleet to show how many installs of an app exist and the spread of versions, exposing license waste and unpatched copies.

  _Reach for this when you need a license-true or vulnerability-true count of an application across every endpoint, not a per-device lookup._

  ```bash
  datto-rmm-cli fleet sprawl --name "Google Chrome" --agent
  ```
- **`fleet agent-drift`**  -  Shows which devices run out-of-date RMM agents across the fleet, ranked by how far behind the newest version they are.

  _Reach for this to find endpoints whose stale RMM agent may be missing monitors before troubleshooting visibility gaps._

  ```bash
  datto-rmm-cli fleet agent-drift --agent --select hostname,siteName,cagVersion,lastSeen
  ```
- **`fleet udf`**  -  Rolls one device user-defined field up across every synced site: each distinct value with its device and site counts, how many devices leave it empty, and the devices behind one value or behind the gaps.

  _Reach for this when a UDF carries an MSP convention (contract tier, backup state, owner) and you need every device across every customer that breaks it._

  ```bash
  datto-rmm-cli fleet udf udf7 --agent
  ```

### Alert intelligence
- **`fleet storms`**  -  Ranks the noisiest devices and sites by alert volume over a time window so the NOC can tune monitors instead of drowning in tickets.

  _Reach for this to find the alert-fatigue offenders driving ticket volume before recommending monitor or threshold changes._

  ```bash
  datto-rmm-cli fleet storms --days 7 --top 20 --agent
  ```
- **`fleet av-gaps`**  -  Finds every device fleet-wide where antivirus is missing, disabled, or not running, so security gaps surface before an incident does.

  _Reach for this when you need the definitive list of unprotected endpoints across all customers for a security review or incident sweep._

  ```bash
  datto-rmm-cli fleet av-gaps --status not-running --agent --select hostname,siteName,antivirus.antivirusProduct,antivirus.antivirusStatus
  ```
- **`fleet resolve-storm`**  -  Bulk-resolves the open alerts on the noisiest devices and sites from the storm ranking, so Monday triage ends with a clean queue instead of a worklist.

  _Reach for this when a monitor misfire flooded the queue and you need to act on the ranking, not just look at it; defaults to a plan-only preview, and nothing resolves without --confirm._

  ```bash
  datto-rmm-cli fleet resolve-storm --days 7 --top 10 --agent
  ```
- **`fleet device-timeline`**  -  Stitches one device's alerts and activity-log entries (which surface job, audit, and user actions) into a single chronological timeline from the local store.

  _Reach for this during triage when a device keeps misbehaving and you need its full recent history in one stream, not four console tabs._

  ```bash
  datto-rmm-cli fleet device-timeline ACME-DC01 --days 30 --agent
  ```

### Lifecycle and compliance
- **`fleet patch-gaps`**  -  Ranks every device by missing-patch count across all sites so you remediate the most-exposed endpoints first.

  _Reach for this to prioritize patch remediation fleet-wide by exposure rather than checking one device at a time._

  ```bash
  datto-rmm-cli fleet patch-gaps --min-missing 5 --agent
  ```
- **`fleet warranty`**  -  Surfaces every device whose hardware warranty expires within a window, sorted by date and site, ready to drop into a QBR refresh plan.

  _Reach for this when preparing a hardware-refresh or QBR budget conversation that needs the expiring-warranty list across all customers._

  ```bash
  datto-rmm-cli fleet warranty --within 60 --agent --select hostname,siteName,warrantyDate,deviceType.type
  ```
- **`fleet scorecard`**  -  Produces a one-shot per-site health card fusing device counts, alert volume, patch coverage, AV coverage, warranty exposure, and agent drift for QBRs.

  _Reach for this when you or a vCIO need an instant customer-health summary to open a QBR or flag an at-risk account._

  ```bash
  datto-rmm-cli fleet scorecard "Acme Corporation" --agent
  ```
- **`fleet orphans`**  -  Cross-references long-stale, suspended, or deleted devices that still count against a site so you stop billing and monitoring phantom endpoints.

  _Reach for this when cleaning up a site's device roster or auditing billing accuracy against what is actually alive._

  ```bash
  datto-rmm-cli fleet orphans --stale-days 90 --agent
  ```

### Receipts and data trust
- **`fleet job-results`**  -  Fetches every device's result for one quick job and rolls them into a single pass/fail table, so a 200-device push is verified in one command.

  _Reach for this after any quick-job push to answer which devices errored or printed nothing; fetches live per device, so it needs credentials and a synced cohort (--devices, --site, or --all)._

  ```bash
  datto-rmm-cli fleet job-results 8d3f2c1a-4b6e-4f0a-9c2d-1a2b3c4d5e6f --devices 0a1b2c3d-uid1,4e5f6a7b-uid2 --failed-only --agent
  ```
- **`fleet snapshot`**  -  Freezes the current synced fleet state into a labeled, dated archive so any number you report can be reproduced later as a receipt.

  _Reach for this before a QBR or audit so a disputed number weeks later can be proven against the dated snapshot; run sync first so the receipt reflects fresh data._

  ```bash
  datto-rmm-cli fleet snapshot --label q2-acme --note "QBR baseline"
  ```
- **`fleet diff`**  -  Diffs two fleet snapshots (or a snapshot vs the live store) to show devices added or removed and warranty, patch, AV, and agent-version movement since the baseline.

  _Reach for this in QBR prep to lead with the delta story: what got better, what slipped, what arrived and left; both sides read the synced store, so sync before snapshotting._

  ```bash
  datto-rmm-cli fleet diff --from q1-acme --to q2-acme --agent
  ```
- **`fleet sync-gaps`**  -  Verifies every synced resource pulled all pages by comparing stored row counts against the API's reported totals, so you can trust fleet numbers before reporting them.

  _Reach for this after sync and before any fleet report; an incomplete devices table makes every downstream number quietly wrong._

  ```bash
  datto-rmm-cli fleet sync-gaps --agent
  ```

## Recipes

### Find unprotected endpoints for a security review

```bash
datto-rmm-cli fleet av-gaps --status not-running --agent --select hostname,siteName,antivirus.antivirusProduct,antivirus.antivirusStatus
```

Returns only the fields an agent needs from the deeply-nested device record (antivirus is a sub-object), so context stays small.

### Patch-remediation worklist by exposure

```bash
datto-rmm-cli fleet patch-gaps --min-missing 5 --agent
```

Every device missing 5+ patches across all sites, ranked, ready to feed a remediation job.

### QBR prep for one customer

```bash
datto-rmm-cli fleet scorecard "Acme Corporation" --agent
```

One health card fusing device counts, open alerts, patch %, AV %, warranty exposure, and agent drift.

### Hardware-refresh budget list

```bash
datto-rmm-cli fleet warranty --within 90 --agent --select hostname,siteName,warrantyDate
```

Devices whose warranty expires within 90 days, sorted by date  -  drop straight into a QBR.

## Usage

Run `datto-rmm-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DATTO_RMM_CONFIG_DIR`, `DATTO_RMM_DATA_DIR`, `DATTO_RMM_STATE_DIR`, or `DATTO_RMM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DATTO_RMM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DATTO_RMM_HOME=/srv/datto-rmm
datto-rmm-cli doctor
```

On Windows (PowerShell):

```powershell
$env:DATTO_RMM_HOME = "C:\ProgramData\datto-rmm"
datto-rmm-cli doctor
```

Under `DATTO_RMM_HOME=/srv/datto-rmm`, the four dirs resolve to `/srv/datto-rmm/config`, `/srv/datto-rmm/data`, `/srv/datto-rmm/state`, and `/srv/datto-rmm/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DATTO_RMM_HOME = "C:\srv\datto-rmm"
datto-rmm-cli doctor
```

Under `$env:DATTO_RMM_HOME = "C:\srv\datto-rmm"`, the four dirs resolve to `C:\srv\datto-rmm\config`, `C:\srv\datto-rmm\data`, `C:\srv\datto-rmm\state`, and `C:\srv\datto-rmm\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "datto-rmm": {
      "command": "datto-rmm-mcp",
      "env": {
        "DATTO_RMM_HOME": "/srv/datto-rmm"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DATTO_RMM_DATA_DIR` overrides an explicit `--home` for that kind. Use `DATTO_RMM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DATTO_RMM_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `datto-rmm-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are never cached on disk. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `datto-rmm-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `datto-rmm-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `DATTO_RMM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DATTO_RMM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### account

Manage account

- **`datto-rmm-cli account create-variable`** - Creates an account variable
- **`datto-rmm-cli account delete-variable`** - Deletes the account variable identified by the given variable Id.
- **`datto-rmm-cli account get-components`** - Fetches the components records of the authenticated user's account.
- **`datto-rmm-cli account get-dnet-site-mappings`** - Fetches the sites records with its mapped dnet network id for the authenticated user's account.
- **`datto-rmm-cli account get-sites`** - Fetches the site records of the authenticated user's account.
- **`datto-rmm-cli account get-user`** - Fetches the authenticated user's account data.
- **`datto-rmm-cli account get-user-closed-alerts`** - If the muted parameter is not provided, both muted and umuted alerts will be queried.
- **`datto-rmm-cli account get-user-devices`** - Fetches the devices of the authenticated user's account.
- **`datto-rmm-cli account get-user-open-alerts`** - If the muted parameter is not provided, both muted and umuted alerts will be queried.
- **`datto-rmm-cli account get-users`** - Fetches the authentication users records of the authenticated user's account.
- **`datto-rmm-cli account get-variables`** - Fetches the account variables.
- **`datto-rmm-cli account update-variable`** - Updates the account variable identified by the given variable Id.

### activity-logs

Manage activity logs

- **`datto-rmm-cli activity-logs`** - Fetches the activity logs.

### alert

Manage alert

- **`datto-rmm-cli alert <alertUid>`** - Fetches data of the alert identified by the given alert Uid.

### audit

Manage audit

- **`datto-rmm-cli audit get-device`** - Fetches audit data of the generic device identified the given device Uid.
- **`datto-rmm-cli audit get-device-by-mac-address`** - Fetches audit data of the generic device(s) identified the given MAC address in format: XXXXXXXXXXXX
- **`datto-rmm-cli audit get-device-software`** - Fetches audited software of the generic device identified the given device Uid.
- **`datto-rmm-cli audit get-esxi-host`** - Fetches audit data of the ESXi host identified the given device Uid.
- **`datto-rmm-cli audit get-printer`** - Fetches audit data of the printer identified the given device Uid.

### device

Manage device

- **`datto-rmm-cli device get-by-id`** - Fetches data of the device identified by the given device Id.
- **`datto-rmm-cli device get-by-mac-address`** - Fetches data of the device(s) identified by the given MAC address in format: XXXXXXXXXXXX
- **`datto-rmm-cli device get-by-uid`** - Fetches data of the device identified by the given device Uid.

### filter

Manage filter

- **`datto-rmm-cli filter get-custom`** - Fetches the custom device filters for the user (using administrator role).
- **`datto-rmm-cli filter get-defaults`** - Fetches the default device filters.

### job

Manage job

- **`datto-rmm-cli job <jobUid>`** - Fetches data of the job identified by the given job Uid.

### site

Manage site

- **`datto-rmm-cli site create`** - Creates a new site in the authenticated user's account.
- **`datto-rmm-cli site get`** - Fetches data of the site (including total number of devices) identified by the given site Uid.
- **`datto-rmm-cli site update`** - Updates the site identified by the given site Uid.

### system

Manage system

- **`datto-rmm-cli system get`** - Fetches the request rate status for the authenticated user's account.
- **`datto-rmm-cli system get-pagination-configurations`** - Fetches the pagination configurations.
- **`datto-rmm-cli system get-status`** - Fetches the system status (start date, status and version).

### user

Manage user

- **`datto-rmm-cli user`** - Resets the authenticated user's API access and secret keys.


### fleet


- **`datto-rmm-cli fleet stale`** - Lists every device across all customer sites that hasn't checked in within a chosen window, so you catch dead agents before the customer does.

- **`datto-rmm-cli fleet storms`** - Ranks the noisiest devices and sites by alert volume over a time window so the NOC can tune monitors instead of drowning in tickets.

- **`datto-rmm-cli fleet patch-gaps`** - Ranks every device by missing-patch count across all sites so you remediate the most-exposed endpoints first.

- **`datto-rmm-cli fleet av-gaps`** - Finds every device fleet-wide where antivirus is missing, disabled, or not running, so security gaps surface before an incident does.

- **`datto-rmm-cli fleet sprawl`** - Rolls up audited software across the whole fleet to show how many installs of an app exist and the spread of versions, exposing license waste and unpatched copies.

- **`datto-rmm-cli fleet warranty`** - Surfaces every device whose hardware warranty expires within a window, sorted by date and site, ready to drop into a QBR refresh plan.

- **`datto-rmm-cli fleet scorecard`** - Produces a one-shot per-site health card fusing device counts, alert volume, patch coverage, AV coverage, warranty exposure, and agent drift for QBRs.

- **`datto-rmm-cli fleet agent-drift`** - Shows which devices run out-of-date RMM agents across the fleet, ranked by how far behind the newest version they are.

- **`datto-rmm-cli fleet orphans`** - Cross-references long-stale, suspended, or deleted devices that still count against a site so you stop billing and monitoring phantom endpoints.

- **`datto-rmm-cli fleet resolve-storm`** - Bulk-resolves the open alerts on the noisiest devices and sites from the storm ranking, so Monday triage ends with a clean queue instead of a worklist.

- **`datto-rmm-cli fleet job-results`** - Fetches every device's result for one quick job and rolls them into a single pass/fail table, so a 200-device push is verified in one command.

- **`datto-rmm-cli fleet snapshot`** - Freezes the current synced fleet state into a labeled, dated archive so any number you report can be reproduced later as a receipt.

- **`datto-rmm-cli fleet diff`** - Diffs two fleet snapshots (or a snapshot vs the live store) to show devices added or removed and warranty, patch, AV, and agent-version movement since the baseline.

- **`datto-rmm-cli fleet device-timeline`** - Stitches one device's alerts and activity-log entries (which surface job, audit, and user actions) into a single chronological timeline from the local store.

- **`datto-rmm-cli fleet sync-gaps`** - Verifies every synced resource pulled all pages by comparing stored row counts against the API's reported totals, so you can trust fleet numbers before reporting them.

- **`datto-rmm-cli fleet udf`** - Rolls one device user-defined field up across every synced site: each distinct value with its device and site counts, how many devices leave it empty, and the devices behind one value or behind the gaps.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`datto-rmm-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`datto-rmm-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`datto-rmm-cli learnings list`** - Inspect taught rows
- **`datto-rmm-cli learnings forget <query>`** - Undo a teach
- **`datto-rmm-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`datto-rmm-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`datto-rmm-cli teach-pattern`** - Install a query/resource template up front
- **`datto-rmm-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DATTO_RMM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `datto-rmm-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
datto-rmm-cli alert mock-value

# JSON for scripting and agents
datto-rmm-cli alert mock-value --json
# Filter to specific fields by name
datto-rmm-cli alert mock-value --json --select <field>[,<field>...]

# Dry run  -  show the request without sending
datto-rmm-cli alert mock-value --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
datto-rmm-cli alert mock-value --agent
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
datto-rmm-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `datto-rmm-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/datto-rmm-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\datto-rmm-cli\config.toml` on Windows; `--home`, `DATTO_RMM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DATTO_RMM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DATTO_RMM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `DATTO_RMM_API_KEY` | auth_flow_input | Yes | Set during initial auth setup. |
| `DATTO_RMM_API_SECRET_KEY` | auth_flow_input | Yes | Set during initial auth setup. |
| `DATTO_RMM_TOKEN` | per_call | No | A pre-minted bearer token; when set, nothing is minted. |
| `DATTO_RMM_PLATFORM` | config | No | Your region: pinotage, merlot (default), concord, vidal, zinfandel or syrah. |
| `DATTO_RMM_API_URL` | config | No | The full API base for your region (host root or `.../api`); wins over `DATTO_RMM_PLATFORM`. |
| `DATTO_RMM_BASE_URL` | config | No | The exact API base URL; wins over both. |
| `DATTO_RMM_NO_CONFIG_WRITE` | config | No | `1` keeps every credential off disk: tokens are minted per run and `auth login` refuses. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `datto-rmm-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Credential safety

- Every API request, the token request and the bearer token go only to the scheme, host and port of the API base URL: `DATTO_RMM_BASE_URL`, or the host `DATTO_RMM_PLATFORM` or `DATTO_RMM_API_URL` names (default `https://merlot-api.centrastage.net/api`). The token request is `POST /auth/oauth/token` on that same host. A request that would carry a credential anywhere else, over plain http, or across a redirect to another host is refused before it is sent, and a next-page link moves only the page number.
- Any output, file, store write or MCP result that would repeat `DATTO_RMM_API_KEY`, `DATTO_RMM_API_SECRET_KEY`, `DATTO_RMM_TOKEN`, a minted token or a credential a response carries (a site proxy password, the keys `resetApiKeys` issues) is replaced by a notice such as "[credkit: withheld from stdout: it carried a credential this program holds]", so rotate API keys in the Datto RMM web UI, where you can read the new pair. Responses are never cached on disk, and those response fields are replaced by `[redacted]` before a record reaches the local store, so a site with a proxy password still syncs.
- Only `credentials.toml` (mode 0600) holds a credential. The API key and secret from the environment are never written to disk. A minted token is cached there (not at all under `DATTO_RMM_NO_CONFIG_WRITE=1`), bound to the host and API key it was minted for: another key mints its own, and a token is never sent to another platform.
- `--dry-run` sends nothing and never mints a token. Over MCP, a call that changes Datto RMM returns a preview and sends only with `confirm: true`, and a tool argument can never name a file to read or write.

### Keeping credentials off disk (optional)

By default the connector caches the token it mints in the config file so the next
command does not have to mint another one. Set `DATTO_RMM_NO_CONFIG_WRITE=1` to turn that
off: nothing is written, and each run mints a fresh token instead. Use it when
your secrets live in Keychain, Windows Credential Manager, or any launcher that
injects them as environment variables at process start, and you do not want a
plaintext copy on disk.

It gates only credential writes. It does not change any other write the CLI makes
(the local SQLite store, the response cache, receipts), and it does not erase a
config file that already exists: an existing file is still read, just never
updated. Remove the file yourself, or run `auth logout`, if you want it gone.

| What changes | With `DATTO_RMM_NO_CONFIG_WRITE=1` |
| --- | --- |
| Token cache | Not written. A fresh token is minted per invocation. |
| `auth login` | Refuses, naming the variable, instead of reporting a save that did not happen. |
| `auth set-token` | Refuses, naming the variable, instead of reporting a save that did not happen. |
| `auth logout` | Still clears an existing config file. The erase is not a credential write. |
| MCP server | Honours the same variable, so a Claude Desktop install gets no plaintext token cache either. |

Set it in the shell for CLI use, or through the install prompt of the same name
for the MCP server. Any value other than blank, `0`, `false`, `no` or `off`
turns it on. See issue #270.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `datto-rmm-cli doctor` to check credentials
- Verify the environment variable is set: `echo $DATTO_RMM_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized on every call**  -  Re-check DATTO_RMM_API_KEY and DATTO_RMM_API_SECRET_KEY, and confirm DATTO_RMM_PLATFORM matches your account region (run: datto-rmm-cli doctor).
- **Token works but all lists are empty**  -  Run 'datto-rmm-cli sync' first  -  fleet analytics read the local store, which starts empty.
- **Wrong region / host not found**  -  Set DATTO_RMM_PLATFORM to your platform (pinotage, merlot, concord, vidal, zinfandel, syrah) or DATTO_RMM_API_URL to the full https://<platform>-api.centrastage.net base.
- **429 / request-rate errors during a big sync**  -  The sync backs off and retries automatically; if it persists, wait for the rate window to reset or sync fewer resources at once.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**aaronengels/DattoRMM**](https://github.com/aaronengels/DattoRMM)  -  PowerShell (85 stars)
- [**josh-fisher/datto-rmm**](https://github.com/josh-fisher/datto-rmm)  -  TypeScript
- [**wyre-technology/node-datto-rmm**](https://github.com/wyre-technology/node-datto-rmm)  -  TypeScript
- [**wyre-technology/datto-rmm-mcp**](https://github.com/wyre-technology/datto-rmm-mcp)  -  TypeScript
- [**pncit/datto-rmm-api-client**](https://github.com/pncit/datto-rmm-api-client)  -  TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
