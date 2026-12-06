# Tactical RMM CLI

**Every Tactical RMM endpoint as a typed command, plus an offline SQLite mirror and cross-entity fleet queries the web UI can't express.**

A terminal-native, agent-native control plane for self-hosted Tactical RMM. Mirror your fleet into local SQLite, run cross-entity queries (fleet health, triage, patch posture, coverage) that no single API call returns, fan scripts out across a filtered cohort, and pipe clean JSON anywhere.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `tactical-rmm-cli` and `tactical-rmm-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/tactical-rmm-v0.1.13/skills/tactical-rmm/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/tactical-rmm-v0.1.13/skills/tactical-rmm/install.ps1 | iex
   ```
3. Verify: `tactical-rmm-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=tactical-rmm). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/tactical-rmm --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/tactical-rmm --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `tactical-rmm-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the tactical-rmm skill from https://github.com/Servosity/msp-skills/tree/main/skills/tactical-rmm. The skill defines how its required CLI (`tactical-rmm-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=tactical-rmm).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `TRMM_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/tactical-rmm-v0.1.13/skills/tactical-rmm/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/tactical-rmm-v0.1.13/skills/tactical-rmm/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "tactical-rmm": {
      "command": "tactical-rmm-mcp",
      "env": {
        "TRMM_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`tactical-rmm-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `TACTICAL_RMM_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `TACTICAL_RMM_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export TACTICAL_RMM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
tactical-rmm-mcp --transport http
```

Set `TACTICAL_RMM_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Authenticate with a Tactical RMM API key in the X-API-KEY header (Settings > Global Settings > API Keys; bypasses 2FA). Set TRMM_API_KEY and point the CLI at your self-hosted API host (e.g. https://api.your-domain.com). No tenant is baked in.

## Quick Start

```bash
# Confirm the API key and host are reachable.
tactical-rmm-cli doctor

# Mirror agents, clients, checks, alerts, inventory into the local store.
tactical-rmm-cli sync

# One-shot posture of the whole fleet.
tactical-rmm-cli fleet health

# See which agents need attention first.
tactical-rmm-cli triage --limit 20

# Offline FTS across synced entities.
tactical-rmm-cli search term

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Cross-entity fleet intelligence
- **`fleet health`**  -  Whole-fleet posture in one command: online/offline/overdue agents, failing checks, pending reboots, outstanding patches, active alerts.

  _Size up an environment before drilling in._

  ```bash
  tactical-rmm-cli fleet health
  ```
- **`triage`**  -  Ranked list of agents needing attention, scored across offline state, failing checks, reboots and patches.

  _Decide what to fix first across hundreds of endpoints._

  ```bash
  tactical-rmm-cli triage --limit 20
  ```
- **`agents stale`**  -  Agents whose last check-in exceeds a threshold, with client and site.

  _Find abandoned endpoints before they become a gap._

  ```bash
  tactical-rmm-cli agents stale --days 7
  ```
- **`since`**  -  What changed across the fleet since a window: new alerts, newly-offline agents.

  _Start a shift seeing only what moved._

  ```bash
  tactical-rmm-cli since 2h
  ```
- **`clients scorecard`**  -  One posture row per client: agent count, online share, failing checks, pending patches, open alerts.

  _Use for per-customer health rollups and QBR prep instead of clicking through every client._

  ```bash
  tactical-rmm-cli clients scorecard --agent
  ```

### Patch & inventory
- **`patch posture`**  -  Per-client/site rollup of pending Windows updates and reboots.

  _Answer who is behind on patches in one call._

  ```bash
  tactical-rmm-cli patch posture --by client
  ```
- **`software find`**  -  Which agents have a given software package installed across the fleet.

  _Answer who is exposed during a CVE scramble._

  ```bash
  tactical-rmm-cli software find openssl
  ```
- **`services down`**  -  Agents where a named Windows service is stopped, across the whole fleet. Live fan-out: requires TRMM_API_KEY (agent list comes from the local store).

  _Use during incidents to find every endpoint with a critical service stopped._

  ```bash
  tactical-rmm-cli services down --name Spooler --agent
  ```

### Remote execution
- **`agents bulk-run`**  -  Run a script/command across every agent matching a local-store filter (client/site/os/online).

  _Push a fix or audit to a whole cohort at once._

  ```bash
  tactical-rmm-cli agents bulk-run --command whoami --filter os=windows,online=true
  ```
- **`maintenance set`**  -  Put a filtered cohort of agents into maintenance mode in one command, with a reminder window (re-run with --clear to end it; Tactical RMM has no server-side expiry).

  _Reach for this when silencing monitoring for a planned window across many agents at once; previews by default, mutates only with --execute and a live TRMM_API_KEY._

  ```bash
  tactical-rmm-cli maintenance set --filter client=Acme,site=HQ --until 4h
  ```
- **`actions pending`**  -  Queued agent actions across the fleet grouped by agent and age, so stuck dispatches surface. Live fan-out: requires TRMM_API_KEY (agent list comes from the local store).

  _Run after a bulk dispatch to see which agents haven't returned results._

  ```bash
  tactical-rmm-cli actions pending --agent
  ```

### Monitoring quality
- **`checks flapping`**  -  Checks that repeatedly flipped pass/fail within a window, from local snapshots (`--snapshot` reads each agent's checks live).

  _Catch noisy monitors that erode alert trust._

  ```bash
  tactical-rmm-cli checks flapping --window 24h
  ```
- **`alerts digest`**  -  Grouped alert summary by client/severity/type over a time window.

  _Turn an alert firehose into a shift-handoff summary._

  ```bash
  tactical-rmm-cli alerts digest --since 24h
  ```
- **`coverage`**  -  Agents missing checks (unmonitored endpoints).

  _Find unmonitored endpoints before they fail silently._

  ```bash
  tactical-rmm-cli coverage
  ```
- **`checks worst`**  -  Failing checks ranked by blast radius - how many agents are red on each check. Reads each failing agent's checks live, so it needs `TRMM_API_KEY`; the agent list comes from the local store.

  _Use this to find the single failure hurting the most endpoints before triaging agent-by-agent._

  ```bash
  tactical-rmm-cli checks worst --limit 10 --agent
  ```

## Recipes

### Morning fleet triage

```bash
tactical-rmm-cli triage --limit 25
```

Ranked attention list across offline state, failing checks, reboots, patches.

### CVE exposure sweep

```bash
tactical-rmm-cli software find openssl --select agent_id,name,version
```

Which agents carry a package, narrowed to the fields that matter.

### Patch posture by client

```bash
tactical-rmm-cli patch posture --by client
```

Roll pending Windows updates up to each customer.

### Shift handoff: what changed

```bash
tactical-rmm-cli since 8h
```

New alerts and newly-offline agents since your last shift.

## Usage

Run `tactical-rmm-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `TACTICAL_RMM_CONFIG_DIR`, `TACTICAL_RMM_DATA_DIR`, `TACTICAL_RMM_STATE_DIR`, or `TACTICAL_RMM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `TACTICAL_RMM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export TACTICAL_RMM_HOME=/srv/tactical-rmm
tactical-rmm-cli doctor
```

On Windows (PowerShell):

```powershell
$env:TACTICAL_RMM_HOME = "C:\ProgramData\tactical-rmm"
tactical-rmm-cli doctor
```

Under `TACTICAL_RMM_HOME=/srv/tactical-rmm`, the four dirs resolve to `/srv/tactical-rmm/config`, `/srv/tactical-rmm/data`, `/srv/tactical-rmm/state`, and `/srv/tactical-rmm/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:TACTICAL_RMM_HOME = "C:\srv\tactical-rmm"
tactical-rmm-cli doctor
```

Under `$env:TACTICAL_RMM_HOME = "C:\srv\tactical-rmm"`, the four dirs resolve to `C:\srv\tactical-rmm\config`, `C:\srv\tactical-rmm\data`, `C:\srv\tactical-rmm\state`, and `C:\srv\tactical-rmm\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "tactical-rmm": {
      "command": "tactical-rmm-mcp",
      "env": {
        "TACTICAL_RMM_HOME": "/srv/tactical-rmm"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `TACTICAL_RMM_DATA_DIR` overrides an explicit `--home` for that kind. Use `TACTICAL_RMM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `TACTICAL_RMM_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `tactical-rmm-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `tactical-rmm-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `tactical-rmm-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `TACTICAL_RMM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `TACTICAL_RMM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### accounts

Manage accounts

- **`tactical-rmm-cli accounts accounts`** - GET /accounts/apikeys/
- **`tactical-rmm-cli accounts accounts-apikeys`** - POST /accounts/apikeys/
- **`tactical-rmm-cli accounts accounts-apikeys-2`** - DELETE /accounts/apikeys/{pk}/
- **`tactical-rmm-cli accounts accounts-apikeys-3`** - PUT /accounts/apikeys/{pk}/
- **`tactical-rmm-cli accounts accounts-reset2fa`** - PUT /accounts/reset2fa/
- **`tactical-rmm-cli accounts accounts-resetpw`** - PUT /accounts/resetpw/
- **`tactical-rmm-cli accounts accounts-roles`** - GET /accounts/roles/
- **`tactical-rmm-cli accounts accounts-roles-2`** - POST /accounts/roles/
- **`tactical-rmm-cli accounts accounts-roles-3`** - DELETE /accounts/roles/{pk}/
- **`tactical-rmm-cli accounts accounts-roles-4`** - GET /accounts/roles/{pk}/
- **`tactical-rmm-cli accounts accounts-roles-5`** - PUT /accounts/roles/{pk}/
- **`tactical-rmm-cli accounts accounts-sessions`** - DELETE /accounts/sessions/{pk}/
- **`tactical-rmm-cli accounts accounts-users`** - GET /accounts/users/
- **`tactical-rmm-cli accounts accounts-users-10`** - GET /accounts/users/{pk}/sessions/
- **`tactical-rmm-cli accounts accounts-users-2`** - POST /accounts/users/
- **`tactical-rmm-cli accounts accounts-users-3`** - POST /accounts/users/reset/
- **`tactical-rmm-cli accounts accounts-users-4`** - PUT /accounts/users/reset/
- **`tactical-rmm-cli accounts accounts-users-5`** - POST /accounts/users/reset_totp/
- **`tactical-rmm-cli accounts accounts-users-6`** - PUT /accounts/users/reset_totp/
- **`tactical-rmm-cli accounts accounts-users-7`** - POST /accounts/users/setup_totp/
- **`tactical-rmm-cli accounts accounts-users-8`** - PATCH /accounts/users/ui/
- **`tactical-rmm-cli accounts accounts-users-9`** - DELETE /accounts/users/{pk}/sessions/

### agents

Manage agents

- **`tactical-rmm-cli agents agents`** - GET /agents/
- **`tactical-rmm-cli agents agents-actions`** - GET /agents/actions/bulk/
- **`tactical-rmm-cli agents agents-agentid`** - DELETE /agents/{agent_id}/
- **`tactical-rmm-cli agents agents-agentid-2`** - GET /agents/{agent_id}/
- **`tactical-rmm-cli agents agents-agentid-3`** - PUT /agents/{agent_id}/
- **`tactical-rmm-cli agents agents-bulkrecovery`** - GET /agents/bulkrecovery/
- **`tactical-rmm-cli agents agents-history`** - GET /agents/history/
- **`tactical-rmm-cli agents agents-installer`** - GET /agents/installer/
- **`tactical-rmm-cli agents agents-maintenance`** - GET /agents/maintenance/bulk/
- **`tactical-rmm-cli agents agents-notes`** - GET /agents/notes/
- **`tactical-rmm-cli agents agents-notes-2`** - POST /agents/notes/
- **`tactical-rmm-cli agents agents-notes-3`** - DELETE /agents/notes/{pk}/
- **`tactical-rmm-cli agents agents-notes-4`** - GET /agents/notes/{pk}/
- **`tactical-rmm-cli agents agents-notes-5`** - PUT /agents/notes/{pk}/
- **`tactical-rmm-cli agents agents-scripthistory`** - GET /agents/scripthistory/
- **`tactical-rmm-cli agents agents-update`** - GET /agents/update/
- **`tactical-rmm-cli agents agents-versions`** - GET /agents/versions/

### alerts

Manage alerts

- **`tactical-rmm-cli alerts alerts`** - PATCH /alerts/
- **`tactical-rmm-cli alerts alerts-bulk`** - POST /alerts/bulk/
- **`tactical-rmm-cli alerts alerts-endpoint`** - POST /alerts/
- **`tactical-rmm-cli alerts alerts-pk`** - DELETE /alerts/{pk}/
- **`tactical-rmm-cli alerts alerts-pk-2`** - GET /alerts/{pk}/
- **`tactical-rmm-cli alerts alerts-pk-3`** - PUT /alerts/{pk}/
- **`tactical-rmm-cli alerts alerts-templates`** - GET /alerts/templates/
- **`tactical-rmm-cli alerts alerts-templates-2`** - POST /alerts/templates/
- **`tactical-rmm-cli alerts alerts-templates-3`** - DELETE /alerts/templates/{pk}/
- **`tactical-rmm-cli alerts alerts-templates-4`** - GET /alerts/templates/{pk}/
- **`tactical-rmm-cli alerts alerts-templates-5`** - PUT /alerts/templates/{pk}/
- **`tactical-rmm-cli alerts alerts-templates-6`** - GET /alerts/templates/{pk}/related/

### automation

Manage automation

- **`tactical-rmm-cli automation automation`** - DELETE /automation/patchpolicy/
- **`tactical-rmm-cli automation automation-checks`** - GET /automation/checks/{check}/status/
- **`tactical-rmm-cli automation automation-patchpolicy`** - POST /automation/patchpolicy/
- **`tactical-rmm-cli automation automation-patchpolicy-2`** - PUT /automation/patchpolicy/
- **`tactical-rmm-cli automation automation-patchpolicy-3`** - POST /automation/patchpolicy/reset/
- **`tactical-rmm-cli automation automation-patchpolicy-4`** - DELETE /automation/patchpolicy/{pk}/
- **`tactical-rmm-cli automation automation-patchpolicy-5`** - POST /automation/patchpolicy/{pk}/
- **`tactical-rmm-cli automation automation-patchpolicy-6`** - PUT /automation/patchpolicy/{pk}/
- **`tactical-rmm-cli automation automation-policies`** - GET /automation/policies/
- **`tactical-rmm-cli automation automation-policies-2`** - POST /automation/policies/
- **`tactical-rmm-cli automation automation-policies-3`** - GET /automation/policies/overview/
- **`tactical-rmm-cli automation automation-policies-4`** - DELETE /automation/policies/{pk}/
- **`tactical-rmm-cli automation automation-policies-5`** - GET /automation/policies/{pk}/
- **`tactical-rmm-cli automation automation-policies-6`** - PUT /automation/policies/{pk}/
- **`tactical-rmm-cli automation automation-policies-7`** - GET /automation/policies/{pk}/related/
- **`tactical-rmm-cli automation automation-policies-8`** - GET /automation/policies/{policy}/checks/
- **`tactical-rmm-cli automation automation-policies-9`** - GET /automation/policies/{policy}/tasks/
- **`tactical-rmm-cli automation automation-tasks`** - GET /automation/tasks/{task}/run/
- **`tactical-rmm-cli automation automation-tasks-2`** - POST /automation/tasks/{task}/run/
- **`tactical-rmm-cli automation automation-tasks-3`** - GET /automation/tasks/{task}/status/
- **`tactical-rmm-cli automation automation-tasks-4`** - POST /automation/tasks/{task}/status/

### autotasks

Manage autotasks

- **`tactical-rmm-cli autotasks autotasks`** - GET /autotasks/
- **`tactical-rmm-cli autotasks autotasks-endpoint`** - POST /autotasks/
- **`tactical-rmm-cli autotasks autotasks-pk`** - DELETE /autotasks/{pk}/
- **`tactical-rmm-cli autotasks autotasks-pk-2`** - GET /autotasks/{pk}/
- **`tactical-rmm-cli autotasks autotasks-pk-3`** - PUT /autotasks/{pk}/

### checks

Manage checks

- **`tactical-rmm-cli checks checks`** - GET /checks/
- **`tactical-rmm-cli checks checks-endpoint`** - POST /checks/
- **`tactical-rmm-cli checks checks-pk`** - DELETE /checks/{pk}/
- **`tactical-rmm-cli checks checks-pk-2`** - GET /checks/{pk}/
- **`tactical-rmm-cli checks checks-pk-3`** - PUT /checks/{pk}/

### clients

Manage clients

- **`tactical-rmm-cli clients clients`** - GET /clients/
- **`tactical-rmm-cli clients clients-deployments`** - DELETE /clients/deployments/
- **`tactical-rmm-cli clients clients-deployments-2`** - GET /clients/deployments/
- **`tactical-rmm-cli clients clients-deployments-3`** - POST /clients/deployments/
- **`tactical-rmm-cli clients clients-deployments-4`** - DELETE /clients/deployments/{pk}/
- **`tactical-rmm-cli clients clients-deployments-5`** - GET /clients/deployments/{pk}/
- **`tactical-rmm-cli clients clients-deployments-6`** - POST /clients/deployments/{pk}/
- **`tactical-rmm-cli clients clients-endpoint`** - POST /clients/
- **`tactical-rmm-cli clients clients-pk`** - DELETE /clients/{pk}/
- **`tactical-rmm-cli clients clients-pk-2`** - GET /clients/{pk}/
- **`tactical-rmm-cli clients clients-pk-3`** - PUT /clients/{pk}/
- **`tactical-rmm-cli clients clients-sites`** - GET /clients/sites/
- **`tactical-rmm-cli clients clients-sites-2`** - POST /clients/sites/
- **`tactical-rmm-cli clients clients-sites-3`** - DELETE /clients/sites/{pk}/
- **`tactical-rmm-cli clients clients-sites-4`** - GET /clients/sites/{pk}/
- **`tactical-rmm-cli clients clients-sites-5`** - PUT /clients/sites/{pk}/

### core

Manage core

- **`tactical-rmm-cli core core`** - GET /core/clearcache/
- **`tactical-rmm-cli core core-codesign`** - DELETE /core/codesign/
- **`tactical-rmm-cli core core-codesign-2`** - GET /core/codesign/
- **`tactical-rmm-cli core core-codesign-3`** - PATCH /core/codesign/
- **`tactical-rmm-cli core core-codesign-4`** - POST /core/codesign/
- **`tactical-rmm-cli core core-customfields`** - GET /core/customfields/
- **`tactical-rmm-cli core core-customfields-2`** - PATCH /core/customfields/
- **`tactical-rmm-cli core core-customfields-3`** - POST /core/customfields/
- **`tactical-rmm-cli core core-customfields-4`** - DELETE /core/customfields/{pk}/
- **`tactical-rmm-cli core core-customfields-5`** - GET /core/customfields/{pk}/
- **`tactical-rmm-cli core core-customfields-6`** - PUT /core/customfields/{pk}/
- **`tactical-rmm-cli core core-dashinfo`** - GET /core/dashinfo/
- **`tactical-rmm-cli core core-emailtest`** - GET /core/emailtest/
- **`tactical-rmm-cli core core-keystore`** - GET /core/keystore/
- **`tactical-rmm-cli core core-keystore-2`** - POST /core/keystore/
- **`tactical-rmm-cli core core-keystore-3`** - DELETE /core/keystore/{pk}/
- **`tactical-rmm-cli core core-keystore-4`** - PUT /core/keystore/{pk}/
- **`tactical-rmm-cli core core-openai`** - POST /core/openai/generate/
- **`tactical-rmm-cli core core-schedules`** - GET /core/schedules/
- **`tactical-rmm-cli core core-schedules-2`** - POST /core/schedules/
- **`tactical-rmm-cli core core-schedules-3`** - DELETE /core/schedules/{pk}/
- **`tactical-rmm-cli core core-schedules-4`** - PUT /core/schedules/{pk}/
- **`tactical-rmm-cli core core-servermaintenance`** - GET /core/servermaintenance/
- **`tactical-rmm-cli core core-settings`** - GET /core/settings/
- **`tactical-rmm-cli core core-settings-2`** - PUT /core/settings/
- **`tactical-rmm-cli core core-smstest`** - POST /core/smstest/
- **`tactical-rmm-cli core core-status`** - GET /core/status/
- **`tactical-rmm-cli core core-urlaction`** - GET /core/urlaction/
- **`tactical-rmm-cli core core-urlaction-2`** - POST /core/urlaction/
- **`tactical-rmm-cli core core-urlaction-3`** - PATCH /core/urlaction/run/
- **`tactical-rmm-cli core core-urlaction-4`** - DELETE /core/urlaction/{pk}/
- **`tactical-rmm-cli core core-urlaction-5`** - PUT /core/urlaction/{pk}/
- **`tactical-rmm-cli core core-urlaction-6`** - POST /core/urlaction/run/test/
- **`tactical-rmm-cli core core-v2`** - GET /core/v2/status/
- **`tactical-rmm-cli core core-version`** - GET /core/version/
- **`tactical-rmm-cli core core-webtermperms`** - GET /core/webtermperms/

### logs

Manage logs

- **`tactical-rmm-cli logs logs`** - PATCH /logs/audit/
- **`tactical-rmm-cli logs logs-debug`** - PATCH /logs/debug/
- **`tactical-rmm-cli logs logs-pendingactions`** - DELETE /logs/pendingactions/
- **`tactical-rmm-cli logs logs-pendingactions-2`** - GET /logs/pendingactions/
- **`tactical-rmm-cli logs logs-pendingactions-3`** - DELETE /logs/pendingactions/{pk}/
- **`tactical-rmm-cli logs logs-pendingactions-4`** - GET /logs/pendingactions/{pk}/

### scripts

Manage scripts

- **`tactical-rmm-cli scripts scripts`** - GET /scripts/
- **`tactical-rmm-cli scripts scripts-endpoint`** - POST /scripts/
- **`tactical-rmm-cli scripts scripts-pk`** - DELETE /scripts/{pk}/
- **`tactical-rmm-cli scripts scripts-pk-2`** - GET /scripts/{pk}/
- **`tactical-rmm-cli scripts scripts-pk-3`** - PUT /scripts/{pk}/
- **`tactical-rmm-cli scripts scripts-snippets`** - GET /scripts/snippets/
- **`tactical-rmm-cli scripts scripts-snippets-2`** - POST /scripts/snippets/
- **`tactical-rmm-cli scripts scripts-snippets-3`** - DELETE /scripts/snippets/{pk}/
- **`tactical-rmm-cli scripts scripts-snippets-4`** - GET /scripts/snippets/{pk}/
- **`tactical-rmm-cli scripts scripts-snippets-5`** - PUT /scripts/snippets/{pk}/

### services

Manage services

- **`tactical-rmm-cli services services`** - GET /services/{agent_id}/
- **`tactical-rmm-cli services services-agentid`** - GET /services/{agent_id}/{svcname}/
- **`tactical-rmm-cli services services-agentid-2`** - POST /services/{agent_id}/{svcname}/
- **`tactical-rmm-cli services services-agentid-3`** - PUT /services/{agent_id}/{svcname}/

### software

Manage software

- **`tactical-rmm-cli software software`** - GET /software/
- **`tactical-rmm-cli software software-agentid`** - GET /software/{agent_id}/
- **`tactical-rmm-cli software software-agentid-2`** - POST /software/{agent_id}/
- **`tactical-rmm-cli software software-agentid-3`** - PUT /software/{agent_id}/
- **`tactical-rmm-cli software software-chocos`** - GET /software/chocos/
- **`tactical-rmm-cli software software-endpoint`** - POST /software/
- **`tactical-rmm-cli software software-endpoint-2`** - PUT /software/

### winupdate

Manage winupdate

- **`tactical-rmm-cli winupdate winupdate`** - GET /winupdate/{agent_id}/
- **`tactical-rmm-cli winupdate winupdate-pk`** - PUT /winupdate/{pk}/


### actions


- **`tactical-rmm-cli actions pending`** - Queued agent actions across the fleet grouped by agent and age, so stuck dispatches surface. Live fan-out: requires TRMM_API_KEY (agent list comes from the local store).


### agents


- **`tactical-rmm-cli agents stale`** - Agents whose last check-in exceeds a threshold, with client and site.

- **`tactical-rmm-cli agents bulk-run`** - Run a script/command across every agent matching a local-store filter (client/site/os/online).


### alerts


- **`tactical-rmm-cli alerts digest`** - Grouped alert summary by client/severity/type over a time window.


### checks


- **`tactical-rmm-cli checks flapping`** - Checks that repeatedly flipped pass/fail within a window, from local snapshots (`--snapshot` reads each agent's checks live).

- **`tactical-rmm-cli checks worst`** - Failing checks ranked by blast radius - how many agents are red on each check. Reads each failing agent's checks live, so it needs `TRMM_API_KEY`; the agent list comes from the local store.


### clients


- **`tactical-rmm-cli clients scorecard`** - One posture row per client: agent count, online share, failing checks, pending patches, open alerts.


### coverage


- **`tactical-rmm-cli coverage`** - Agents missing checks (unmonitored endpoints).


### fleet


- **`tactical-rmm-cli fleet health`** - Whole-fleet posture in one command: online/offline/overdue agents, failing checks, pending reboots, outstanding patches, active alerts.


### maintenance


- **`tactical-rmm-cli maintenance set`** - Put a filtered cohort of agents into maintenance mode in one command, with a reminder window (re-run with --clear to end it; Tactical RMM has no server-side expiry).


### patch


- **`tactical-rmm-cli patch posture`** - Per-client/site rollup of pending Windows updates and reboots.


### services


- **`tactical-rmm-cli services down`** - Agents where a named Windows service is stopped, across the whole fleet. Live fan-out: requires TRMM_API_KEY (agent list comes from the local store).


### since


- **`tactical-rmm-cli since`** - What changed across the fleet since a window: new alerts, newly-offline agents.


### software


- **`tactical-rmm-cli software find`** - Which agents have a given software package installed across the fleet.


### triage


- **`tactical-rmm-cli triage`** - Ranked list of agents needing attention, scored across offline state, failing checks, reboots and patches.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`tactical-rmm-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`tactical-rmm-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`tactical-rmm-cli learnings list`** - Inspect taught rows
- **`tactical-rmm-cli learnings forget <query>`** - Undo a teach
- **`tactical-rmm-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`tactical-rmm-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`tactical-rmm-cli teach-pattern`** - Install a query/resource template up front
- **`tactical-rmm-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `TACTICAL_RMM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `tactical-rmm-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
tactical-rmm-cli accounts accounts

# JSON for scripting and agents
tactical-rmm-cli accounts accounts --json
# Filter to specific fields by name
tactical-rmm-cli accounts accounts --json --select <field>[,<field>...]

# Dry run  -  show the request without sending
tactical-rmm-cli accounts accounts --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
tactical-rmm-cli accounts accounts --agent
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
tactical-rmm-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `tactical-rmm-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/tactical-rmm-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\tactical-rmm-cli\config.toml` on Windows; `--home`, `TACTICAL_RMM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `TACTICAL_RMM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `TACTICAL_RMM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `TRMM_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `tactical-rmm-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `tactical-rmm-cli doctor` to check credentials
- Verify the environment variable is set: `echo $TRMM_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized**  -  Set TRMM_API_KEY to a valid key and confirm the X-API-KEY header is sent.
- **Connection refused / DNS error**  -  Point at your API host (api.<domain>), not the web UI host; the API is a separate subdomain.
- **Empty results from a fleet command**  -  Run 'tactical-rmm-cli sync' first; cross-entity commands read the local store.
