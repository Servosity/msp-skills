# NinjaOne CLI

**Every NinjaOne report, plus a local store that answers fleet-wide questions no single API call can: patch compliance, backup gaps, AV blast-radius, health, drift.**

Existing NinjaOne tools are 1:1 API mirrors or Python libraries you script yourself. This CLI syncs your whole estate into local SQLite, then answers the questions MSPs actually ask across clients with offline FTS, analytics rollups, --json/--select/--csv, and typed exit codes. Commands like patch-compliance, backup-coverage, av-sweep, fleet-health, and drift are cross-fleet joins the API never returns in one call, and every command is agent-native through the MCP Cobra-tree mirror.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `ninjaone-cli` and `ninjaone-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/ninjaone-v0.1.27/skills/ninjaone/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/ninjaone-v0.1.27/skills/ninjaone/install.ps1 | iex
   ```
3. Verify: `ninjaone-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=ninjaone). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/ninjaone --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/ninjaone --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `ninjaone-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the ninjaone skill from https://github.com/Servosity/msp-skills/tree/main/skills/ninjaone. The skill defines how its required CLI (`ninjaone-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=ninjaone).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `NINJAONE_CLIENT_ID` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the five platform binaries the builder downloads - macOS (`darwin-arm64`, `darwin-amd64`), Linux (`linux-arm64`, `linux-amd64`) and Windows (`windows-amd64`). Windows on ARM is released as a standalone binary but is not bundled, so use the manual config below there.

