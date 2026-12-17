# Cisco Umbrella MCP - install for every agent that speaks MCP

This page wires the Cisco Umbrella MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, GitHub Copilot, Gemini CLI)
launch `cisco-umbrella-mcp` directly on your machine - no hosting. *Remote* agents (ChatGPT,
Microsoft 365 Copilot / Copilot Studio, the Gemini app) only talk to an HTTPS
endpoint; see **Remote agents** below for what this build supports.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `cisco-umbrella-cli`
and `cisco-umbrella-mcp` on your PATH. `cisco-umbrella-mcp` is what the agents talk to.

```bash
cisco-umbrella-mcp --help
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
    "cisco-umbrella": {
      "command": "cisco-umbrella-mcp",
      "env": {
        "CISCO_UMBRELLA_API_KEY": "<your-cisco_umbrella_api_key>",
        "CISCO_UMBRELLA_API_SECRET": "<your-cisco_umbrella_api_secret>",
        "CISCO_UMBRELLA_ORG_ID": "<your-cisco_umbrella_org_id>",
        "CISCO_UMBRELLA_BASE_URL": "<your-cisco_umbrella_base_url>",
        "CISCO_UMBRELLA_TOKEN_URL": "<your-cisco_umbrella_token_url>",
        "CISCO_UMBRELLA_OAUTH_SCOPE": "<your-cisco_umbrella_oauth_scope>",
        "CISCO_UMBRELLA_MCP_READ_ONLY": "1",
        "CISCO_UMBRELLA_NO_LOCAL_DATA": "<your-cisco_umbrella_no_local_data>",
        "CISCO_UMBRELLA_MCP_HTTP_TOKEN": "<your-cisco_umbrella_mcp_http_token>",
        "CISCO_UMBRELLA_MCP_UPLOAD_ROOT": "<your-cisco_umbrella_mcp_upload_root>",
        "CISCO_UMBRELLA_USER_AGENT": "<your-cisco_umbrella_user_agent>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>"
      }
    }
  }
}
```

`CISCO_UMBRELLA_MCP_READ_ONLY` is `1` in every JSON config on this page, so the server lists only its read-only tools. To let the agent change things in Cisco Umbrella, set `CISCO_UMBRELLA_MCP_READ_ONLY` to `0` and restart your MCP host. A config that never set it keeps every tool, as before.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## GitHub Copilot (VS Code)

GitHub Copilot supports MCP in **Agent mode** (GA since VS Code 1.102, July 2025).
Two gotchas trip people up: the config file is `mcp.json` (not `settings.json`), and
the root key is **`servers`** (not `mcpServers` like Claude).

Create `.vscode/mcp.json` in your workspace (or open the Command Palette > **MCP: Open User
Configuration**) and add:

```json
{
  "servers": {
    "cisco-umbrella": {
      "type": "stdio",
      "command": "cisco-umbrella-mcp",
      "env": {
        "CISCO_UMBRELLA_API_KEY": "<your-cisco_umbrella_api_key>",
        "CISCO_UMBRELLA_API_SECRET": "<your-cisco_umbrella_api_secret>",
        "CISCO_UMBRELLA_ORG_ID": "<your-cisco_umbrella_org_id>",
        "CISCO_UMBRELLA_BASE_URL": "<your-cisco_umbrella_base_url>",
        "CISCO_UMBRELLA_TOKEN_URL": "<your-cisco_umbrella_token_url>",
        "CISCO_UMBRELLA_OAUTH_SCOPE": "<your-cisco_umbrella_oauth_scope>",
        "CISCO_UMBRELLA_MCP_READ_ONLY": "1",
        "CISCO_UMBRELLA_NO_LOCAL_DATA": "<your-cisco_umbrella_no_local_data>",
        "CISCO_UMBRELLA_MCP_HTTP_TOKEN": "<your-cisco_umbrella_mcp_http_token>",
        "CISCO_UMBRELLA_MCP_UPLOAD_ROOT": "<your-cisco_umbrella_mcp_upload_root>",
        "CISCO_UMBRELLA_USER_AGENT": "<your-cisco_umbrella_user_agent>",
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
    "cisco-umbrella": {
      "command": "cisco-umbrella-mcp",
      "env": {
        "CISCO_UMBRELLA_API_KEY": "<your-cisco_umbrella_api_key>",
        "CISCO_UMBRELLA_API_SECRET": "<your-cisco_umbrella_api_secret>",
        "CISCO_UMBRELLA_ORG_ID": "<your-cisco_umbrella_org_id>",
        "CISCO_UMBRELLA_BASE_URL": "<your-cisco_umbrella_base_url>",
        "CISCO_UMBRELLA_TOKEN_URL": "<your-cisco_umbrella_token_url>",
        "CISCO_UMBRELLA_OAUTH_SCOPE": "<your-cisco_umbrella_oauth_scope>",
        "CISCO_UMBRELLA_MCP_READ_ONLY": "1",
        "CISCO_UMBRELLA_NO_LOCAL_DATA": "<your-cisco_umbrella_no_local_data>",
        "CISCO_UMBRELLA_MCP_HTTP_TOKEN": "<your-cisco_umbrella_mcp_http_token>",
        "CISCO_UMBRELLA_MCP_UPLOAD_ROOT": "<your-cisco_umbrella_mcp_upload_root>",
        "CISCO_UMBRELLA_USER_AGENT": "<your-cisco_umbrella_user_agent>",
        "PRINTING_PRESS_CLIENT_PROFILE": "<your-printing_press_client_profile>"
      }
    }
  }
}
```

