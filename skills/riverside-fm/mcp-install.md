# Riverside MCP - install for every agent that speaks MCP

This page wires the Riverside MCP server into any MCP client. If you use Claude
Code, Codex CLI, or Cowork, install the Skill instead (see [README.md](./README.md)) -
it's simpler. Everyone else: pick your agent below.

**Two install classes.** *Local* agents (Claude Desktop, the ChatGPT desktop app,
GitHub Copilot, Gemini CLI) launch `riverside-fm-mcp` directly on your machine -
no hosting. *Web-only* AI apps (ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio, the Gemini app) need a remote server, which msp-skills does not
support yet; see **Web-only AI apps** below.

## Prerequisite: install the MCP binary

Run the install command from [README.md](./README.md). It drops both `riverside-fm-cli`
and `riverside-fm-mcp` on your PATH. `riverside-fm-mcp` is what the agents talk to.

```bash
riverside-fm-mcp --help
```

Every variable in the `env` blocks below is optional and can stay blank. There is
no API key: run `riverside-fm-cli auth login --chrome` on this machine first.

| Variable | Set it when |
| --- | --- |
| `RIVERSIDE_FM_MCP_READ_ONLY` | You want a read-only server: exactly `1` hides `compute_per_speaker_talktime_stats` and every tool that writes the local learning store (`teach`, `teach-pattern`, `teach-lookup`, `teach-playbook`, `playbook amend`, `learnings confirm`, `learnings forget`, and `learnings reject`). No tool changes anything in your Riverside account either way. `true` or `yes` are ignored. |
| `RIVERSIDE_FM_NO_LOCAL_DATA` | You want no local copy of Riverside data: exactly `1` sends every read to the API, turns the response cache off, and writes nothing new to the local store. |
| `RIVERSIDE_FM_NO_CONFIG_WRITE` | You keep credentials off disk: the rotated session cookie stays in memory for the run. See [guide.md](./guide.md). |
| `RIVERSIDE_FM_MCP_HTTP_TOKEN` | You run the server with `--transport http` (the reference section below). At least 32 characters. |
| `RIVERSIDE_FM_BASE_URL`, `RIVERSIDE_FM_SKIP_TLS_VERIFY`, `RIVERSIDE_FM_USER_AGENT`, `PRINTING_PRESS_CLIENT_PROFILE` | Testing against a mock server or overriding the User-Agent; `PRINTING_PRESS_CLIENT_PROFILE` has no effect unless you saved a client profile. Leave blank (the base URL keeps its default). |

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
    "riverside-fm": {
      "command": "riverside-fm-mcp",
      "env": {
        "RIVERSIDE_FM_BASE_URL": "https://riverside.com",
        "RIVERSIDE_FM_NO_CONFIG_WRITE": "",
        "RIVERSIDE_FM_MCP_READ_ONLY": "1",
        "RIVERSIDE_FM_NO_LOCAL_DATA": "",
        "RIVERSIDE_FM_MCP_HTTP_TOKEN": "",
        "RIVERSIDE_FM_SKIP_TLS_VERIFY": "",
        "RIVERSIDE_FM_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

`RIVERSIDE_FM_MCP_READ_ONLY` is `1` in every JSON config on this page, so the server lists only its read-only tools. To let the agent change things in Riverside, set `RIVERSIDE_FM_MCP_READ_ONLY` to `0` and restart your MCP host. A config that never set it keeps every tool, as before.

Quit Claude Desktop completely and reopen, then ask a question that needs the API.

## ChatGPT desktop app (OpenAI)

The ChatGPT desktop app runs MCP servers locally (STDIO) and shares MCP
configuration with Codex on the same machine
([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Open **Settings**, select
**MCP servers**, add a server, choose **STDIO**, and give `riverside-fm-mcp` as
the command (its full path if the app can't find it). The server reads the same
environment variables as the Claude Desktop block above. To keep them in a file,
add the server once to Codex's `~/.codex/config.toml` (a
`[mcp_servers.riverside-fm]` table with `command = "riverside-fm-mcp"` and an
`env` table); the desktop app reads that file too.

ChatGPT on the web is a different case: see **Web-only AI apps** below.

## GitHub Copilot (VS Code)

GitHub Copilot supports MCP in **Agent mode** (GA since VS Code 1.102, July 2025).
Two gotchas trip people up: the config file is `mcp.json` (not `settings.json`), and
the root key is **`servers`** (not `mcpServers` like Claude).

Create `.mcp.json` in your workspace (or open the Command Palette > **MCP: Open User
Configuration**) and add:

```json
{
  "servers": {
    "riverside-fm": {
      "type": "stdio",
      "command": "riverside-fm-mcp",
      "env": {
        "RIVERSIDE_FM_BASE_URL": "https://riverside.com",
        "RIVERSIDE_FM_NO_CONFIG_WRITE": "",
        "RIVERSIDE_FM_MCP_READ_ONLY": "1",
        "RIVERSIDE_FM_NO_LOCAL_DATA": "",
        "RIVERSIDE_FM_MCP_HTTP_TOKEN": "",
        "RIVERSIDE_FM_SKIP_TLS_VERIFY": "",
        "RIVERSIDE_FM_USER_AGENT": "",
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
    "riverside-fm": {
      "command": "riverside-fm-mcp",
      "env": {
        "RIVERSIDE_FM_BASE_URL": "https://riverside.com",
        "RIVERSIDE_FM_NO_CONFIG_WRITE": "",
        "RIVERSIDE_FM_MCP_READ_ONLY": "1",
        "RIVERSIDE_FM_NO_LOCAL_DATA": "",
        "RIVERSIDE_FM_MCP_HTTP_TOKEN": "",
        "RIVERSIDE_FM_SKIP_TLS_VERIFY": "",
        "RIVERSIDE_FM_USER_AGENT": "",
        "PRINTING_PRESS_CLIENT_PROFILE": ""
      }
    }
  }
}
```

Restart Gemini CLI; the Riverside tools appear in its tool list. (The **Gemini app /
web** is remote-only - see **Web-only AI apps** below.)

---

# Web-only AI apps (not supported yet)

**Not supported by msp-skills yet.** ChatGPT on the web, Microsoft 365 Copilot /
Copilot Studio and the Gemini app reach MCP servers at a web address, not programs
on your machine, so they need a remote server. If your team works in one of those
apps, a
[hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick)
is the better pick; check that your AI app is on the gateway's setup list. The
ChatGPT desktop app is different: it runs `riverside-fm-mcp` locally (see above).

## HTTP mode in this build (reference)

This build's HTTP mode is documented here for reference; msp-skills does not
support a web-only AI app on it yet. Keep stdio (the default) for every local
agent above. HTTP mode serves `http://127.0.0.1:7777/mcp` by default and refuses
to start until `RIVERSIDE_FM_MCP_HTTP_TOKEN` is set to at least 32 characters;
every request must send `Authorization: Bearer <token>`. Any address other than
loopback also needs TLS. `RIVERSIDE_FM_MCP_READ_ONLY=1` is strongly recommended
for anything reachable from outside your machine:

```bash
export RIVERSIDE_FM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
RIVERSIDE_FM_MCP_READ_ONLY=1 riverside-fm-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

```powershell
$env:RIVERSIDE_FM_MCP_HTTP_TOKEN = -join ((1..32) | ForEach-Object { '{0:x2}' -f (Get-Random -Maximum 256) })
$env:RIVERSIDE_FM_MCP_READ_ONLY = "1"
$env:RIVERSIDE_FM_MCP_READ_ONLY="1"; riverside-fm-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem> --tls-key <key.pem>
```

The endpoint is `https://<host>:7777/mcp`. **Treat the token like a password** -
whoever holds it can call every tool with your Riverside session.

---

# Skill-native agents

[Hermes](https://hermes-agent.nousresearch.com) and OpenClaw read this skill's
`SKILL.md` directly, and both also speak MCP. Register the server directly:

```bash
# Hermes (also supports `hermes skills install ...` - see README.md)
hermes mcp add riverside-fm --env RIVERSIDE_FM_MCP_READ_ONLY=1 -- riverside-fm-mcp

# OpenClaw
openclaw mcp set riverside-fm '{"command":"riverside-fm-mcp","env":{"RIVERSIDE_FM_MCP_READ_ONLY":"1"}}'
```

Same env vars as the blocks above. For the Skill-install path (no MCP wiring), see
the "Install for Hermes" / "Install for OpenClaw" sections in [README.md](./README.md).

For the simplest path overall, use Claude Desktop or the Claude Code / Codex Skill.

## Troubleshooting

- `riverside-fm-mcp: command not found`: the install dir is not on your PATH (the
  installer prints the line to add).
- Claude Desktop does not see the MCP after restart: the JSON config has a syntax
  error. Validate it, fix, restart.

For the full CLI command reference, see [guide.md](./guide.md).
