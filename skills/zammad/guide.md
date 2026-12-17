# Zammad CLI

**Every Zammad ticket, article, and Knowledge Base operation as one CLI and MCP server  -  plus a team-management layer (agent load, customer health, aging backlog, escalation triage, churn risk, feedback mining) the Zammad API can't answer in a single call.**

A single Go binary for the whole Zammad REST + Knowledge Base surface with an offline SQLite store, structured `--json`/`--select` output, and `--dry-run` on every write. On top of parity it adds a team-management layer computed from your synced tickets: `agent-load` and `agent-trend` for workload, `customer-health` and `churn-risk` for account risk, `overdue` for aging backlog, `escalate` for sentiment triage, and `feedback` for mining what customers ask for. Works against any Zammad instance  -  set your instance URL and token.

Created by [@DamienStevens](https://github.com/DamienStevens) (Damien Stevens).

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `zammad-cli` and `zammad-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/zammad-v0.1.17/skills/zammad/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/zammad-v0.1.17/skills/zammad/install.ps1 | iex
   ```
3. Verify: `zammad-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=zammad). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/zammad --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/zammad --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `zammad-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the zammad skill from https://github.com/Servosity/msp-skills/tree/main/skills/zammad. The skill defines how its required CLI (`zammad-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=zammad).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `ZAMMAD_API_TOKEN` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the five platform binaries the builder downloads - macOS (`darwin-arm64`, `darwin-amd64`), Linux (`linux-arm64`, `linux-amd64`) and Windows (`windows-amd64`). Windows on ARM is released as a standalone binary but is not bundled, so use the manual config below there.

> **Claude Desktop bundle:** the `.mcpb` launches on macOS (Intel and Apple Silicon), Windows x64 and Linux x64. Every tool shells out to the companion `zammad-cli`. Releases cut from 2026-09-18 on ship that CLI inside the bundle; older bundles contain only the MCP server, so if yours lacks the companion, run the installer above first (or set `ZAMMAD_CLI_PATH` to an existing binary). Details: [#331](https://github.com/Servosity/msp-skills/issues/331).

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/zammad-v0.1.17/skills/zammad/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/zammad-v0.1.17/skills/zammad/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "zammad": {
      "command": "zammad-mcp",
      "env": {
        "ZAMMAD_API_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`zammad-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ZAMMAD_MCP_HTTP_TOKEN` is set, and every request must send `Authorization: Bearer <token>`. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`.

```bash
export ZAMMAD_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
zammad-mcp --transport http
```

Set `ZAMMAD_MCP_READ_ONLY=1` (exactly `1`) to drop every mirrored tool that is not marked read-only, the learn-store tools (`teach`, `recall` and the rest) included, and make the raw execute tool refuse state-changing calls.

## Authentication

Zammad uses a personal access token sent as `Authorization: Token token=<TOKEN>`. Create one in your Zammad instance under Profile → Token Access, then set `ZAMMAD_API_TOKEN`. Point the CLI at your instance with `ZAMMAD_URL` (e.g. https://support.example.com). The token's permissions cap what the CLI can do; a token without write scopes keeps every command read-only regardless of flags.

## Quick Start

```bash
# Health check  -  confirms instance URL and token are wired before any live call.
zammad-cli doctor --dry-run

# Confirm auth by fetching the authenticated agent.
zammad-cli users me --json

# Pull tickets, organizations, users, and groups into the local store.
zammad-cli sync --json

# Search open tickets with Zammad's query syntax.
zammad-cli tickets search --query "state:open" --json

# See current ticket load per agent.
zammad-cli agent-load --json

# Find tickets open too long.
zammad-cli overdue --days 3 --json

```

## Unique Features

### Team management
- **`agent-load`**  -  See each agent's current ticket load broken out by state (open/pending/backlog) so you can balance work before it piles up.

  _Reach for this when asked who is overloaded or how work is distributed across the support team right now._

  ```bash
  zammad-cli agent-load --json
  ```
- **`agent-trend`**  -  Show whether each agent's queue is growing or shrinking across the last N weeks, with opened-vs-closed deltas.

  _Reach for this when asked if the team is keeping up or falling behind over time._

  ```bash
  zammad-cli agent-trend --weeks 2 --json
  ```
- **`customer-health`**  -  Rank organizations by a health signal built from open count, oldest-open age, reopen rate, velocity, and last activity.

  _Reach for this to spot which customers are struggling before they complain._

  ```bash
  zammad-cli customer-health --at-risk --json
  ```
- **`overdue`**  -  Find aging tickets still in new/open/pending past a threshold, weighted by priority so the worst rise to the top.

  _Reach for this to catch tickets about to breach SLA or go stale._

  ```bash
  zammad-cli overdue --days 3 --json
  ```
- **`escalate`**  -  Surface active tickets whose recent customer messages read as upset (heuristic negative-signal scan), ranked by hits, age, and priority  -  with the matched snippets shown.

  _Reach for this to find customers who sound angry and should be escalated; it is keyword triage with snippets, so you make the final call._

  ```bash
  zammad-cli escalate --json
  ```
- **`churn-risk`**  -  Score each organization's churn risk from open backlog, overdue tickets, unanswered pending, and negative-sentiment customer messages, listing the contributing factors.

  _Reach for this to get ahead of churn; it surfaces the factors so you can judge and act._

  ```bash
  zammad-cli churn-risk --json
  ```
- **`feedback-scan`**  -  Bucket ticket and article text into feature-request, pricing, compliance, and bug themes with the source ticket refs and snippets.

  _Reach for this to mine what customers keep asking for across features, pricing, and compliance._

  ```bash
  zammad-cli feedback-scan --bucket pricing --json
  ```

### Knowledge Base
- **`kb browse`**  -  Print the Knowledge Base as a category/answer tree parsed from the init bundle.

  _Reach for this to see the KB structure before reading or searching answers._

  ```bash
  zammad-cli kb browse
  ```
- **`kb search`**  -  Text search over KB answer titles and bodies from the live KB init bundle.

  _Reach for this to find the right KB answer by keyword._

  ```bash
  zammad-cli kb search "restore" --json
  ```
- **`kb get`**  -  Resolve a KB answer id from the init bundle to its full translated body.

  _Reach for this to read a KB answer's full content._

  ```bash
  zammad-cli kb get 42
  ```

### Ticket ergonomics
- **`ticket note`**  -  Add an internal or partner-visible note to a ticket in one line, with correct content-type defaults.

  _Reach for this to log work on a ticket without hand-building the article payload._

  ```bash
  zammad-cli ticket note 12345 --body "Investigated, awaiting logs" --internal --dry-run
  ```

### Webhooks: new tickets without polling

Zammad can call this machine when a ticket is created or updated or an article is added, so nothing has to poll it.

```bash
# Once, with a token that has the admin.webhook and admin.trigger permissions
zammad-cli webhooks register --endpoint http://127.0.0.1:8789/zammad --yes
# Keep running on the machine Zammad posts to
zammad-cli webhooks listen
# Read what arrived; pass the returned cursor as --since next time
zammad-cli events list --since 0 --json
```

- `register` creates one Zammad webhook and one trigger per event (`zammad.ticket.created`, `zammad.ticket.updated`, `zammad.article.created`). It generates the signature secret and stores it beside your API token, readable only by you; `ZAMMAD_WEBHOOK_SECRET` overrides it. The secret is never printed: `webhooks status` shows only where it comes from.
- `listen` binds to this machine only (127.0.0.1, port 8789) by default and refuses to start without the secret. Every request must carry Zammad's `X-Hub-Signature`, checked before the body is read; a delivery it has already seen is dropped, and bodies over 1 MiB are refused.
- The webhook carries IDs only. The listener fetches the ticket through the API and records the event, so customer text never travels in the webhook.
- Zammad gives up on a delivery after five attempts over about two minutes. Each time `listen` starts, it first records what changed while it was down. A delivery Zammad gives up on while `listen` is running but cannot be reached (a network outage) is not recorded.
- Zammad has to reach the listener. A self-hosted Zammad on the same server works with the default. Zammad on another machine on your LAN needs `listen --addr <lan-ip>:8789 --tls-cert <file> --tls-key <file>` and an `https://` endpoint. A Zammad Cloud instance cannot reach a machine on your LAN.
- Over MCP, `events_list` reads the recorded events (read-only, no Zammad call). `webhooks_register` and `webhooks_unregister` change Zammad only with `confirm: true`. `listen` is CLI-only.

## Recipes

### Balance the queue at standup

```bash
zammad-cli agent-load --json --select agent,open,pending,backlog
```

One row per agent with open, pending, and total backlog counts.

### Find at-risk accounts

```bash
zammad-cli customer-health --at-risk --json --select organization,open,oldest_open_days,last_activity_days,signal
```

Organizations flagged at-risk with the health factors that triggered the flag, using --select to keep the payload small on a deeply aggregated response.

### Triage who to escalate

```bash
zammad-cli escalate --json
```

Ranked tickets with matched negative-signal snippets so you judge true sentiment.

### Mine pricing feedback

```bash
zammad-cli feedback-scan --bucket pricing --json
```

Tickets and article snippets bucketed as pricing feedback with source refs.

### Read the KB before answering

```bash
zammad-cli kb search "backup restore" --json
```

Keyword search over Knowledge Base answers (from the live KB init bundle).

## Usage

Run `zammad-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ZAMMAD_CONFIG_DIR`, `ZAMMAD_DATA_DIR`, `ZAMMAD_STATE_DIR`, or `ZAMMAD_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ZAMMAD_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ZAMMAD_HOME=/srv/zammad
zammad-cli doctor
```

On Windows (PowerShell):

```powershell
$env:ZAMMAD_HOME = "C:\ProgramData\zammad"
zammad-cli doctor
```

Under `ZAMMAD_HOME=/srv/zammad`, the four dirs resolve to `/srv/zammad/config`, `/srv/zammad/data`, `/srv/zammad/state`, and `/srv/zammad/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ZAMMAD_HOME = "C:\srv\zammad"
zammad-cli doctor
```

Under `$env:ZAMMAD_HOME = "C:\srv\zammad"`, the four dirs resolve to `C:\srv\zammad\config`, `C:\srv\zammad\data`, `C:\srv\zammad\state`, and `C:\srv\zammad\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "zammad": {
      "command": "zammad-mcp",
      "env": {
        "ZAMMAD_HOME": "/srv/zammad"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ZAMMAD_DATA_DIR` overrides an explicit `--home` for that kind. Use `ZAMMAD_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ZAMMAD_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `zammad-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `zammad-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `zammad-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `ZAMMAD_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync`, `workflow archive`, `articles sync` and `webhooks listen` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ZAMMAD_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### articles

Read and add ticket articles (notes and emails)

- **`zammad-cli articles by-ticket`** - List all articles for a ticket
- **`zammad-cli articles create`** - Add an article (note or email) to a ticket
- **`zammad-cli articles get`** - Get a single article by id

### groups

Ticket routing groups

- **`zammad-cli groups get`** - Get a group by id
- **`zammad-cli groups list`** - List all groups

### kb

Knowledge Base categories and answers

- **`zammad-cli kb answer-create`** - Create a KB answer. Pass translations_attributes as JSON, then publish or mark internal.
- **`zammad-cli kb answer-delete`** - Delete a KB answer (requires KB editor permission)
- **`zammad-cli kb answer-internal`** - Mark a KB answer internal (agent-only)
- **`zammad-cli kb answer-publish`** - Publish a KB answer (make it public)
- **`zammad-cli kb category-create`** - Create a KB category. Pass translations_attributes as JSON.
- **`zammad-cli kb init`** - Fetch the full Knowledge Base bundle (categories, answers, translations). Used by 'kb browse/search/get'.

### organizations

Read and manage organizations (customers / partners)

- **`zammad-cli organizations create`** - Create an organization
- **`zammad-cli organizations get`** - Get an organization by id
- **`zammad-cli organizations list`** - List organizations (paginated)
- **`zammad-cli organizations search`** - Search organizations by name or custom field
- **`zammad-cli organizations update`** - Update an organization

### overviews

Agent ticket overviews (saved views)

- **`zammad-cli overviews get`** - Get an overview (and its tickets) by id
- **`zammad-cli overviews list`** - List all overviews

### priorities

Ticket priority reference (id -> name map)

- **`zammad-cli priorities`** - List ticket priorities

### states

Ticket state reference (id -> name map)

- **`zammad-cli states`** - List ticket states

### tags

Ticket tags

- **`zammad-cli tags add`** - Add a tag to an object
- **`zammad-cli tags all`** - List every tag defined in the instance (vocabulary)
- **`zammad-cli tags list`** - List tags on an object (defaults to a ticket)
- **`zammad-cli tags remove`** - Remove a tag from an object

### tickets

Read, search, create, and change Zammad tickets

- **`zammad-cli tickets create`** - Create a ticket. Provide title, group, a customer, and an initial article.
- **`zammad-cli tickets delete`** - Delete a ticket permanently (requires admin / delete permission)
- **`zammad-cli tickets get`** - Get a ticket by id
- **`zammad-cli tickets list`** - List tickets (paginated)
- **`zammad-cli tickets search`** - Search tickets with Zammad query syntax (e.g. 'state:open owner_id:3')
- **`zammad-cli tickets update`** - Update a ticket (state, priority, owner, title, organization)

### users

Read and manage users (agents and customers)

- **`zammad-cli users create`** - Create a user
- **`zammad-cli users get`** - Get a user by id
- **`zammad-cli users list`** - List users (paginated)
- **`zammad-cli users me`** - Get the authenticated user (auth self-check)
- **`zammad-cli users search`** - Search users by email, name, or query (e.g. organization_id:5)
- **`zammad-cli users update`** - Update a user


### agent-load


- **`zammad-cli agent-load`** - See each agent's current ticket load broken out by state (open/pending/backlog) so you can balance work before it piles up.


### agent-trend


- **`zammad-cli agent-trend`** - Show whether each agent's queue is growing or shrinking across the last N weeks, with opened-vs-closed deltas.


### churn-risk


- **`zammad-cli churn-risk`** - Score each organization's churn risk from open backlog, overdue tickets, unanswered pending, and negative-sentiment customer messages, listing the contributing factors.


### customer-health


- **`zammad-cli customer-health`** - Rank organizations by a health signal built from open count, oldest-open age, reopen rate, velocity, and last activity.


### events

Read the Zammad events `webhooks listen` recorded

- **`zammad-cli events list`** - List recorded events after a cursor (`--since`), oldest first; `--type` narrows to one event, `--limit` caps the page

### webhooks

Receive Zammad changes as signed webhooks instead of polling

- **`zammad-cli webhooks register`** - Create the Zammad webhooks and triggers (`--endpoint`, `--yes`)
- **`zammad-cli webhooks listen`** - Receive, verify and record them until stopped (`--addr`, `--tls-cert`, `--tls-key`)
- **`zammad-cli webhooks status`** - Show what is registered and where the secret comes from (never the secret)
- **`zammad-cli webhooks unregister`** - Remove what `register` created (`--yes`)

### escalate


- **`zammad-cli escalate`** - Surface active tickets whose recent customer messages read as upset (heuristic negative-signal scan), ranked by hits, age, and priority  -  with the matched snippets shown.


### feedback-scan


- **`zammad-cli feedback-scan`** - Bucket ticket and article text into feature-request, pricing, compliance, and bug themes with the source ticket refs and snippets.


### kb


- **`zammad-cli kb browse`** - Print the Knowledge Base as a category/answer tree parsed from the init bundle.

- **`zammad-cli kb search`** - Text search over KB answer titles and bodies from the live KB init bundle.

- **`zammad-cli kb get`** - Resolve a KB answer id from the init bundle to its full translated body.


### overdue


- **`zammad-cli overdue`** - Find aging tickets still in new/open/pending past a threshold, weighted by priority so the worst rise to the top.


### ticket


- **`zammad-cli ticket note`** - Add an internal or partner-visible note to a ticket in one line, with correct content-type defaults.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`zammad-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`zammad-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`zammad-cli learnings list`** - Inspect taught rows
- **`zammad-cli learnings forget <query>`** - Undo a teach
- **`zammad-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`zammad-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`zammad-cli teach-pattern`** - Install a query/resource template up front
- **`zammad-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ZAMMAD_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `zammad-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
zammad-cli articles get <id>

# JSON for scripting and agents
zammad-cli articles get <id> --json
# Filter to specific fields
zammad-cli articles get <id> --json --select id,ticket_id,type_id

# Dry run  -  show the request without sending
zammad-cli articles get <id> --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
zammad-cli articles get <id> --agent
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
zammad-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `zammad-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/zammad-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\zammad-cli\config.toml` on Windows; `--home`, `ZAMMAD_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ZAMMAD_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ZAMMAD_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `ZAMMAD_API_TOKEN` | per_call | Yes | Set to your API credential. |
| `ZAMMAD_WEBHOOK_SECRET` | per_call | No | Signature secret for `webhooks register` and `webhooks listen`; overrides the `webhook_secret` file `register` stores beside `credentials.toml`. Never printed. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `zammad-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `zammad-cli doctor` to check credentials
- Verify the environment variable is set: `echo $ZAMMAD_API_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **403 Authentication required**  -  Set ZAMMAD_API_TOKEN to a valid Zammad access token (Admin → System → API → Access Tokens).
- **Requests hit the wrong host or return HTML**  -  Set ZAMMAD_URL to your instance base (no trailing slash), e.g. https://support.example.com.
- **tickets search returns ids instead of full objects**  -  The CLI passes expand=true by default; if you disabled it, re-add --expand.
- **Team-management commands look empty or stale**  -  Run `zammad-cli sync` first; escalate/feedback also read article bodies, so run `zammad-cli articles sync` after it for full coverage.
- **403 on create/update/delete**  -  Your token lacks write permission; that is expected for a read-only token.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**zammad-api-client-ruby**](https://github.com/zammad/zammad-api-client-ruby)  -  Ruby
- [**zammad_py**](https://github.com/joeirimpan/zammad_py)  -  Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
