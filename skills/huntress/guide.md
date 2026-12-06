# Huntress CLI

**Every Huntress endpoint, plus fleet-wide incident, coverage, and billing rollups the API can't.**

huntress-cli absorbs the full Huntress API  -  organizations, agents, incident reports, remediations, signals, escalations, identities, external recon, reports, invoices, reseller subscriptions, and SIEM ES|QL  -  with agent-native output (--json, --select, typed exit codes). Then it transcends the read-mostly, per-org API: fleet-incidents gives one age-sorted queue across every client org, coverage-gaps rolls up posture exposure, blast-radius correlates an indicator across the whole fleet, drift keeps the agent snapshot history the point-in-time API lacks, and mttr and handoff compute resolution times and shift changes from synced incident timestamps.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `huntress-cli` and `huntress-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/huntress-v0.1.17/skills/huntress/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/huntress-v0.1.17/skills/huntress/install.ps1 | iex
   ```
3. Verify: `huntress-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=huntress). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/huntress --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/huntress --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `huntress-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the huntress skill from https://github.com/Servosity/msp-skills/tree/main/skills/huntress. The skill defines how its required CLI (`huntress-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=huntress).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `HUNTRESS_API_KEY` and `HUNTRESS_API_SECRET` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the server and its companion CLI for macOS (Apple Silicon and Intel, `darwin-arm64` and `darwin-amd64`), Linux (`linux-amd64`) and Windows (`windows-amd64`). Linux on ARM (`linux-arm64`) and Windows on ARM (`windows-arm64`) are released as standalone binaries but are not bundled, so use the manual config below there.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/huntress-v0.1.17/skills/huntress/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/huntress-v0.1.17/skills/huntress/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "huntress": {
      "command": "huntress-mcp",
      "env": {
        "HUNTRESS_API_KEY": "<your-key>",
        "HUNTRESS_API_SECRET": "<your-secret>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`huntress-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `HUNTRESS_MCP_HTTP_TOKEN` is set, and every request must send `Authorization: Bearer <token>`. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. A request body over 4 MiB is refused (HTTP 413), and so is one that takes longer than 30 seconds to arrive (HTTP 408).

```bash
export HUNTRESS_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
huntress-mcp --transport http
```

Set `HUNTRESS_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Huntress uses HTTP Basic auth: set HUNTRESS_API_KEY and HUNTRESS_API_SECRET (minted in Account Settings, or reseller-level for multi-account partners). The CLI composes the Base64 Authorization header for you. Most data is read-only; resolve/approve/reject and CRUD commands need a credential with write scope.

## Quick Start

```bash
# Confirm auth works and see which account you're keyed into.
huntress-cli account --json

# Mirror every entity into the local store so the fleet commands have data to join.
huntress-cli sync

# The morning sweep: every open critical across all client orgs, oldest first.
huntress-cli fleet-incidents --severity critical --status sent --sort age --json

# Where are agents stale or unhealthy across the fleet.
huntress-cli coverage-gaps --stale-days 7 --json

```

## Unique Features

### Fleet rollups across every org
- **`fleet-incidents`**  -  One unified, age-sorted incident queue across every client organization, with org names joined in  -  the morning-sweep view the dashboard can't give.

  _Reach for this when an agent needs the single cross-tenant 'what's on fire everywhere' queue instead of paging org-by-org._

  ```bash
  huntress-cli fleet-incidents --severity critical --status sent --sort age --json
  ```
- **`coverage-gaps`**  -  Per-org rollup of agent health: for each org with a gap, how many agents have a stale callback, an unreadable callback time, or Defender or firewall not reported healthy, worst-first.

  _Use before a weekly posture review or onboarding audit to find protection gaps before an incident lands on an unmonitored host._

  ```bash
  huntress-cli coverage-gaps --stale-days 7 --json
  ```
- **`canary-watch`**  -  Surfaces only ransomware-canary and foothold incidents in a time window  -  the highest-signal early-ransomware indicators, fleet-wide.

  _Reach for this as a high-signal early-warning sweep when you want only the indicators that precede ransomware._

  ```bash
  huntress-cli canary-watch --window 24h --json
  ```
- **`stale-agents`**  -  Lists agents whose last callback exceeds a threshold  -  decommissioned-but-billed machines or broken installs.

  _Use to clean up the fleet and to explain a billing-reconcile delta with the agents that stopped reporting._

  ```bash
  huntress-cli stale-agents --days 14 --platform windows --json
  ```
- **`fleet-summary`**  -  One-screen fleet top-line: total orgs and agents, open incidents, open criticals, the oldest open critical's age, stale agents, and orgs with zero agents.

  _Run this first each shift  -  it tells an agent which detail command (fleet-incidents, coverage-gaps, stale-agents) to reach for next._

  ```bash
  huntress-cli fleet-summary --agent
  ```
- **`signal-digest`**  -  Groups SOC signals by type and organization over a time window, with reported-versus-closed counts: what the Huntress SOC saw across the fleet.

  _Reach for this before a weekly client touchpoint or QBR to say which detection types fired where, without paging signals org by org._

  ```bash
  huntress-cli signal-digest --since 7d --json
  ```

### Cross-entity correlation
- **`blast-radius`**  -  Given an indicator (IP, MAC, domain or hostname, file hash, or text fragment), finds the matching incident reports, agents, and external ports across every org - instant correlation during incident response.

  _Reach for this mid-incident to answer 'where else does this indicator appear across my whole fleet' in one call._

  ```bash
  huntress-cli blast-radius --indicator 203.0.113.7 --json
  ```
- **`triage-age`**  -  SLA aging report: open incidents bucketed by hours open, each bucket broken out by severity; the oldest bucket is flagged as an SLA breach when any incident has aged into it.

  _Use to enforce response SLAs across tenants: the oldest bucket counts, by severity, the open incidents past your SLA._

  ```bash
  huntress-cli triage-age --buckets 4,24,72 --json
  ```
- **`org-scorecard`**  -  Per-client QBR rollup for one org: agent count, open, closed and total incidents, and mean time-to-resolve.

  _Use to assemble a client quarterly-business-review summary in one command instead of stitching several endpoints._

  ```bash
  huntress-cli org-scorecard --org 4821 --json
  ```
- **`incident-detail`**  -  See one incident fully enriched  -  its remediations, the affected agent, and the org name  -  in a single lookup.

  _Reach for this when triaging a specific incident: one call replaces the incident/remediation/agent/org fan-out._

  ```bash
  huntress-cli incident-detail 123456 --agent
  ```
- **`escalation-queue`**  -  Unresolved escalations across the fleet, critical first and oldest first, with hours open and the organizations each one names: the environmental-issue backlog the incident queue does not show.

  _Use in the morning sweep next to fleet-incidents so Defender-disabled and unwanted-access escalations do not sit unresolved._

  ```bash
  huntress-cli escalation-queue --severity critical --json
  ```

### Partner ops and billing
- **`billing-reconcile`**  -  Compares the seats on each account's latest invoice, summed, with the agents in the local mirror and reports the delta.

  _Run at monthly close to catch decommissioned-but-billed seats and under-billed new deployments._

  ```bash
  huntress-cli billing-reconcile --json
  ```
- **`reseller-rollup`**  -  Per-account roll-up for resellers: subscription count and products, minimum usage by product, deployed agent count, and deployed agents against the active EDR minimum.

  _Live-only: calls the API directly and requires reseller-scoped credentials (standard account keys get 401; no sync needed). Use at month close for multi-account resellers; for invoiced seats against deployed agents inside one account use billing-reconcile instead._

  ```bash
  huntress-cli reseller-rollup --json
  ```

### Local history that compounds
- **`drift`**  -  Diffs the agent list against the snapshot its previous run saved: agents added, agents removed, and agents whose last callback has not moved since then.

  _Run after each sync to see which agents were added, removed, or went quiet since the previous drift run._

  ```bash
  huntress-cli drift --entity agents --json
  ```
- **`mttr`**  -  Computes mean time-to-resolve for incidents from sent-to-resolved timestamps, grouped by org or severity.

  _Use for QBR and SOC performance reporting where mean response time is the headline number._

  ```bash
  huntress-cli mttr --group-by org --since 30d --json
  ```
- **`handoff`**  -  Shift-change report of what happened in a look-back window (new incidents, resolved incidents, new escalations), ready to paste into a handoff note.

  _Use at shift change so the next analyst sees exactly what moved during the prior shift._

  ```bash
  huntress-cli handoff --since 8h --json
  ```

## Recipes

### Cross-tenant critical queue

```bash
huntress-cli fleet-incidents --severity critical --status sent --sort age --json
```

One age-sorted queue of every open critical across all client orgs.

### Posture exposure sweep

```bash
huntress-cli coverage-gaps --stale-days 7 --json
```

Per-org counts of agents with a stale callback or Defender or firewall not reported healthy, worst-first.

### Indicator correlation during IR

```bash
huntress-cli blast-radius --indicator 203.0.113.7 --json
```

The incident reports, agents, and external ports, across every org, that match the IP, hash, or other indicator, each with how it matched.

### Trim verbose fleet-incident payloads

```bash
huntress-cli fleet-incidents --status sent --agent --select organization_name,severity,hours_open,indicator_types
```

fleet-incidents joins org names and returns a wide row per incident; --agent with --select returns only the fields you need so agents don't burn context.

### Billing true-up at month close

```bash
huntress-cli billing-reconcile --json
```

Seats on each account's latest invoice, summed, versus the agents in the local mirror, with the delta (`invoiced_seats`, `deployed_agents`, `delta`).

## Usage

Run `huntress-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `HUNTRESS_CONFIG_DIR`, `HUNTRESS_DATA_DIR`, `HUNTRESS_STATE_DIR`, or `HUNTRESS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `HUNTRESS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export HUNTRESS_HOME=/srv/huntress
huntress-cli doctor
```

On Windows (PowerShell):

```powershell
$env:HUNTRESS_HOME = "C:\ProgramData\huntress"
huntress-cli doctor
```

Under `HUNTRESS_HOME=/srv/huntress`, the four dirs resolve to `/srv/huntress/config`, `/srv/huntress/data`, `/srv/huntress/state`, and `/srv/huntress/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:HUNTRESS_HOME = "C:\srv\huntress"
huntress-cli doctor
```

Under `$env:HUNTRESS_HOME = "C:\srv\huntress"`, the four dirs resolve to `C:\srv\huntress\config`, `C:\srv\huntress\data`, `C:\srv\huntress\state`, and `C:\srv\huntress\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "huntress": {
      "command": "huntress-mcp",
      "env": {
        "HUNTRESS_HOME": "/srv/huntress"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `HUNTRESS_DATA_DIR` overrides an explicit `--home` for that kind. Use `HUNTRESS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `HUNTRESS_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `huntress-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `huntress-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `huntress-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `HUNTRESS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `HUNTRESS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

Commands below that change the tenant (create, update, delete, resolution, remediation approval or rejection, subscription changes) refuse to run without `--yes` or `--dry-run`. Preview first, for example `huntress-cli organizations update-parameters 12345 --name Acme --dry-run`, then run the same command with `--yes`.

### account

Operations about Accounts

- **`huntress-cli account`** - Shows details of the top-level Huntress Account associated with your API credentials.

### accounts

Operations about Accounts

- **`huntress-cli accounts creation-parameters`** - Create a new account under the reseller associated with the supplied API credential.
- **`huntress-cli accounts delete-v1-id`** - Marks the account as disabled and will be deleted after 10 days from initial request.

**Please Note:** This is irreversible and will uninstall all of the agents for this account, as well as completing other similar operations. 
[Contact support](https://support.huntress.io/hc/en-us) if this was done unintentionally.
- **`huntress-cli accounts get-v1`** - Shows all accounts associated with your API credentials.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli accounts get-v1-id`** - Shows the details of a specific account which your API credentials grant access to.
- **`huntress-cli accounts update-parameters`** - Updates the details of a specific account.

### actor

Operations about Actors

- **`huntress-cli actor`** - Shows details of the entities associated with the supplied API credentials. It will only return the fields relevant to the current credentials.
For more information on User management, see [Product Support](https://support.huntress.io/hc/en-us/articles/4404012574227-Adding-and-Managing-Huntress-Users)

### agents

Operations about Agents

- **`huntress-cli agents get-v1`** - Shows Agents associated with your account.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli agents get-v1-id`** - Shows details on a single Agent associated with your account.

### escalations

Operations about Escalations

- **`huntress-cli escalations get-v1`** - Shows Escalations associated with your account.
Additional details for a specific escalation can be obtained by using the **GET Escalation** endpoint.

Escalations are used to notify Huntress account administrators that a situation requires their attention.
Below are some common use cases:
 - The Huntress security platform is unable to send incident reports to your PSA system and we need you to reconfigure the integration.
 - Security Operation Centers (SOC) suspect that an application being flagged as malicious is a false positive, and we want to get your authorization to allow-list the application moving forward.
 - A potential threat flagged by Managed Defender requires additional information (file path details, etc.) in order for Huntress to provide actionable assisted remediation steps.
 - A login event occurred from an unexpected country or VPN, and Huntress would like partner feedback on whether that event should be expected or unauthorized.

 Though Escalations are not incident reports, they do have severities (low, high, critical) associated with them that dictate an expected response time.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli escalations get-v1-id`** - Shows details on a single Escalation associated with your account.

### external-ports

Manage external ports

- **`huntress-cli external-ports get-v1`** - Shows external port records from External Recon scans associated with your account.
- **`huntress-cli external-ports get-v1-id`** - Shows details on a single external port record associated with your account.

### identities

Operations about Identities

- **`huntress-cli identities get-v1`** - Shows Identities associated with your account.

**Note:** This endpoint will also return a `pagination` key on the root level.
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli identities get-v1-id`** - Shows details on a single Identity associated with your account.

### incident-reports

Operations about Incident Reports

- **`huntress-cli incident-reports get-v1`** - Shows Incident Reports associated with your account.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli incident-reports get-v1-id`** - Shows details on a single Incident Report associated with your account.

### invoices

Operations about Invoices

- **`huntress-cli invoices get-v1`** - Shows Invoices associated with your account.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli invoices get-v1-id`** - Shows details on a single Invoice associated with your account.

### known-vpns

Operations about Known VPNs

- **`huntress-cli known-vpns`** - Returns the list of VPN and proxy operators recognized by Huntress.

Use any value from this list as the `vpn` parameter when creating an Unwanted Access Rule.

### memberships

Manage memberships

- **`huntress-cli memberships creation-parameters`** - This endpoint allows you to invite a user to join your organization or
account.  A user will often be a person you wish to grant access to,
but it could also represent a team, an automated system, or any other
type of actor.

If an organization ID is provided, the user will be invited to that
organization. If not, they will be invited to the account associated
with this API credential. Note that while the sample return value
includes both an organization and an account for completeness, in
practice, only one or the other will be included.

Note that this is technically creating a Membership Invitation - the
actual membership won't be created until the user accepts the
invitation.
- **`huntress-cli memberships delete-v1-id`** - Deletes a single Membership associated with your account or organization. Does not delete the user associated with the membership.
- **`huntress-cli memberships get-v1`** - Shows a list of memberships.

By default, this endpoint returns both account and organization
memberships, but if an organization ID is supplied, it will return
only organization memberships, instead.

The example return value shows both an organization and an account, but
a given membership will only have one or the other.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli memberships get-v1-id`** - Shows details on a single Membership associated with your account or organization.
- **`huntress-cli memberships update-parameters`** - Update a User's membership

### organizations

Operations about Organizations

- **`huntress-cli organizations creation-parameters`** - Create an Organization
- **`huntress-cli organizations delete-v1-id`** - Deletes the specified Organization.

**Please note:** This will remove the organization and associated configurations across the Huntress Platform, including Managed SAT. For more information, see our [offboarding guide](https://support.huntress.io/hc/en-us/articles/51332785737235-Huntress-Product-Offboarding-Guide).
- **`huntress-cli organizations get-v1`** - Shows details of Organizations belonging to the account associated with your API credentials.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli organizations get-v1-id`** - Shows details on a single Organization associated with your account.
- **`huntress-cli organizations update-parameters`** - Update an Organization

### reports

Manage reports

- **`huntress-cli reports get-v1`** - Shows Summary Reports associated with your account.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli reports get-v1-id`** - Shows details on a single Summary Report associated with your account.

### reseller

Operations for Reseller-level API credentials. These are mostly the same endpoints available in the rest of the API. However, the account ID is included in the URL, so that you can specify which account's resources you want to access.

- **`huntress-cli reseller get-v1-invoices`** - Shows Invoices associated with the current reseller.

**Note:** To see the details of a given invoice, you will
probably want to also fetch the associated Account Usage Line Items and
Organization Usage Line Items.

**Note:** This endpoint will also return a `pagination` key on the root
level. Please refer to the [pagination
section](https://api.huntress.io/docs#pagination) within our docs for
more information.
- **`huntress-cli reseller get-v1-invoices-id`** - Shows a specific Reseller Invoice associated with the current
reseller.

Note: To see the details of this invoice, you will probably
want to also fetch the associated Account Usage Line Items and
Organization Usage Line Items.
- **`huntress-cli reseller get-v1-invoices-id-account-usage-line-items`** - Shows a list of Account Usage Line Items.

This list provides a detailed breakdown of product usage per account from a given invoice.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli reseller get-v1-invoices-id-organization-usage-line-items`** - Shows a list of Organization Usage Line Items.

This list provides a detailed breakdown of product usage per organization from a given invoice.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli reseller get-v1-subscriptions`** - Shows subscriptions associated with the current reseller's managed accounts.

**Note:** This endpoint will also return a `pagination` key on the root
level. Please refer to the [pagination
section](https://api.huntress.io/docs#pagination) within our docs for
more information.
- **`huntress-cli reseller get-v1-subscriptions-id`** - Shows details on a single subscription associated with the current reseller's managed accounts.
- **`huntress-cli reseller subscription-creation-parameters`** - Creates a subscription for a product on a reseller-managed account.

**Note:** This endpoint only allows the creation of subscriptions that
use the default terms, conditions, and pricing. Please contact your
account admin for any terms that are not covered by our standard API.
- **`huntress-cli reseller subscription-update-parameters`** - Updates a subscription associated with the current reseller's managed accounts.

For **approved** subscriptions: updates minimum, billing_interval, and purchase_order.

For **active** subscriptions: toggles `auto_renew` and/or adds units via `additional_units` (with optional `purchase_order`).
- **`huntress-cli reseller subscription-upgrade-parameters`** - Upgrades an active subscription by creating a new subscription with a
higher minimum and/or price tier, replacing the existing one.

This is modeled as a sub-resource because the operation creates a new
subscription record rather than modifying the existing one in place.

### siem

Query your SIEM logs programmatically using <a href="https://support.huntress.io/hc/en-us/articles/30113222043155-Searching-Logs-ESQL">ES|QL (Elasticsearch Query Language)</a>.

- **`huntress-cli siem`** - Execute an ESQL query against your SIEM logs and receive paginated JSON results.

This endpoint uses POST so that the ESQL query string can be sent in the request body
rather than as a URL query parameter, avoiding URL length limits for complex queries.

Queries must begin with `FROM logs`. Results are limited to 200 rows per page.
If `next_page_token` is present, pass it as `page_token` in a subsequent request
(with the same `range_start` and `range_end`) to retrieve the next page.

**Response**

Returns a JSON object with two top-level keys:

- `logs`  -  Array of objects. Each object represents one log record. Keys are ECS field
  names (e.g. `event.provider`, `host.hostname`). The fields present depend on the columns
  selected by your ESQL query (e.g. a `KEEP` command). With no column selection, all
  available ECS fields are returned.

- `pagination`  -  Object. Contains `next_page_token` (string) when additional results are
  available; empty object `{}` when all results have been returned. Pass `next_page_token`
  as `page_token` in your next request to retrieve the following page.

### signals

Operations about Signals

- **`huntress-cli signals get-v1`** - Shows details of Signals belonging to the account associated with your API credentials.

Signals are used to highlight interesting user or system behaviors that an analyst can reference during a cyber investigation.
A detected Signal could be as broad and low fidelity as the detection of a command line user running whoami, or it could be as specific and high fidelity as detecting a known malware file.

**Note:** This endpoint will also return a `pagination` key on the root level.  
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli signals get-v1-id`** - Shows details of a single Signal belonging to the account associated with your API credentials.

Signals are used to highlight interesting user or system behaviors that an analyst can reference during a cyber investigation.
A detected Signal could be as broad and low fidelity as the detection of a command line user running whoami, or it could be as specific and high fidelity as detecting a known malware file.

### unwanted-access-rules

Operations about Unwanted Access Rules

- **`huntress-cli unwanted-access-rules creation-parameters`** - Creates a new Unwanted Access Rule associated with your account, an organization, or a specific identity.

**Rule logic.** Provide exactly one of `country_code`, `vpn`, or `logic`:
  - Omit `logic` and supply `country_code` or `vpn` to create a `standard` rule that matches a single value.
  - Set `logic` as `catchall` (with `category`) to create a catchall rule that matches every value in the category. Catchalls must be `unauthorized` and may only be scoped to the account or an organization. An account or organization may have at most one catchall per category.
  - Set `logic` as `catchall_exception` (with `category`) to create an exception that opts an organization out of an account-level catchall. Exceptions must be `expected`, may only be scoped to an organization, and must omit `starts_at`/`expires_at`.

**Scope.** The rule scope is determined by the IDs supplied: provide `identity_id` to scope the rule to a single identity, `organization_id` to scope it to an organization. Omitting both scopes the rule at the account level.
- **`huntress-cli unwanted-access-rules delete-v1-id`** - Deletes a single Unwanted Access Rule associated with your account. Standard, catchall, and catchall exception rules can all be deleted through this endpoint.
- **`huntress-cli unwanted-access-rules get-v1`** - Shows Unwanted Access Rules associated with your account.

Unwanted Access Rules govern how Huntress responds to identity access attempts matching specific attributes. Each rule targets a category (country or vpn) and declares a determination  -  `expected` or `unauthorized`  -  at the account, organization, or identity scope.

**Note:** This endpoint will also return a `pagination` key on the root level.
Please refer to the [pagination section](https://api.huntress.io/docs#pagination) within our docs for more information.
- **`huntress-cli unwanted-access-rules get-v1-id`** - Shows details on a single Unwanted Access Rule associated with your account.
- **`huntress-cli unwanted-access-rules update-parameters`** - Updates the schedule and notes on an existing Unwanted Access Rule. The rule's category, value, scope, logic, and type cannot be changed.

Standard, catchall, and catchall exception rules can all be updated, but catchall and catchall exception rules must keep `starts_at` and `expires_at` nil. Passing a value for those fields on those rules will return a 422.


### billing-reconcile


- **`huntress-cli billing-reconcile`** - Compares the seats on each account's latest invoice, summed, with the agents in the local mirror and reports the delta.


### blast-radius


- **`huntress-cli blast-radius`** - Given an indicator (IP, MAC, domain or hostname, file hash, or text fragment), finds the matching incident reports, agents, and external ports across every org - instant correlation during incident response.


### canary-watch


- **`huntress-cli canary-watch`** - Surfaces only ransomware-canary and foothold incidents in a time window  -  the highest-signal early-ransomware indicators, fleet-wide.


### coverage-gaps


- **`huntress-cli coverage-gaps`** - Per-org rollup of agent health: for each org with a gap, how many agents have a stale callback, an unreadable callback time, or Defender or firewall not reported healthy, worst-first.


### drift


- **`huntress-cli drift`** - Diffs the agent list against the snapshot its previous run saved: agents added, agents removed, and agents whose last callback has not moved since then.


### escalation-queue


- **`huntress-cli escalation-queue`** - Unresolved escalations across the fleet, critical first and oldest first, with hours open and the organizations each one names: the environmental-issue backlog the incident queue does not show.


### fleet-incidents


- **`huntress-cli fleet-incidents`** - One unified, age-sorted incident queue across every client organization, with org names joined in  -  the morning-sweep view the dashboard can't give.


### fleet-summary


- **`huntress-cli fleet-summary`** - One-screen fleet top-line: total orgs and agents, open incidents, open criticals, the oldest open critical's age, stale agents, and orgs with zero agents.


### handoff


- **`huntress-cli handoff`** - Shift-change report of what happened in a look-back window (new incidents, resolved incidents, new escalations), ready to paste into a handoff note.


### incident-detail


- **`huntress-cli incident-detail`** - See one incident fully enriched  -  its remediations, the affected agent, and the org name  -  in a single lookup.


### mttr


- **`huntress-cli mttr`** - Computes mean time-to-resolve for incidents from sent-to-resolved timestamps, grouped by org or severity.


### org-scorecard


- **`huntress-cli org-scorecard`** - Per-client QBR rollup for one org: agent count, open, closed and total incidents, and mean time-to-resolve.


### reseller-rollup


- **`huntress-cli reseller-rollup`** - Per-account roll-up for resellers: subscription count and products, minimum usage by product, deployed agent count, and deployed agents against the active EDR minimum.


### signal-digest


- **`huntress-cli signal-digest`** - Groups SOC signals by type and organization over a time window, with reported-versus-closed counts: what the Huntress SOC saw across the fleet.


### stale-agents


- **`huntress-cli stale-agents`** - Lists agents whose last callback exceeds a threshold  -  decommissioned-but-billed machines or broken installs.


### triage-age


- **`huntress-cli triage-age`** - SLA aging report: open incidents bucketed by hours open, each bucket broken out by severity; the oldest bucket is flagged as an SLA breach when any incident has aged into it.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`huntress-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`huntress-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`huntress-cli learnings list`** - Inspect taught rows
- **`huntress-cli learnings forget <query>`** - Undo a teach
- **`huntress-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`huntress-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`huntress-cli teach-pattern`** - Install a query/resource template up front
- **`huntress-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `HUNTRESS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `huntress-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
huntress-cli account

# JSON for scripting and agents
huntress-cli account --json
# Filter to specific fields
huntress-cli account --json --select billing_address,id,name

# Dry run  -  show the request without sending
huntress-cli account --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
huntress-cli account --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **Explicit confirmation** - every command that changes the tenant (create, update, delete, incident resolution, remediation approval or rejection, subscription changes, `import`) refuses to run and sends nothing without `--yes` (send) or `--dry-run` (preview); the refusal exits 2 with `"confirmation_required": true` in the JSON envelope. `--agent` does not imply `--yes`; pass `--yes` only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
huntress-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `huntress-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/huntress-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\huntress-cli\config.toml` on Windows; `--home`, `HUNTRESS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `HUNTRESS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `HUNTRESS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `HUNTRESS_API_KEY` | per_call | Yes |  |
| `HUNTRESS_API_SECRET` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `huntress-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `huntress-cli doctor` to check credentials
- Verify the environment variable is set: `echo $HUNTRESS_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized on every call**  -  Set both HUNTRESS_API_KEY and HUNTRESS_API_SECRET; the header is Base64(key:secret). Run `huntress-cli doctor`.
- **Fleet commands return empty**  -  Run `huntress-cli sync` first  -  fleet-incidents/coverage-gaps/drift read the local store, not the live API.
- **drift lists every agent as added, or mttr shows nothing**  -  drift compares against the snapshot its own previous run saved, so its first run reports `had_prior: false` and every agent as added; mttr needs closed incidents in the store, so run `sync` first.
- **List truncates at 10 rows**  -  Default page is 10; pass `--limit 500` or `--all` to walk every page via next_page_token.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**huntress-mcp-server**](https://github.com/DynamicEndpoints/huntress-mcp-server)  -  TypeScript
- [**PSHuntress**](https://github.com/joshuabennett-com/PSHuntress)  -  PowerShell

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
