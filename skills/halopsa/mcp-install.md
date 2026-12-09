# HaloPSA MCP - install for every agent that speaks MCP

> **Security note (until this connector is reprinted).** Do not run HTTP mode
> (`--transport http`), not even on localhost. This build has no password,
> listens on every network interface, and predates the browser-rebinding guard,
> so a web page you open can reach it. The MCP tools can also make changes with
> your credentials. Use the default stdio transport. If you set up a tunnel for
> a remote agent, shut it down. A fix is on the way.

This page wires the HaloPSA MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `halopsa-mcp` directly on your machine - no
hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot / Copilot
Studio, the Gemini app) need a remote server, which msp-skills does not support
yet; see **Remote agents** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `halopsa-cli`
and `halopsa-mcp` on your PATH. `halopsa-mcp` is what the agents talk to.

```bash
halopsa-mcp --help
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
    "halopsa": {
      "command": "halopsa-mcp",
      "env": {
        "HALOPSA_BASE_URL": "",
        "HALOPSA_CLIENT_ID": "<your-halopsa_client_id>",
        "HALOPSA_CLIENT_SECRET": "<your-halopsa_client_secret>",
        "HALOPSA_DOMAIN": "<your-halopsa_domain>",
        "HALOPSA_OAUTH_SCOPE": "<your-halopsa_oauth_scope>",
        "HALOPSA_SCOPE": "<your-halopsa_scope>",
        "HALOPSA_TENANT": "<your-halopsa_tenant>",
        "HALOPSA_TOKEN": "<your-halopsa_token>",
        "HALOPSA_TOKEN_URL": "",
        "HALOPSA_NO_CONFIG_WRITE": "",
        "HALOPSA_MCP_READ_ONLY": "1",
        "HALOPSA_MCP_HTTP_TOKEN": "",
        "HALOPSA_MCP_UPLOAD_ROOT": "",
        "HALOPSA_NO_LOCAL_DATA": "",
        "HALOPSA_USER_AGENT": ""
      }
    }
  }
}
```

`HALOPSA_MCP_READ_ONLY` is `1` in every JSON config on this page, so the server lists only its read-only tools. To let the agent change things in HaloPSA, set `HALOPSA_MCP_READ_ONLY` to `0` and restart your MCP host. A config that never set it keeps every tool, as before.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `halopsa-mcp` as the
command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a `[mcp_servers.halopsa]`
table with `command = "halopsa-mcp"` and an `env` table); the desktop app reads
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
    "halopsa": {
      "type": "stdio",
      "command": "halopsa-mcp",
      "env": {
        "HALOPSA_BASE_URL": "",
        "HALOPSA_CLIENT_ID": "<your-halopsa_client_id>",
        "HALOPSA_CLIENT_SECRET": "<your-halopsa_client_secret>",
        "HALOPSA_DOMAIN": "<your-halopsa_domain>",
        "HALOPSA_OAUTH_SCOPE": "<your-halopsa_oauth_scope>",
        "HALOPSA_SCOPE": "<your-halopsa_scope>",
        "HALOPSA_TENANT": "<your-halopsa_tenant>",
        "HALOPSA_TOKEN": "<your-halopsa_token>",
        "HALOPSA_TOKEN_URL": "",
        "HALOPSA_NO_CONFIG_WRITE": "",
        "HALOPSA_MCP_READ_ONLY": "1",
        "HALOPSA_MCP_HTTP_TOKEN": "",
        "HALOPSA_MCP_UPLOAD_ROOT": "",
        "HALOPSA_NO_LOCAL_DATA": "",
        "HALOPSA_USER_AGENT": ""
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
    "halopsa": {
      "command": "halopsa-mcp",
      "env": {
        "HALOPSA_BASE_URL": "",
        "HALOPSA_CLIENT_ID": "<your-halopsa_client_id>",
        "HALOPSA_CLIENT_SECRET": "<your-halopsa_client_secret>",
        "HALOPSA_DOMAIN": "<your-halopsa_domain>",
        "HALOPSA_OAUTH_SCOPE": "<your-halopsa_oauth_scope>",
        "HALOPSA_SCOPE": "<your-halopsa_scope>",
        "HALOPSA_TENANT": "<your-halopsa_tenant>",
        "HALOPSA_TOKEN": "<your-halopsa_token>",
        "HALOPSA_TOKEN_URL": "",
        "HALOPSA_NO_CONFIG_WRITE": "",
        "HALOPSA_MCP_READ_ONLY": "1",
        "HALOPSA_MCP_HTTP_TOKEN": "",
        "HALOPSA_MCP_UPLOAD_ROOT": "",
        "HALOPSA_NO_LOCAL_DATA": "",
        "HALOPSA_USER_AGENT": ""
      }
    }
  }
}
```

Restart Gemini CLI; the HaloPSA tools appear in its tool list. (The **Gemini app /
web** is remote-only - see the remote section below.)

---

# Remote agents (paused until this connector is reprinted)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine, so they would need `halopsa-mcp` running in HTTP mode. Do not run
HTTP mode with this build (see the security note at the top of this page), and do
not put this server behind a tunnel or reverse proxy. If your team works in one of
those apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `halopsa-mcp` locally (see above).

The HTTP-mode launch command is kept below for reference. It is commented out on
purpose, so pasting it does nothing:

```bash
# HALOPSA_MCP_READ_ONLY=1 HALOPSA_BASE_URL=<value> HALOPSA_CLIENT_ID=<value> HALOPSA_CLIENT_SECRET=<value> HALOPSA_DOMAIN=<value> HALOPSA_OAUTH_SCOPE=<value> HALOPSA_SCOPE=<value> HALOPSA_TENANT=<value> HALOPSA_TOKEN=<value> HALOPSA_TOKEN_URL=<value> halopsa-mcp --transport http
```

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add halopsa --env HALOPSA_MCP_READ_ONLY=1 -- halopsa-mcp

# OpenClaw
openclaw mcp set halopsa '{"command":"halopsa-mcp","env":{"HALOPSA_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

Manual install examples set `HALOPSA_MCP_READ_ONLY=1`. One-click bundles preserve the existing tool set when the setting is blank. Set `1` for read-only tools or `0` to enable confirmed writes, then restart. With `HALOPSA_MCP_UPLOAD_ROOT` blank, a confirmed `attachment.create-image` request accepts inline base64 file content. Set the variable to an existing directory to read regular files confined to it. Each file can contain up to 100 MiB decoded. The HTTP transport also limits the entire encoded request to 4 MiB. Leave `PRINTING_PRESS_CLIENT_PROFILE` blank until this connector supports tenant identity verification.

## Troubleshooting

- `halopsa-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).

## Request discovery

The endpoint search tool returns `params_schema` alongside each result. Read its
`properties` and `required` fields before calling the executor. `x-location` identifies
where an input is sent; `x-wire-name`, when present, names its API parameter.
Keep JSON body key capitalization and nested objects exactly as shown. Known enum
values are included in the schema and can be used as search terms.
