# KnowBe4 MCP - install for every agent that speaks MCP

This page wires the KnowBe4 MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `knowbe4-mcp` directly on your machine - no
hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot / Copilot
Studio, the Gemini app) need a remote server, which msp-skills does not support
yet; see **Web-only AI apps** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `knowbe4-cli`
and `knowbe4-mcp` on your PATH. `knowbe4-mcp` is what the agents talk to.

```bash
knowbe4-mcp --help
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
    "knowbe4": {
      "command": "knowbe4-mcp",
      "env": {
        "KNOWBE4_API_KEY": "<your-knowbe4_api_key>",
        "KNOWBE4_BASE_URL": "<your-knowbe4_base_url>",
        "KNOWBE4_REGION": "<your-knowbe4_region>",
        "KNOWBE4_USER_EVENT_API_KEY": "<your-knowbe4_user_event_api_key>",
        "KNOWBE4_USER_EVENT_BASE_URL": "<your-knowbe4_user_event_base_url>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>",
        "KNOWBE4_MCP_READ_ONLY": "1",
        "KNOWBE4_NO_LOCAL_DATA": "<your-knowbe4_no_local_data>",
        "KNOWBE4_MCP_HTTP_TOKEN": "<your-knowbe4_mcp_http_token>",
        "KNOWBE4_USER_AGENT": "<your-knowbe4_user_agent>"
      }
    }
  }
}
```

`KNOWBE4_MCP_READ_ONLY` is `1` in every JSON config on this page, which hides
`events_create` and `events_delete`. Remove this line only when you want the agent
to push or remove custom risk events (each call still previews and sends only with
`confirm: true`).

To let the agent change things in KnowBe4, set `KNOWBE4_MCP_READ_ONLY` to `0` and restart your MCP host.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `knowbe4-mcp` as the
command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a `[mcp_servers.knowbe4]`
table with `command = "knowbe4-mcp"` and an `env` table); the desktop app reads
that file too.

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
    "knowbe4": {
      "type": "stdio",
      "command": "knowbe4-mcp",
      "env": {
        "KNOWBE4_API_KEY": "<your-knowbe4_api_key>",
        "KNOWBE4_BASE_URL": "<your-knowbe4_base_url>",
        "KNOWBE4_REGION": "<your-knowbe4_region>",
        "KNOWBE4_USER_EVENT_API_KEY": "<your-knowbe4_user_event_api_key>",
        "KNOWBE4_USER_EVENT_BASE_URL": "<your-knowbe4_user_event_base_url>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>",
        "KNOWBE4_MCP_READ_ONLY": "1",
        "KNOWBE4_NO_LOCAL_DATA": "<your-knowbe4_no_local_data>",
        "KNOWBE4_MCP_HTTP_TOKEN": "<your-knowbe4_mcp_http_token>",
        "KNOWBE4_USER_AGENT": "<your-knowbe4_user_agent>"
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
    "knowbe4": {
      "command": "knowbe4-mcp",
      "env": {
        "KNOWBE4_API_KEY": "<your-knowbe4_api_key>",
        "KNOWBE4_BASE_URL": "<your-knowbe4_base_url>",
        "KNOWBE4_REGION": "<your-knowbe4_region>",
        "KNOWBE4_USER_EVENT_API_KEY": "<your-knowbe4_user_event_api_key>",
        "KNOWBE4_USER_EVENT_BASE_URL": "<your-knowbe4_user_event_base_url>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>",
        "KNOWBE4_MCP_READ_ONLY": "1",
        "KNOWBE4_NO_LOCAL_DATA": "<your-knowbe4_no_local_data>",
        "KNOWBE4_MCP_HTTP_TOKEN": "<your-knowbe4_mcp_http_token>",
        "KNOWBE4_USER_AGENT": "<your-knowbe4_user_agent>"
      }
    }
  }
}
```

Restart Gemini CLI; the KnowBe4 tools appear in its tool list. (The **Gemini app /
web** is remote-only - see **Web-only AI apps** below.)

---

# Web-only AI apps (not supported yet)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine, so they need a remote server. If your team works in one of those
apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `knowbe4-mcp` locally (see above).

## HTTP mode in this build (reference)

This build's HTTP mode is documented here for reference; msp-skills does not
support a web-only AI app on it yet. Keep stdio (the default) for every local
agent above. HTTP mode serves `http://127.0.0.1:7777/mcp` by default and refuses
to start until `KNOWBE4_MCP_HTTP_TOKEN` is set; every request must send
`Authorization: Bearer <token>`. Any address other than loopback also needs TLS:

```bash
export KNOWBE4_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
KNOWBE4_API_KEY=<value> KNOWBE4_BASE_URL=<value> KNOWBE4_REGION=<value> KNOWBE4_USER_EVENT_API_KEY=<value> KNOWBE4_USER_EVENT_BASE_URL=<value> PRINTING_PRESS_CLIENT_PROFILE=<value> KNOWBE4_MCP_READ_ONLY=1 KNOWBE4_NO_LOCAL_DATA=<value> KNOWBE4_MCP_HTTP_TOKEN=<value> KNOWBE4_USER_AGENT=<value> knowbe4-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

The endpoint is `https://<host>:7777/mcp`: the server answers Streamable HTTP at
`/mcp` and returns 404 at the bare root. The server rejects any request without
`Authorization: Bearer <token>`, so every client must send that header. **Treat
the token like a password** - whoever holds it can call every tool with your
KnowBe4 credentials.

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add knowbe4 --env KNOWBE4_MCP_READ_ONLY=1 -- knowbe4-mcp

# OpenClaw
openclaw mcp set knowbe4 '{"command":"knowbe4-mcp","env":{"KNOWBE4_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `knowbe4-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
