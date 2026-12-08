# QuoteWerks MCP - install for every agent that speaks MCP

> **Security note (until this connector is reprinted).** Do not run HTTP mode
> (`--transport http`), not even on localhost. This build checks a token, but it
> predates the fix release's request size and time limits. The MCP tools can
> also make changes with your credentials. Use the default stdio transport. If
> you set up a tunnel for a remote agent, shut it down. A fix is on the way.

This page wires the QuoteWerks MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `quotewerks-mcp` directly on your machine - no
hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot / Copilot
Studio, the Gemini app) need a remote server, which msp-skills does not support
yet; see **Remote agents** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `quotewerks-cli`
and `quotewerks-mcp` on your PATH. `quotewerks-mcp` is what the agents talk to.

```bash
quotewerks-mcp --help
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
    "quotewerks": {
      "command": "quotewerks-mcp",
      "env": {
        "QUOTEWERKS_API_KEY": "<your-quotewerks_api_key>",
        "QUOTEWERKS_BASE_URL": "<your-quotewerks_base_url>",
        "QUOTEWERKS_USER_AGENT": "<your-quotewerks_user_agent>",
        "QUOTEWERKS_MCP_READ_ONLY": "1",
        "QUOTEWERKS_MCP_HTTP_TOKEN": "<your-quotewerks_mcp_http_token>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>"
      }
    }
  }
}
```

`QUOTEWERKS_MCP_READ_ONLY` is `1` in every JSON config on this page. Remove this
line only when you want the agent to make changes.

To let the agent change things in QuoteWerks, set `QUOTEWERKS_MCP_READ_ONLY` to `0` and restart your MCP host.

Only `QUOTEWERKS_API_KEY` is required; delete the lines you are not setting, but keep the read-only line. Set
`QUOTEWERKS_MCP_READ_ONLY` to exactly `1` to make the server read-only (any other value,
including `true`, leaves every tool available). The raw `tables insert`, `tables update`
and `tables delete` commands are CLI-only and never offered as MCP tools.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `quotewerks-mcp` as the
command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a
`[mcp_servers.quotewerks]` table with `command = "quotewerks-mcp"` and an `env`
table); the desktop app reads that file too.

ChatGPT on the web is a different case: see **Remote agents** below.

## GitHub Copilot (VS Code)

GitHub Copilot supports MCP in **Agent mode** (GA since VS Code 1.102, July 2025).
Two gotchas trip people up: the config file is `mcp.json` (not `settings.json`), and
the root key is **`servers`** (not `mcpServers` like Claude).

Create `.vscode/mcp.json` in your workspace (or open the Command Palette > **MCP: Open User
Configuration**) and add:

```json
{
  "servers": {
    "quotewerks": {
      "type": "stdio",
      "command": "quotewerks-mcp",
      "env": {
        "QUOTEWERKS_API_KEY": "<your-quotewerks_api_key>",
        "QUOTEWERKS_BASE_URL": "<your-quotewerks_base_url>",
        "QUOTEWERKS_USER_AGENT": "<your-quotewerks_user_agent>",
        "QUOTEWERKS_MCP_READ_ONLY": "1",
        "QUOTEWERKS_MCP_HTTP_TOKEN": "<your-quotewerks_mcp_http_token>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>"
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
    "quotewerks": {
      "command": "quotewerks-mcp",
      "env": {
        "QUOTEWERKS_API_KEY": "<your-quotewerks_api_key>",
        "QUOTEWERKS_BASE_URL": "<your-quotewerks_base_url>",
        "QUOTEWERKS_USER_AGENT": "<your-quotewerks_user_agent>",
        "QUOTEWERKS_MCP_READ_ONLY": "1",
        "QUOTEWERKS_MCP_HTTP_TOKEN": "<your-quotewerks_mcp_http_token>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>"
      }
    }
  }
}
```

Restart Gemini CLI; the QuoteWerks tools appear in its tool list. (The **Gemini app /
web** is remote-only - see the remote section below.)

---

# Remote agents (paused until this connector is reprinted)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine, so they would need `quotewerks-mcp` running in HTTP mode. Do not
run HTTP mode with this build (see the security note at the top of this page), and
do not put this server behind a tunnel or reverse proxy. If your team works in one
of those apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `quotewerks-mcp` locally (see above).

The HTTP-mode launch command is kept below for reference. It is commented out on
purpose, so pasting it does nothing:

```bash
# QUOTEWERKS_API_KEY=<value> QUOTEWERKS_BASE_URL=<value> QUOTEWERKS_USER_AGENT=<value> QUOTEWERKS_MCP_READ_ONLY=1 QUOTEWERKS_MCP_HTTP_TOKEN=<value> PRINTING_PRESS_CLIENT_PROFILE=<value> quotewerks-mcp --transport http
```

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add quotewerks --env QUOTEWERKS_MCP_READ_ONLY=1 -- quotewerks-mcp

# OpenClaw
openclaw mcp set quotewerks '{"command":"quotewerks-mcp","env":{"QUOTEWERKS_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above, including `QUOTEWERKS_MCP_READ_ONLY=1`. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `quotewerks-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
