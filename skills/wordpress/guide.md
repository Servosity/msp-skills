# WordPress CLI

Publish and manage WordPress pages, posts, media, and taxonomies via the REST API  -  built for AI agents authoring landing pages with on-page SEO.

Created by [@DamienStevens](https://github.com/DamienStevens) (Damien Stevens).

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `wordpress-cli` and `wordpress-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/wordpress-v0.1.13/skills/wordpress/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/wordpress-v0.1.13/skills/wordpress/install.ps1 | iex
   ```
3. Verify: `wordpress-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=wordpress). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/wordpress --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/wordpress --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `wordpress-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the wordpress skill from https://github.com/Servosity/msp-skills/tree/main/skills/wordpress. The skill defines how its required CLI (`wordpress-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=wordpress).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `WORDPRESS_BASIC_AUTH` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. A bundle carries the five platform binaries the builder downloads - macOS (`darwin-arm64`, `darwin-amd64`), Linux (`linux-arm64`, `linux-amd64`) and Windows (`windows-amd64`). Windows on ARM is released as a standalone binary but is not bundled, so use the manual config below there.

> **Claude Desktop bundle:** the `.mcpb` launches on macOS (Intel and Apple Silicon), Windows x64 and Linux x64. Every tool shells out to the companion `wordpress-cli`. Releases cut from 2026-09-18 on ship that CLI inside the bundle; older bundles contain only the MCP server, so if yours lacks the companion, run the installer above first (or set `WORDPRESS_CLI_PATH` to an existing binary). Details: [#331](https://github.com/Servosity/msp-skills/issues/331).

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/wordpress-v0.1.13/skills/wordpress/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/wordpress-v0.1.13/skills/wordpress/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`%APPDATA%\Claude\claude_desktop_config.json` on Windows, `~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "wordpress": {
      "command": "wordpress-mcp",
      "env": {
        "WORDPRESS_BASIC_AUTH": "<your-key>"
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

Get your API key from your API provider's developer portal. The key typically looks like a long alphanumeric string.

```bash
export WORDPRESS_BASIC_AUTH="<paste-your-key>"
```
To persist credentials, use `echo "$TOKEN" | wordpress-cli auth set-token`. Stored secrets live in `credentials.toml` under the data directory, not in `config.toml`.

### 3. Verify Setup

```bash
wordpress-cli doctor
```

This checks your configuration and credentials.

### 4. Try Your First Command

```bash
wordpress-cli categories list
```

## Usage

Run `wordpress-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `WORDPRESS_CONFIG_DIR`, `WORDPRESS_DATA_DIR`, `WORDPRESS_STATE_DIR`, or `WORDPRESS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `WORDPRESS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export WORDPRESS_HOME=/srv/wordpress
wordpress-cli doctor
```

On Windows (PowerShell):

```powershell
$env:WORDPRESS_HOME = "C:\ProgramData\wordpress"
wordpress-cli doctor
```

Under `WORDPRESS_HOME=/srv/wordpress`, the four dirs resolve to `/srv/wordpress/config`, `/srv/wordpress/data`, `/srv/wordpress/state`, and `/srv/wordpress/cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "wordpress": {
      "command": "wordpress-mcp",
      "env": {
        "WORDPRESS_HOME": "/srv/wordpress"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `WORDPRESS_DATA_DIR` overrides an explicit `--home` for that kind. Use `WORDPRESS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `WORDPRESS_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `wordpress-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

## Commands

### categories

List, read, and create post categories

- **`wordpress-cli categories create`** - Create a category
- **`wordpress-cli categories get`** - Get one category
- **`wordpress-cli categories list`** - List categories

### media

Upload, list, read, update, and delete media library items (images, video, audio, PDF)

- **`wordpress-cli media upload`** - Upload an image, video, audio, or document and return its media id
- **`wordpress-cli media delete`** - Delete a media item
- **`wordpress-cli media get`** - Get one media item by id
- **`wordpress-cli media list`** - List media library items
- **`wordpress-cli media update`** - Update media metadata (title, alt text, caption)

### pages

Create, read, update, delete WordPress pages  -  the primary landing-page surface

- **`wordpress-cli pages create`** - Create a page  -  pass full HTML content, optionally a blank/canvas template and SEO meta
- **`wordpress-cli pages delete`** - Delete a page (trash, or force-delete)
- **`wordpress-cli pages get`** - Get one page by id
- **`wordpress-cli pages list`** - List pages (filter by status, search, slug, parent)
- **`wordpress-cli pages update`** - Update a page (WordPress accepts POST for updates)

### posts

Create, read, update, delete blog posts with categories and tags

- **`wordpress-cli posts create`** - Create a post
- **`wordpress-cli posts delete`** - Delete a post
- **`wordpress-cli posts get`** - Get one post by id
- **`wordpress-cli posts list`** - List posts
- **`wordpress-cli posts update`** - Update a post

### settings

Read and update site-level settings (limited; requires admin auth)

- **`wordpress-cli settings get`** - Get site settings
- **`wordpress-cli settings update`** - Update site settings

### tags

List, read, and create post tags

- **`wordpress-cli tags create`** - Create a tag
- **`wordpress-cli tags get`** - Get one tag
- **`wordpress-cli tags list`** - List tags

### users

List and read users (for author assignment)

- **`wordpress-cli users get`** - Get one user by id
- **`wordpress-cli users list`** - List users


### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`wordpress-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`wordpress-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`wordpress-cli learnings list`** - Inspect taught rows
- **`wordpress-cli learnings forget <query>`** - Undo a teach
- **`wordpress-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`wordpress-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`wordpress-cli teach-pattern`** - Install a query/resource template up front
- **`wordpress-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `WORDPRESS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `wordpress-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
wordpress-cli categories list

# JSON for scripting and agents
wordpress-cli categories list --json
# Filter to specific fields
wordpress-cli categories list --json --select id,name,slug

# Dry run  -  show the request without sending
wordpress-cli categories list --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
wordpress-cli categories list --agent
```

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
wordpress-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `wordpress-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/wordpress-cli/config.toml` (`%USERPROFILE%\.config\wordpress-cli\config.toml` on Windows); `--home`, `WORDPRESS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `WORDPRESS_BASIC_AUTH` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `wordpress-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `wordpress-cli doctor` to check credentials
- Verify the environment variable is set: `echo $WORDPRESS_BASIC_AUTH`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
