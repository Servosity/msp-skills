# Backup Radar MCP - install for every agent that speaks MCP

This page wires the Backup Radar MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `backup-radar-mcp` directly on your machine -
no hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio, the Gemini app) need a remote server, which msp-skills does not
support yet; see **Web-only AI apps** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `backup-radar-cli`
and `backup-radar-mcp` on your PATH. `backup-radar-mcp` is what the agents talk to.

```bash
backup-radar-mcp --help
```

---

# Local agents (launch the binary directly)

## Claude Desktop

Edit your Claude Desktop config:

- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

Add (or merge with your existing `mcpServers` block):

```json
{
  "mcpServers": {
    "backup-radar": {
      "command": "backup-radar-mcp",
      "env": {
        "BACKUP_RADAR_API_KEY": "<your-backup_radar_api_key>",
        "BACKUP_RADAR_V2_API_KEY": "<your-backup_radar_v2_api_key>",
        "BACKUP_RADAR_BASE_URL": "",
        "BACKUP_RADAR_MCP_READ_ONLY": "1",
        "BACKUP_RADAR_NO_LOCAL_DATA": "",
        "BACKUP_RADAR_MCP_HTTP_TOKEN": "",
        "BACKUP_RADAR_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

`BACKUP_RADAR_MCP_READ_ONLY` is `1` in every JSON config on this page. Remove
this line only when you want the agent to make changes.

To let the agent change things in Backup Radar, set `BACKUP_RADAR_MCP_READ_ONLY` to `0` and restart your MCP host.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `backup-radar-mcp` as
the command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a
`[mcp_servers.backup-radar]` table with `command = "backup-radar-mcp"` and an
`env` table); the desktop app reads that file too.

ChatGPT on the web is a different case: see **Web-only AI apps** below.

## GitHub Copilot (VS Code)

GitHub Copilot supports MCP in **Agent mode** (GA since VS Code 1.102, July 2025).
Two gotchas trip people up: the config file is `mcp.json` (not `settings.json`), and
the root key is **`servers`** (not `mcpServers` like Claude).

Create `.vscode/mcp.json` in your workspace (or open the Command Palette > **MCP: Open User
Configuration**) and add:

```json
{
  "servers": {
    "backup-radar": {
      "type": "stdio",
      "command": "backup-radar-mcp",
      "env": {
        "BACKUP_RADAR_API_KEY": "<your-backup_radar_api_key>",
        "BACKUP_RADAR_V2_API_KEY": "<your-backup_radar_v2_api_key>",
        "BACKUP_RADAR_BASE_URL": "",
        "BACKUP_RADAR_MCP_READ_ONLY": "1",
        "BACKUP_RADAR_NO_LOCAL_DATA": "",
        "BACKUP_RADAR_MCP_HTTP_TOKEN": "",
        "BACKUP_RADAR_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

Then open Copilot Chat and switch the mode dropdown to **Agent** - MCP tools are
invisible in Ask/Edit mode.

## Gemini CLI (Google)

Edit `~/.gemini/settings.json` on macOS / Linux or `%USERPROFILE%\.gemini\settings.json` on Windows (Gemini CLI's config) and add the same shape as
Claude Desktop:

```json
{
  "mcpServers": {
    "backup-radar": {
      "command": "backup-radar-mcp",
      "env": {
        "BACKUP_RADAR_API_KEY": "<your-backup_radar_api_key>",
        "BACKUP_RADAR_V2_API_KEY": "<your-backup_radar_v2_api_key>",
        "BACKUP_RADAR_BASE_URL": "",
        "BACKUP_RADAR_MCP_READ_ONLY": "1",
        "BACKUP_RADAR_NO_LOCAL_DATA": "",
        "BACKUP_RADAR_MCP_HTTP_TOKEN": "",
        "BACKUP_RADAR_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

Restart Gemini CLI; the Backup Radar tools appear in its tool list. (The **Gemini app /
web** is remote-only - see the remote section below.)

---

`BACKUP_RADAR_MCP_READ_ONLY` is preset to `1` (`1`, `true` or `yes` removes every tool that writes to Backup Radar plus `sync`, `export`, `workflow_archive` and the learning-store write tools (`teach`, `teach_pattern`, `teach_lookup`, `teach_playbook`, `playbook_amend`, `learnings_confirm`, `learnings_forget`, `learnings_reject`); the remaining tools still write the local store and the learn journal). Blank values above are optional: `BACKUP_RADAR_NO_LOCAL_DATA` (`1` keeps no local copy: reads go to the API and nothing new is written to the local store), `BACKUP_RADAR_BASE_URL` (US v3 host by default; set the EU host for EU tenants), `BACKUP_RADAR_MCP_HTTP_TOKEN` (HTTP transport only), `BACKUP_RADAR_USER_AGENT` and `PRINTING_PRESS_CLIENT_PROFILE` (unused by this connector). Either API key alone is enough for its own commands; leave the other blank.

---

# Web-only AI apps (not supported yet)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine, so they need a remote server. If your team works in one of those
apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `backup-radar-mcp` locally (see above).

## HTTP mode in this build (reference)

This build's HTTP mode is documented here for reference; msp-skills does not
support a web-only AI app on it yet. Keep stdio (the default) for every local
agent above. HTTP mode serves `http://127.0.0.1:7777/mcp` by default and refuses
to start until `BACKUP_RADAR_MCP_HTTP_TOKEN` is set; every request must send
`Authorization: Bearer <token>`. Any address other than loopback also needs TLS:

```bash
export BACKUP_RADAR_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
BACKUP_RADAR_API_KEY=<value> BACKUP_RADAR_V2_API_KEY=<value> BACKUP_RADAR_MCP_READ_ONLY=1 backup-radar-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

```powershell
$env:BACKUP_RADAR_MCP_HTTP_TOKEN = -join ((1..32) | ForEach-Object { '{0:x2}' -f (Get-Random -Maximum 256) })
$env:BACKUP_RADAR_API_KEY = "<value>"; $env:BACKUP_RADAR_V2_API_KEY = "<value>"; $env:BACKUP_RADAR_MCP_READ_ONLY = "1"
$env:BACKUP_RADAR_MCP_READ_ONLY="1"; backup-radar-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

The endpoint is `https://<host>:7777/mcp`: the server answers Streamable HTTP at
`/mcp`. The server rejects any request without
`Authorization: Bearer <token>`, so every client must send that header. **Treat
the token like a password** - whoever holds it can call every tool with your
Backup Radar credentials.

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add backup-radar --env BACKUP_RADAR_MCP_READ_ONLY=1 -- backup-radar-mcp

# OpenClaw
openclaw mcp set backup-radar '{"command":"backup-radar-mcp","env":{"BACKUP_RADAR_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above, including `BACKUP_RADAR_MCP_READ_ONLY=1`. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `backup-radar-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