> **Claude Desktop bundle:** the `.mcpb` launches on macOS (Intel and Apple Silicon), Windows x64 and Linux x64. Every tool shells out to the companion `ninjaone-cli`. Releases cut from 2026-09-18 on ship that CLI inside the bundle; older bundles contain only the MCP server, so if yours lacks the companion, run the installer above first (or set `NINJAONE_CLI_PATH` to an existing binary). Details: [#331](https://github.com/Servosity/msp-skills/issues/331).

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/ninjaone-v0.1.27/skills/ninjaone/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/ninjaone-v0.1.27/skills/ninjaone/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`%APPDATA%\Claude\claude_desktop_config.json` on Windows, `~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "ninjaone": {
      "command": "ninjaone-mcp",
      "env": {
        "NINJAONE_CLIENT_ID": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`ninjaone-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `NINJAONE_MCP_HTTP_TOKEN` is set, and every request must send `Authorization: Bearer <token>`. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`.

```bash
export NINJAONE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
ninjaone-mcp --transport http
```

Set `NINJAONE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

NinjaOne uses OAuth2 client-credentials. Create an API app under Administration > Apps > API, then set NINJAONE_CLIENT_ID and NINJAONE_CLIENT_SECRET. The default base URL is https://app.ninjarmm.com; for non-US tenants set NINJAONE_BASE_URL (e.g. https://eu.ninjarmm.com) and NINJAONE_TOKEN_URL (e.g. https://eu.ninjarmm.com/ws/oauth/token). Run 'ninjaone-cli doctor' to confirm auth and reachability.

## Quick Start

```bash
# confirm OAuth credentials, instance/region, and API reachability first
ninjaone-cli doctor

# pull devices, orgs, patches, software, AV, and backup reports into the local store
ninjaone-cli sync

# per-org compliance rollup from the synced data
ninjaone-cli patch-compliance --min-pct 95

# find unprotected devices across the fleet
ninjaone-cli backup-coverage --agent

# offline full-text search across synced devices and software
ninjaone-cli search 'finance-srv'

```

## Unique Features

### Cross-fleet rollups (local store only)
- **`patch-compliance`**  -  One row per organization showing percent OS-patched, percent software-patched, failed counts, and the worst-offender device across your whole fleet.

  _Reach for this when an agent or tech needs the single 'who is non-compliant' answer across many clients instead of pivoting two reports by hand._

  ```bash
  ninjaone-cli patch-compliance --min-pct 95 --agent
  ```
- **`backup-coverage`**  -  Lists every device with no backup usage (or zero bytes / stale job), grouped by organization, so unprotected endpoints surface immediately.

  _The fastest DR-oversight answer: which managed endpoints are silently unprotected right now._

  ```bash
  ninjaone-cli backup-coverage --agent --select deviceName,org,reason
  ```
- **`software-audit`**  -  For each software title, reports its install count across the fleet, the number of distinct versions and the version list; flags titles fragmented across many versions.

  _Find license sprawl and update lag (the same app at 14 versions) in one query instead of scrolling per-device inventories._

  ```bash
  ninjaone-cli software-audit --min-versions 3 --json
  ```
- **`low-disk`**  -  Lists every synced volume under a free-space floor (percent or GiB), worst first, with device and organization, so disk-full patch and backup failures are caught before they happen.

  _Full disks are a top cause of failed patches and backups; this is the weekly sweep that finds them across every client at once._

  ```bash
  ninjaone-cli low-disk --min-free-pct 10 --agent
  ```
- **`bitlocker-gaps`**  -  Lists every synced volume whose BitLocker protection is not PROTECTED (unprotected, pending, unknown or not reported), grouped by organization, for encryption audits and cyber-insurance questionnaires.

  _Insurers and auditors ask whether every laptop is encrypted; this answers it per client from one sync._

  ```bash
  ninjaone-cli bitlocker-gaps --org 2 --agent
  ```

### Risk and exposure scoring
- **`fleet-health`**  -  A transparent 0-100 score per organization from patch, backup, AV, and stale-device signals, with the contributing deductions itemized.

  _One artifact for a quarterly business review: an agent can read the itemized deductions and explain why a client is trending down._

  ```bash
  ninjaone-cli fleet-health --org 42 --agent
  ```
- **`av-sweep`**  -  Given a threat name or a stale-definition window, lists every device fleet-wide carrying it, grouped by organization and location.

  _Turns one threat detection into a blast-radius answer during triage without walking the API device by device._

  ```bash
  ninjaone-cli av-sweep --definition-stale-days 7 --agent
  ```
- **`stale-devices`**  -  Lists devices whose last contact exceeds a threshold, with days-since and owning organization and location.

  _Surfaces endpoints that quietly stopped checking in, which are invisible in per-org device lists._

  ```bash
  ninjaone-cli stale-devices --days 14 --csv
  ```
- **`os-eol`**  -  Lists devices running end-of-life operating systems, grouped by organization, against a curated EOL reference table.

  _A security-and-compliance answer for QBRs: which clients are running OS versions past their support date._

  ```bash
  ninjaone-cli os-eol --agent
  ```

### Time-series (local snapshots)
- **`drift`**  -  Diffs the current sync against the previous stored snapshot to show which organizations got better or worse on patch, backup, or stale metrics.

  _The only way to answer 'which clients are drifting' without rebuilding a spreadsheet from scratch each week._

  ```bash
  ninjaone-cli drift --metric patch --agent
  ```

## Recipes

### Monday patch-compliance review

```bash
ninjaone-cli sync && ninjaone-cli patch-compliance --min-pct 95 --agent
```

Sync the fleet, then get a per-org compliance table ready to pipe into a report or an agent.

### Find unprotected endpoints for a DR audit

```bash
ninjaone-cli backup-coverage --agent --select deviceName,org,reason
```

List every device with no/stale backup, narrowing the agent-shaped output to the fields that matter.

### AV threat blast-radius during triage

```bash
ninjaone-cli av-sweep --threat 'Trojan.Generic' --json
```

Find every device fleet-wide carrying a named threat, grouped by org and location.

### QBR health snapshot for one client

```bash
ninjaone-cli fleet-health --org 42 --agent
```

Get an itemized 0-100 health score an agent can narrate in a quarterly review.

### Narrow a verbose report for an agent

```bash
ninjaone-cli queries get-device-health-report --agent --select results.deviceId,results.healthStatus
```

Use --select with dotted paths to keep only the fields you need from a large nested report.

## Usage

Run `ninjaone-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NINJAONE_CONFIG_DIR`, `NINJAONE_DATA_DIR`, `NINJAONE_STATE_DIR`, or `NINJAONE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NINJAONE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NINJAONE_HOME=/srv/ninjaone
ninjaone-cli doctor
```

On Windows (PowerShell):

```powershell
$env:NINJAONE_HOME = "C:\ProgramData\ninjaone"
ninjaone-cli doctor
```

Under `NINJAONE_HOME=/srv/ninjaone`, the four dirs resolve to `/srv/ninjaone/config`, `/srv/ninjaone/data`, `/srv/ninjaone/state`, and `/srv/ninjaone/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NINJAONE_HOME = "C:\srv\ninjaone"
ninjaone-cli doctor
```

Under `$env:NINJAONE_HOME = "C:\srv\ninjaone"`, the four dirs resolve to `C:\srv\ninjaone\config`, `C:\srv\ninjaone\data`, `C:\srv\ninjaone\state`, and `C:\srv\ninjaone\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "ninjaone": {
      "command": "ninjaone-mcp",
      "env": {
        "NINJAONE_HOME": "/srv/ninjaone"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NINJAONE_DATA_DIR` overrides an explicit `--home` for that kind. Use `NINJAONE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NINJAONE_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `ninjaone-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `ninjaone-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `ninjaone-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `NINJAONE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NINJAONE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### activities

Manage activities

- **`ninjaone-cli activities`** - Returns activity log in reverse chronological order

### alert

Manage alert

- **`ninjaone-cli alert <uid>`** - Resets alert/condition by UID

### alerts

Manage alerts

- **`ninjaone-cli alerts`** - Returns list of active alerts/triggered conditions

### attachments

Manage attachments

- **`ninjaone-cli attachments`** - Upload temporary attachments

### automation

Manage automation

- **`ninjaone-cli automation`** - Returns list of all available automation scripts

### backup

Backup

- **`ninjaone-cli backup get-integrity-check-jobs`** - Returns a list of integrity check jobs.
- **`ninjaone-cli backup get-jobs`** - Returns list of backup jobs
- **`ninjaone-cli backup submit-integrity-check-job`** - Creates an integrity check job

### checklist

Manage checklist

- **`ninjaone-cli checklist archive-template`** - Archive a checklist template by id
- **`ninjaone-cli checklist create-templates`** - Creates multiple checklist templates
- **`ninjaone-cli checklist delete-template`** - Delete a checklist template by id
- **`ninjaone-cli checklist delete-templates`** - Deletes checklist templates by id
- **`ninjaone-cli checklist get-templates`** - List checklists templates with given criteria
- **`ninjaone-cli checklist restore-template`** - Restore a checklist template by id
- **`ninjaone-cli checklist update-templates`** - Updates multiple checklist templates

### contact

Manage contact

- **`ninjaone-cli contact delete`** - Delete a contact by their ID
- **`ninjaone-cli contact get-by-id`** - Get a contact by their ID
- **`ninjaone-cli contact update`** - Update a contact by their ID

### contacts

Manage contacts

- **`ninjaone-cli contacts create`** - Create a new contact
- **`ninjaone-cli contacts get`** - Get all contacts

### custom-fields

Custom Fields

- **`ninjaone-cli custom-fields <entityId>`** - Get custom field signed urls

### device

Devices

- **`ninjaone-cli device get`** - Returns device details
- **`ninjaone-cli device update`** - Change device friendly name, user data, etc.

### device-custom-fields

Manage device custom fields

- **`ninjaone-cli device-custom-fields`** - Returns list of all custom fields

### devices

Devices

- **`ninjaone-cli devices get`** - Returns list of devices (basic node information)
- **`ninjaone-cli devices node-approval-operation`** - Approve or reject devices that are waiting for approval
- **`ninjaone-cli devices search`** - Returns list of entities matching search term

### devices-detailed

Manage devices detailed

- **`ninjaone-cli devices-detailed`** - Returns list of devices with additional information

### document-templates

Document Templates

- **`ninjaone-cli document-templates archive`** - Archives multiple document template by ids
- **`ninjaone-cli document-templates create`** - Create document template
- **`ninjaone-cli document-templates delete`** - Deletes a document template by id
- **`ninjaone-cli document-templates get`** - Get document template
- **`ninjaone-cli document-templates get-with-attributes`** - List document templates with fields
- **`ninjaone-cli document-templates restore`** - Restores a document template by id
- **`ninjaone-cli document-templates update`** - Updates a document template by id

### group

Groups/Search


### groups

Groups/Search

- **`ninjaone-cli groups`** - List groups (saved searches)

### itam

Manage itam

- **`ninjaone-cli itam create-unmanaged-device-public-api`** - Create an Unmanaged Device with the provided details
- **`ninjaone-cli itam delete-unmanaged-device-public-api`** - Delete an Unmanaged Device with the provided id
- **`ninjaone-cli itam update-unmanaged-device-public-api`** - Update an Unmanaged Device with the provided details

### knowledgebase

Manage knowledgebase

- **`ninjaone-cli knowledgebase archive-knowledge-base-articles`** - Archive knowledge base articles
- **`ninjaone-cli knowledgebase archive-knowledge-base-folders`** - Archive knowledge base folders
- **`ninjaone-cli knowledgebase create-knowledge-base-articles`** - Create knowledge base articles
- **`ninjaone-cli knowledgebase delete-knowledge-base-articles`** - Delete knowledge base articles
- **`ninjaone-cli knowledgebase delete-knowledge-base-folders`** - Delete knowledge base folders
- **`ninjaone-cli knowledgebase download-knowledge-base-article`** - Download knowledge base article
- **`ninjaone-cli knowledgebase get-client-knowledge-base-articles`** - Lists organization knowledge base articles
- **`ninjaone-cli knowledgebase get-global-knowledge-base-articles`** - Lists global knowledge base articles
- **`ninjaone-cli knowledgebase get-knowledge-base-article-signed-urls`** - Get knowledge base article signed urls
- **`ninjaone-cli knowledgebase get-knowledge-base-folder-content`** - Returns knowledge base folder and its content
- **`ninjaone-cli knowledgebase get-knowledge-base-folder-path-content`** - Returns knowledge base folder and its content
- **`ninjaone-cli knowledgebase move`** - Move knowledge base folders and documents to another knowledge base folder
- **`ninjaone-cli knowledgebase restore-knowledge-base-articles`** - Restore archived knowledge base articles
- **`ninjaone-cli knowledgebase restore-knowledge-base-folders`** - Restore archived knowledge base folders
- **`ninjaone-cli knowledgebase update-knowledge-base-articles`** - Update knowledge base articles
- **`ninjaone-cli knowledgebase upload-knowledge-base-articles`** - Upload knowledge base articles

### locations

Location

- **`ninjaone-cli locations`** - Returns flat list of all locations for all organizations

### ninjaone-public-jobs

Manage ninjaone public jobs

- **`ninjaone-cli ninjaone-public-jobs`** - Returns list of running jobs

### notification-channels

Manage notification channels

- **`ninjaone-cli notification-channels get`** - Returns list of notification channels
- **`ninjaone-cli notification-channels get-enabled`** - Returns list of enabled notification channels

### organization

Organizations

- **`ninjaone-cli organization archive-checklists`** - Archive multiple organization checklists
- **`ninjaone-cli organization archive-client-document`** - Archives an organization document by id
- **`ninjaone-cli organization archive-multi-page-client-documents`** - Archives multiple organization documents by id
- **`ninjaone-cli organization create-checklists`** - Creates multiple organization checklists
- **`ninjaone-cli organization create-documents`** - Creates organization documents and returns the documents created
- **`ninjaone-cli organization delete-client-checklist`** - Deletes an organization checklist by id
- **`ninjaone-cli organization delete-client-checklists`** - Deletes organization checklists by id
- **`ninjaone-cli organization delete-client-document`** - Deletes an archived organization document by id
- **`ninjaone-cli organization get`** - Returns organization details (policy mappings, locations)
- **`ninjaone-cli organization get-client-checklist`** - Get a client checklist by id
- **`ninjaone-cli organization get-client-checklist-signed-urls`** - Get organization checklist signed urls
- **`ninjaone-cli organization get-client-checklists`** - List client checklists with given criteria
- **`ninjaone-cli organization get-client-document-signed-urls`** - Get organization document signed urls
- **`ninjaone-cli organization get-client-documents-with-attribute-values`** - List all organization documents with field values
- **`ninjaone-cli organization get-installer`** - Generates and returns URL for installer with specified settings
- **`ninjaone-cli organization promote-client-checklists`** - Promote organization checklists by id
- **`ninjaone-cli organization promote-client-checklists-1`** - Promote organization checklists by id
- **`ninjaone-cli organization restore-checklists`** - Restore multiple organization checklists
- **`ninjaone-cli organization restore-client-document`** - Restores an organization document by id
- **`ninjaone-cli organization restore-multi-page-client-documents`** - Restore multiple multi page organization documents
- **`ninjaone-cli organization update`** - Change organization name, description and policy mappings
- **`ninjaone-cli organization update-checklists`** - Updates multiple organization checklists
- **`ninjaone-cli organization update-documents`** - Updates organization documents and returns the documents updated

### organizations

Organizations

- **`ninjaone-cli organizations create`** - Creates new organization with optional list of locations and policy mappings.
Template organization ID can be specified to copy various settings
- **`ninjaone-cli organizations get`** - Returns list of organizations (Brief mode)

### organizations-detailed

Manage organizations detailed

- **`ninjaone-cli organizations-detailed`** - Returns list of organizations with locations and policy mappings

### policies

Manage policies

- **`ninjaone-cli policies create-policy`** - Creates new policy using (New Root, Child, Copy)
- **`ninjaone-cli policies get`** - Returns list of policies

### queries

Queries

- **`ninjaone-cli queries get-antivirus-status-report`** - Returns list of statues of antivirus software installed on devices
- **`ninjaone-cli queries get-antivirus-threats`** - Returns list of antivirus threats
- **`ninjaone-cli queries get-computer-systems`** - Returns computer systems information for devices
- **`ninjaone-cli queries get-custom-fields-detailed-report`** - Returns Custom Fields report with additional information about each field
- **`ninjaone-cli queries get-custom-fields-report`** - Returns Custom Fields report
- **`ninjaone-cli queries get-device-health-report`** - Returns list of device health summary records
- **`ninjaone-cli queries get-device-usage`** - Returns the backup usage by device
- **`ninjaone-cli queries get-disk-drives`** - Returns list of physical disks
- **`ninjaone-cli queries get-installed-ospatches`** - Returns patch installation history records (successful and failed)
- **`ninjaone-cli queries get-installed-software-patches`** - Returns 3rd party software patch installation history records (successful and failed)
- **`ninjaone-cli queries get-last-logged-on-users-report`** - Returns usernames and logon times
- **`ninjaone-cli queries get-network-interfaces`** - Returns list of Network Interfaces for each device
- **`ninjaone-cli queries get-operating-systems`** - Returns operating systems' for devices
- **`ninjaone-cli queries get-pending-failed-rejected-ospatches`** - Returns list of OS patches for which there were no installation attempts
- **`ninjaone-cli queries get-pending-failed-rejected-software-patches`** - Returns list of 3rd party Software patches for which there were no installation attempts
- **`ninjaone-cli queries get-policy-overrides-1`** - Returns list of overridden policy sections for each device
- **`ninjaone-cli queries get-processors`** - Returns list of processors
- **`ninjaone-cli queries get-raidcontroller-report`** - Returns list of RAID controllers
- **`ninjaone-cli queries get-raiddrive-report`** - Returns list of drives connected to RAID controllers
- **`ninjaone-cli queries get-scoped-custom-fields-detailed-report`** - Returns report for Custom Fields defined at different scopes (device, location, organization) with additional information about each field
- **`ninjaone-cli queries get-scoped-custom-fields-report`** - Returns report for Custom Fields defined at different scopes (device, location, organization)
- **`ninjaone-cli queries get-software`** - Returns list software installed on devices
- **`ninjaone-cli queries get-volumes`** - Returns list of disk volumes
- **`ninjaone-cli queries get-windows-services-report`** - Returns list of Windows Services and their statuses

### related-items

Related Items

- **`ninjaone-cli related-items create`** - Relate an attachment to an entity
- **`ninjaone-cli related-items create-for-entity`** - Create a relation between two entities
- **`ninjaone-cli related-items create-for-entity-1`** - Create multiple relations between two entities
- **`ninjaone-cli related-items create-secure-for-entity`** - Create a relation to a secure value
- **`ninjaone-cli related-items delete`** - Deletes related item
- **`ninjaone-cli related-items delete-relateditems`** - Deletes related items associated with an entity
- **`ninjaone-cli related-items get-all`** - List all related items
- **`ninjaone-cli related-items get-attachments-signed-urls`** - Get related item attachments signed urls for an entity
- **`ninjaone-cli related-items get-for-host-entity`** - List related items for a specific host entity filterable by scope
- **`ninjaone-cli related-items get-with-entity`** - List related items for a specific related entity
- **`ninjaone-cli related-items get-with-entity-type`** - List related entities for a related entity type
- **`ninjaone-cli related-items get-with-host-entity-type`** - List relations and references for a host entity type

### roles

Manage roles

- **`ninjaone-cli roles`** - Returns list of device roles

### software-products

Manage software products

- **`ninjaone-cli software-products`** - Returns available software products (3rd party patching)

### tab

Manage tab

- **`ninjaone-cli tab create-custom-public-api`** - Create a Custom Tab with the provided details
- **`ninjaone-cli tab delete-unmanaged-device-public-api-1`** - Delete a Custom Tab
- **`ninjaone-cli tab get-custom-public-api`** - Gets a custom tab. NOTE: This will _not_ fetch tab extensions. You must use the GET tab/{tabId}/role/{roleId} for that
- **`ninjaone-cli tab get-summary-for-end-user`** - Retrieve all of the custom tabs available to end user views
- **`ninjaone-cli tab get-summary-for-organization`** - Retrieve all of the custom tabs available to organizations and locations
- **`ninjaone-cli tab get-summary-for-role`** - Retrieve all of the custom tabs that would appear for the given role
- **`ninjaone-cli tab rename-custom-public-api`** - Renames a Custom Tab
- **`ninjaone-cli tab update-custom-display`** - Using this API it is possible to configure tabs to be hidden for roles and their children
- **`ninjaone-cli tab update-custom-public-api`** - Update a Custom Tab. This API can be used to either update existing tabs, or create tab 'role extensions' for existing tabs
- **`ninjaone-cli tab update-end-user-custom-order`** - Update the order of custom tabs for end-user tabs. NOTE: All tabs defined for end-users must be specified in the payload
- **`ninjaone-cli tab update-organization-custom-order`** - Update the order of custom tabs for organizations and locations. NOTE: All tabs defined for organizations must be specified in the payload
- **`ninjaone-cli tab update-role-custom-order`** - Update the order of custom tabs for a specific role. NOTE: Only tabs created on this role can be ordered. All tabs defined on the role must be specified in the payload

### tag

Manage tag

- **`ninjaone-cli tag batch-update`** - Update tags for the supplied assetIds. Tags will be added and removed as specified
- **`ninjaone-cli tag create`** - Create an Asset Tag with the provided name and description
- **`ninjaone-cli tag delete`** - Delete Asset Tags having the provided ids
- **`ninjaone-cli tag delete-tagid`** - Delete the Asset Tag with the provided id
- **`ninjaone-cli tag get`** - Get a list of created Asset Tags
- **`ninjaone-cli tag merge`** - Merges tags. Can merge into an existing or new tag depending on the input parameters
- **`ninjaone-cli tag set-for-asset`** - Set the tags for an asset to exactly the supplied values
- **`ninjaone-cli tag update`** - Update an Asset Tag with the provided metadata

### tasks

Manage tasks

- **`ninjaone-cli tasks`** - Returns list of registered scheduled tasks

### ticketing

ticketing

- **`ninjaone-cli ticketing create`** - Create a new ticket, does not accept files
- **`ninjaone-cli ticketing create-comment`** - Add a new comment to a ticket, allows files
- **`ninjaone-cli ticketing get-all-statuses`** - Get list of ticket status
- **`ninjaone-cli ticketing get-all-user-and-contacts`** - Returns list of users (contacts, end-user, technician)
- **`ninjaone-cli ticketing get-boards`** - Returns list of ticketing boards
- **`ninjaone-cli ticketing get-contacts-1`** - Returns list of contacts
- **`ninjaone-cli ticketing get-ticket-attributes`** - Returns list of the ticket attributes
- **`ninjaone-cli ticketing get-ticket-by-id`** - Returns a ticket
- **`ninjaone-cli ticketing get-ticket-form-by-id`** - Returns a ticket form with fields
- **`ninjaone-cli ticketing get-ticket-forms`** - Returns list of ticket forms with their fields
- **`ninjaone-cli ticketing get-ticket-log-entries-by-ticket-id`** - Returns list of the ticket log entries for a ticket
- **`ninjaone-cli ticketing get-tickets-by-board`** - Run a board. Returns list of tickets matching the board condition and filters. Allows pagination
- **`ninjaone-cli ticketing update`** - Change ticket fields. Does not accept comments

### user

Users

- **`ninjaone-cli user add-role-members`** - Add members to user role
- **`ninjaone-cli user create-end`** - Create an end user
- **`ninjaone-cli user create-technician`** - Create a new technician
- **`ninjaone-cli user delete-end`** - Delete an end user
- **`ninjaone-cli user delete-technician`** - Delete a technician by their ID
- **`ninjaone-cli user get-end`** - Get details for a specific end user identifier
- **`ninjaone-cli user get-end-1`** - Get all end users
- **`ninjaone-cli user get-node-custom-fields-3`** - Returns list of end user custom fields
- **`ninjaone-cli user get-roles`** - Get list of user roles
- **`ninjaone-cli user get-technician`** - Get details for a specific technician identifier
- **`ninjaone-cli user get-technicians`** - Get all technicians
- **`ninjaone-cli user patch-end`** - Update a specific end user by their ID
- **`ninjaone-cli user remove-role-members`** - Remove users from user role
- **`ninjaone-cli user update-node-attribute-values-3`** - Update end user custom field values
- **`ninjaone-cli user update-technician`** - Update technician by their ID

### users

Users

- **`ninjaone-cli users`** - Returns list of users

### vulnerability

Manage vulnerability

- **`ninjaone-cli vulnerability fetch-all-scan-groups`** - Fetches all Scan Groups.
- **`ninjaone-cli vulnerability fetch-scan-group-by-id`** - Fetches a single Scan Group by ID.
- **`ninjaone-cli vulnerability update-scan-group`** - Upload CSV to an existing scan group. The uploaded CSV must contain the columns defined in the 
scan group which map to the Ninja machine identifier (hostname, IP address, or MAC address) and the CVE ID.

### webhook

Webhook Endpoints

- **`ninjaone-cli webhook configure`** - Creates or updates Webhook configuration for current application/client
- **`ninjaone-cli webhook disable`** - Disables Webhook configuration for current application/client


### av-sweep


- **`ninjaone-cli av-sweep`** - Given a threat name or a stale-definition window, lists every device fleet-wide carrying it, grouped by organization and location.


### backup-coverage


- **`ninjaone-cli backup-coverage`** - Lists every device with no backup usage (or zero bytes / stale job), grouped by organization, so unprotected endpoints surface immediately.


### bitlocker-gaps


- **`ninjaone-cli bitlocker-gaps`** - Lists every synced volume whose BitLocker protection is not PROTECTED (unprotected, pending, unknown or not reported), grouped by organization, for encryption audits and cyber-insurance questionnaires.


### drift


- **`ninjaone-cli drift`** - Diffs the current sync against the previous stored snapshot to show which organizations got better or worse on patch, backup, or stale metrics.


### fleet-health


- **`ninjaone-cli fleet-health`** - A transparent 0-100 score per organization from patch, backup, AV, and stale-device signals, with the contributing deductions itemized.


### low-disk


- **`ninjaone-cli low-disk`** - Lists every synced volume under a free-space floor (percent or GiB), worst first, with device and organization, so disk-full patch and backup failures are caught before they happen.


### os-eol


- **`ninjaone-cli os-eol`** - Lists devices running end-of-life operating systems, grouped by organization, against a curated EOL reference table.


### patch-compliance


- **`ninjaone-cli patch-compliance`** - One row per organization showing percent OS-patched, percent software-patched, failed counts, and the worst-offender device across your whole fleet.


### software-audit


- **`ninjaone-cli software-audit`** - For each software title, reports its install count across the fleet, the number of distinct versions and the version list; flags titles fragmented across many versions.


### stale-devices


- **`ninjaone-cli stale-devices`** - Lists devices whose last contact exceeds a threshold, with days-since and owning organization and location.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`ninjaone-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`ninjaone-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`ninjaone-cli learnings list`** - Inspect taught rows
- **`ninjaone-cli learnings forget <query>`** - Undo a teach
- **`ninjaone-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`ninjaone-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`ninjaone-cli teach-pattern`** - Install a query/resource template up front
- **`ninjaone-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NINJAONE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `ninjaone-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
ninjaone-cli activities

# JSON for scripting and agents
ninjaone-cli activities --json
# Filter to specific fields by name
ninjaone-cli activities --json --select <field>[,<field>...]

# Dry run  -  show the request without sending
ninjaone-cli activities --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
ninjaone-cli activities --agent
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

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `8` async job submitted but not finished (rerun the printed recovery command; do not resubmit), `10` config error.

## Health Check

```bash
ninjaone-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `ninjaone-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/ninjaone-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\ninjaone-cli\config.toml` on Windows; `--home`, `NINJAONE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NINJAONE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NINJAONE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `NINJAONE_CLIENT_ID` | auth_flow_input | Yes | Set during initial auth setup. |
| `NINJAONE_CLIENT_SECRET` | auth_flow_input | Yes | Set during initial auth setup. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `ninjaone-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

### Keeping credentials off disk (optional)

By default the connector caches the token it mints on disk so the next
command does not have to mint another one. Set `NINJAONE_NO_CONFIG_WRITE=1` to turn that
off: nothing is written, and each run mints a fresh token instead. Use it when
your secrets live in Keychain, Windows Credential Manager, or any launcher that
injects them as environment variables at process start, and you do not want a
plaintext copy on disk.

| What changes | With `NINJAONE_NO_CONFIG_WRITE=1` |
| --- | --- |
| Token cache | Not written. A fresh token is minted per invocation. |
| `auth login` / `auth set-token` | Refuse, naming the variable, instead of reporting a save that did not happen. |
| `auth logout` | Still clears stored credentials. The erase is not a credential write. |
| MCP server | Honours the same variable, so a Claude Desktop install gets no plaintext token cache either. |

Set it in the shell for CLI use, or through the install prompt of the same name
for the MCP server. Any value other than blank, `0`, `false`, `no` or `off`
turns it on. See issue #270.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `ninjaone-cli doctor` to check credentials
- Verify the environment variable is set: `echo $NINJAONE_CLIENT_ID`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized on every call**  -  Verify NINJAONE_CLIENT_ID / NINJAONE_CLIENT_SECRET and that the API app has the monitoring/management scopes; re-run 'ninjaone-cli doctor'.
- **404 or wrong-region errors**  -  Set NINJAONE_BASE_URL (and NINJAONE_TOKEN_URL) to your region host, e.g. https://eu.ninjarmm.com, so calls hit the right tenant.
- **Transcendence commands return empty**  -  Run 'ninjaone-cli sync' first  -  patch-compliance, backup-coverage, av-sweep, and drift read the local store, not the live API.
- **drift shows nothing**  -  drift needs at least two syncs to compare; run sync now and again next week.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**Lungshot/NinjaOneMCP**](https://github.com/Lungshot/NinjaOneMCP)  -  TypeScript
- [**marsacom/NinjaOneToolKit**](https://github.com/marsacom/NinjaOneToolKit)  -  Python
- [**jstrn/ninjapy**](https://github.com/jstrn/ninjapy)  -  Python
- [**ak9999/ninjaonepy**](https://github.com/ak9999/ninjaonepy)  -  Python
- [**wyre-technology/ninjaone-mcp**](https://github.com/wyre-technology/ninjaone-mcp)  -  TypeScript
- [**fredriksknese/mcp-ninjaone**](https://github.com/fredriksknese/mcp-ninjaone)  -  TypeScript
- [**craysiii/ninjarmm**](https://github.com/craysiii/ninjarmm)  -  Ruby

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
