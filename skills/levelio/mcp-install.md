# Level MCP - install for every agent that speaks MCP

> **Security note (until this connector is reprinted).** Do not put this
> connector behind the `supergateway` bridge or any other stdio-to-HTTP bridge,
> not even on localhost. The bridge adds no password, so anyone who can reach
> its port can use the MCP tools with your credentials. Use the default stdio
> transport. If you set up a bridge or a tunnel for a remote agent, shut it
> down. A fix is on the way.

This page wires the Level MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `levelio-mcp` directly on your machine - no
hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot / Copilot
Studio, the Gemini app) need a remote server, which msp-skills does not support
yet; see **Remote agents** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `levelio-cli`
and `levelio-mcp` on your PATH. `levelio-mcp` is what the agents talk to.

```bash
levelio-mcp --help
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
    "levelio": {
      "command": "levelio-mcp",
      "env": {
        "LEVELIO_BASE_URL": "https://api.level.io",
        "LEVEL_API_TOKEN": "<your-level_api_token>",
        "LEVELIO_MCP_READ_ONLY": "1",
        "LEVELIO_NO_LOCAL_DATA": "",
        "LEVELIO_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

`LEVELIO_MCP_READ_ONLY` is `1` in every JSON config on this page, so the server lists only its read-only tools. To let the agent change things in Level, set `LEVELIO_MCP_READ_ONLY` to `0` and restart your MCP host. A config that never set it keeps every tool, as before.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `levelio-mcp` as the
command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a `[mcp_servers.levelio]`
table with `command = "levelio-mcp"` and an `env` table); the desktop app reads
that file too.

ChatGPT on the web is a different case: see **Remote agents** below.

## GitHub Copilot (VS Code)

GitHub Copilot supports MCP in **Agent mode** (GA since VS Code 1.102, July 2025).
Two gotchas trip people up: the config file is `mcp.json` (not `settings.json`), and
the root key is **`servers`** (not `mcpServers` like Claude).

Create `.mcp.json` in your workspace (or open the Command Palette > **MCP: Open User
Configuration**) and add:

```json
{
  "servers": {
    "levelio": {
      "type": "stdio",
      "command": "levelio-mcp",
      "env": {
        "LEVELIO_BASE_URL": "https://api.level.io",
        "LEVEL_API_TOKEN": "<your-level_api_token>",
        "LEVELIO_MCP_READ_ONLY": "1",
        "LEVELIO_NO_LOCAL_DATA": "",
        "LEVELIO_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

Then open Copilot Chat and switch the mode dropdown to **Agent** - MCP tools are
invisible in Ask/Edit mode.

## Gemini CLI (Google)

Edit `~/.gemini/settings.json` (Gemini CLI's config) and add the same shape as
Claude Desktop:

```json
{
  "mcpServers": {
    "levelio": {
      "command": "levelio-mcp",
      "env": {
        "LEVELIO_BASE_URL": "https://api.level.io",
        "LEVEL_API_TOKEN": "<your-level_api_token>",
        "LEVELIO_MCP_READ_ONLY": "1",
        "LEVELIO_NO_LOCAL_DATA": "",
        "LEVELIO_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

Restart Gemini CLI; the Level tools appear in its tool list. (The **Gemini app /
web** is remote-only - see the remote section below.)

---

# Remote agents (paused until this connector is reprinted)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine. `levelio-mcp` speaks stdio only, so that would mean putting a
stdio-to-HTTP bridge in front of it. Do not set up a bridge with this build: it
adds no password, so anyone who can reach its port can use the MCP tools with your
credentials (see the security note at the top of this page). Do not put it behind
a tunnel or reverse proxy either. If your team works in one of those apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `levelio-mcp` locally (see above).

The bridge launch command is kept below for reference. It is commented out on
purpose, so pasting it does nothing:

```bash
# LEVELIO_MCP_READ_ONLY=1 LEVELIO_BASE_URL=<value> LEVEL_API_TOKEN=<value> npx -y supergateway --stdio "levelio-mcp" --port 7777
```

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add levelio --env LEVELIO_MCP_READ_ONLY=1 -- levelio-mcp

# OpenClaw
openclaw mcp set levelio '{"command":"levelio-mcp","env":{"LEVELIO_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `levelio-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
