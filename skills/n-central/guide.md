# N Central CLI

N-able N-central RMM REST API  -  manage devices, customers, sites, org units, active issues, custom properties, scheduled tasks, and maintenance windows across an MSP's N-central instance.

Created by [@dstevens](https://github.com/dstevens) (Damien Stevens).
Contributors: [@DamienStevens](https://github.com/DamienStevens) (Damien Stevens).

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `n-central-cli` and `n-central-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/n-central-v0.1.12/skills/n-central/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/n-central-v0.1.12/skills/n-central/install.ps1 | iex
   ```
3. Verify: `n-central-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=n-central). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/n-central --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/n-central --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `n-central-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the n-central skill from https://github.com/Servosity/msp-skills/tree/main/skills/n-central. The skill defines how its required CLI (`n-central-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=n-central).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `NCENTRAL_JWT` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the five platform binaries the builder downloads - macOS (`darwin-arm64`, `darwin-amd64`), Linux (`linux-arm64`, `linux-amd64`) and Windows (`windows-amd64`). Windows on ARM is released as a standalone binary but is not bundled, so use the manual config below there.

> **Claude Desktop bundle:** the `.mcpb` launches on macOS (Intel and Apple Silicon), Windows x64 and Linux x64. Every tool shells out to the companion `n-central-cli`. Releases cut from 2026-09-18 on ship that CLI inside the bundle; older bundles contain only the MCP server, so if yours lacks the companion, run the installer above first (or set `N_CENTRAL_CLI_PATH` to an existing binary). Details: [#331](https://github.com/Servosity/msp-skills/issues/331).

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/n-central-v0.1.12/skills/n-central/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/n-central-v0.1.12/skills/n-central/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`%APPDATA%\Claude\claude_desktop_config.json` on Windows, `~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "n-central": {
      "command": "n-central-mcp",
      "env": {
        "NCENTRAL_JWT": "<your-key>"
      }
    }
  }
}
```

</details>

## Quick Start

### 1. Install

See [Install](#install) above.

### 2. Set Up Credentials

Get your access token from your API provider's developer portal, then store it:

```bash
n-central-cli auth set-token YOUR_TOKEN_HERE
```

Or set it via environment variable:

```bash
export NCENTRAL_JWT="your-token-here"
```

### 3. Verify Setup

```bash
n-central-cli doctor
```

This checks your configuration and credentials.

### 4. Try Your First Command

```bash
n-central-cli access-groups <id>
```

## Usage

Run `n-central-cli --help` for the full command reference and flag list.

## Commands

### access-groups

Access groups (device-type and org-unit-type).

- **`n-central-cli access-groups <accessGroupId>`** - Retrieve detailed information for an access group by ID.

### customers

Customers (client organizations) in N-central.

- **`n-central-cli customers get`** - Retrieve a single customer by ID.
- **`n-central-cli customers list`** - List all customers across the instance.
- **`n-central-cli customers registration-token`** - Retrieve the agent registration token for a customer (used to enroll new devices).

### device-filters

Saved device filters (reusable as filterId on device list calls).

- **`n-central-cli device-filters`** - List saved device filters for the API user.

### devices

Devices monitored by N-central (workstations, servers, network devices, probes).

- **`n-central-cli devices assets`** - Retrieve hardware/software asset inventory for a device.
- **`n-central-cli devices get`** - Retrieve a single device by ID.
- **`n-central-cli devices list`** - List all devices visible to the API user, across the org tree.
- **`n-central-cli devices maintenance`** - List patch maintenance windows configured for a device.
- **`n-central-cli devices properties`** - List custom property values for a device (the backbone of MSP automation/documentation).
- **`n-central-cli devices status`** - Retrieve the service-monitoring status (active issues / health) for a device.
- **`n-central-cli devices tasks`** - List scheduled/automation tasks targeting this device.

### org-units

Organization units  -  the unified tree of service orgs, customers, and sites.

- **`n-central-cli org-units access-groups`** - List access groups for an org unit.
- **`n-central-cli org-units active-issues`** - Fetch active monitoring issues for an org unit (the daily NOC triage feed).
- **`n-central-cli org-units children`** - List the direct children of an org unit.
- **`n-central-cli org-units devices`** - List devices scoped to a specific org unit.
- **`n-central-cli org-units get`** - Retrieve a single org unit by ID.
- **`n-central-cli org-units job-statuses`** - Fetch job statuses for an org unit.
- **`n-central-cli org-units list`** - List all organization units (SO, customer, and site nodes).
- **`n-central-cli org-units registration-token`** - Retrieve the agent registration token for an org unit.
- **`n-central-cli org-units user-roles`** - List user roles defined for an org unit.

### scheduled-tasks

Scheduled tasks  -  run scripts/automation policies on devices and track them.

- **`n-central-cli scheduled-tasks get`** - Retrieve general information for a scheduled task.
- **`n-central-cli scheduled-tasks run`** - Create a direct-support scheduled task (run an Automation Policy, Script, or MacScript on a device).
- **`n-central-cli scheduled-tasks status`** - Retrieve aggregated status for a scheduled task.

### server

Server info and health.

- **`n-central-cli server health`** - Return the start and current time of the server (lightweight reachability check).
- **`n-central-cli server info`** - Return version information for the N-central API service and systems.

### service-orgs

Service Organizations  -  the top level of the N-central org tree.

- **`n-central-cli service-orgs customers`** - List all customers under a service organization.
- **`n-central-cli service-orgs get`** - Retrieve a single service organization by ID.
- **`n-central-cli service-orgs list`** - List all service organizations.

### sites

Sites  -  the leaf org-unit level under customers.

- **`n-central-cli sites get`** - Retrieve a single site by ID.
- **`n-central-cli sites list`** - List all sites across the instance.

### users

N-central users.

- **`n-central-cli users`** - List N-central users.


## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
n-central-cli access-groups <id>

# JSON for scripting and agents
n-central-cli access-groups <id> --json

# Filter to specific fields
n-central-cli access-groups <id> --json --select id,name,status

# Dry run  -  show the request without sending
n-central-cli access-groups <id> --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
n-central-cli access-groups <id> --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Confirmable** - `--yes` for explicit confirmation of destructive actions
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
n-central-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Config file: `~/.config/n-central-cli/config.toml`

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `NCENTRAL_JWT` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `n-central-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

### Keeping credentials off disk (optional)

By default the connector caches the token it mints in the config file so the next
command does not have to mint another one. Set `N_CENTRAL_NO_CONFIG_WRITE=1` to turn that
off: nothing is written, and each run mints a fresh token instead. Use it when
your secrets live in Keychain, Windows Credential Manager, or any launcher that
injects them as environment variables at process start, and you do not want a
plaintext copy on disk.

It gates only credential writes. It does not change any other write the CLI makes
(the local SQLite store, the response cache, receipts), and it does not erase a
config file that already exists: an existing file is still read, just never
updated. Remove the file yourself, or run `auth logout`, if you want it gone.

| What changes | With `N_CENTRAL_NO_CONFIG_WRITE=1` |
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
- Run `n-central-cli doctor` to check credentials
- Verify the environment variable is set: `echo $NCENTRAL_JWT`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