Restart Gemini CLI; the Cisco Umbrella tools appear in its tool list. (The **Gemini app /
web** is remote-only - see the remote section below.)

---

# Remote agents (host the binary over HTTPS first)

Remote agents need `cisco-umbrella-mcp` reachable over **HTTPS** with a bearer token. Keep
stdio (the default) for every local agent. HTTP mode serves
`http://127.0.0.1:7777/mcp` by default and refuses to start until `CISCO_UMBRELLA_MCP_HTTP_TOKEN` is
set; every request must send `Authorization: Bearer <token>`. Any address other
than loopback also needs TLS:

```bash
export CISCO_UMBRELLA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
CISCO_UMBRELLA_API_KEY=<value> CISCO_UMBRELLA_API_SECRET=<value> CISCO_UMBRELLA_ORG_ID=<value> CISCO_UMBRELLA_BASE_URL=<value> CISCO_UMBRELLA_TOKEN_URL=<value> CISCO_UMBRELLA_OAUTH_SCOPE=<value> CISCO_UMBRELLA_MCP_READ_ONLY=1 CISCO_UMBRELLA_NO_LOCAL_DATA=<value> CISCO_UMBRELLA_MCP_UPLOAD_ROOT=<value> CISCO_UMBRELLA_USER_AGENT=<value> PRINTING_PRESS_CLIENT_PROFILE=<value> cisco-umbrella-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

The endpoint is `https://<host>:7777/mcp`: the server answers Streamable HTTP at
`/mcp` and returns 404 at the bare root. The server rejects any request without
`Authorization: Bearer <token>`, so a remote agent works only if its connector
settings can send that header; check yours first. **Treat the token like a password** -
whoever holds it can call every tool with your Cisco Umbrella credentials.

## ChatGPT (Developer Mode)

In ChatGPT (Pro, Plus, Team, Business, Enterprise, or Education - **not** Free):
Settings > Apps > Advanced > **Developer mode**, then create a custom connector
pointing at your HTTPS endpoint, if its authentication settings can send the bearer
token (see above).

Official OpenAI guidance (beta, plan-dependent): https://help.openai.com/en/articles/12584461-developer-mode-and-mcp-apps-in-chatgpt-beta

## Microsoft 365 Copilot / Copilot Studio

**Honest heads-up:** there is no local path. Microsoft 365 Copilot, Copilot Studio,
and Security Copilot all consume MCP over **remote Streamable-HTTP only** - the local
`cisco-umbrella-mcp` you installed is not enough on its own. You also need a **Copilot Studio
license** and a **tenant admin** to enable it. This is a build-and-host task, not a
self-serve install.

Once `cisco-umbrella-mcp` is hosted over HTTPS (above), the lowest-code route:

1. In **Copilot Studio**, open your agent > **Tools** > **Add a tool** > **Model
   Context Protocol**.
2. Enter a **Server name**, the **Server URL** (your HTTPS endpoint), and auth.
   The server needs `Authorization: Bearer <token>` on every request, so this
   works only if the auth option you pick sends it. Copilot Studio builds the Power
   Platform connector behind the scenes; generative orchestration must be **on**.
3. Publish the agent into Microsoft 365 Copilot.

Alternative (dev-ish): build a **declarative agent** with the Microsoft 365 Agents
Toolkit in VS Code (**Add an Action > Start with an MCP Server**, point at the remote
URL), then sideload - requires admin-enabled Custom App Upload + Copilot Access.

Microsoft docs: https://learn.microsoft.com/en-us/microsoft-copilot-studio/agent-extend-action-mcp

## Gemini app / web (Google)

Same remote pattern as ChatGPT - point Gemini's connector at your hosted HTTPS
endpoint, if it can send the bearer token. For a local, no-hosting path on Google, use
**Gemini CLI** (above) instead.

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add cisco-umbrella --env CISCO_UMBRELLA_MCP_READ_ONLY=1 -- cisco-umbrella-mcp

# OpenClaw
openclaw mcp set cisco-umbrella '{"command":"cisco-umbrella-mcp","env":{"CISCO_UMBRELLA_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `cisco-umbrella-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
