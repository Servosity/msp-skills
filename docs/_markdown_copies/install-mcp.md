> For AI agents: every page on this site is listed, with links to its Markdown copy, at https://msp-skills.compoundingteams.com/llms.txt. This is the Markdown copy of https://msp-skills.compoundingteams.com/install-mcp/

# Install an MCP server (Claude Desktop, ChatGPT Desktop)

This page is for users of a desktop AI app that speaks MCP (Model Context Protocol). Claude Desktop and the ChatGPT desktop app both launch the MCP server as a local binary. ChatGPT on the web is not supported today (see below). If you use Claude Code or Codex CLI, install the Skill instead via [install-skill.md](https://msp-skills.compoundingteams.com/install-skill.md).

## What MCP gives you

MCP is the open standard that lets a desktop AI app launch a local server and call functions on it. After installing the HaloPSA MCP server, you can ask Claude Desktop "Show me my open HaloPSA tickets" and Claude calls the MCP server to get a real answer from the API. Same idea for Servosity ("Which backups are stale across my fleet?").

## What you install

One binary per skill, sitting on your PATH:

- `halopsa-mcp` for HaloPSA
- `servosity-mcp` for Servosity

The install scripts in each skill directory drop these on your PATH. The same install scripts also drop the matching CLI binary; that is fine and harmless if you only use MCP. You will not see them unless you open a terminal.

## Install in two steps

### 1. Run the install script

```bash
bash skills/halopsa/install.sh
# or
bash skills/servosity/install.sh
```

Windows:

```powershell
.\skills\halopsa\install.ps1
```

This drops `halopsa-mcp` (or `servosity-mcp`) on your PATH and prints the verify command. Re-run later to update.

### Verify a download (optional)

Every release asset (each CLI and MCP binary, and the `.mcpb` bundle) carries a GitHub build attestation. It shows that this repository's release workflow, running for the release tag, signed exactly these bytes after checking each binary against the digest its build job recorded, and that the file has not changed since. With the [GitHub CLI](https://cli.github.com):

```bash
gh attestation verify ~/.local/bin/halopsa-mcp --repo Servosity/msp-skills --signer-workflow Servosity/msp-skills/.github/workflows/release.yml
```

`--signer-workflow` limits the check to the release workflow: with `--repo` alone, an attestation from any workflow in this repository would pass. The command is one line so it runs unchanged in PowerShell. To also pin the release, add `--source-ref refs/tags/<tag>` with the tag you installed (for example `refs/tags/halopsa-v0.2.26`).

On Windows, point it at the `.exe` under `%LOCALAPPDATA%\Programs\msp-skills\`. Releases sealed before attestations were added have none, so for those the command fails with `HTTP 404: Not Found`; the `.sha256` file beside each asset still covers them.

### 2. Wire the MCP into your desktop AI

Open the per-skill `mcp-install.md` for the exact JSON snippet:

- [skills/halopsa/mcp-install.md](https://github.com/servosity/msp-skills/blob/main/skills/halopsa/mcp-install.md)
- [skills/servosity/mcp-install.md](https://github.com/servosity/msp-skills/blob/main/skills/servosity/mcp-install.md)

The two desktop apps wire MCP differently:

- **Claude Desktop:** edit `claude_desktop_config.json`, add a `mcpServers` block pointing at the local MCP binary, set the env vars for credentials, restart the app. This is the simple, supported local path.
- **ChatGPT desktop app:** open **Settings**, select **MCP servers**, add a server, choose **STDIO**, and give the local MCP binary as the command. The app shares MCP configuration with Codex CLI, so a server already in `~/.codex/config.toml` is there too ([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). ChatGPT on the web needs a remote (HTTP) server instead, and HTTP mode is paused until each connector is reprinted ([SECURITY.md](https://github.com/Servosity/msp-skills/blob/main/SECURITY.md#handling-credentials-safely)), so it is not supported today.

## Restart is required

Claude Desktop does not hot-reload its MCP config. After editing the JSON, quit Claude Desktop completely (Command-Q on macOS, right-click the tray icon on Windows) and reopen. Then ask a question that requires the API and confirm Claude reaches for the MCP tool.

## Auth

Each skill's `mcp-install.md` lists the credentials you need (HaloPSA client ID + secret + tenant, Servosity partner token, etc.) and where to get them. The MCP server reads credentials from env vars passed in the JSON config block; there is no separate credential store outside the MCP process.

## Troubleshooting

- Claude Desktop does not see the new MCP after restart: the JSON config is invalid. Open it in a JSON validator (https://jsonlint.com), fix the syntax error, save, restart Claude Desktop.
- `command not found` style error from Claude Desktop's MCP error log: the MCP binary is not on PATH for Claude Desktop. Use the full absolute path in the `command` field of the JSON config, for example `/Users/<you>/.local/bin/halopsa-mcp` on macOS or `C:\Users\<you>\AppData\Local\Programs\msp-skills\halopsa-mcp.exe` on Windows.
- `401 Unauthorized` from the MCP: credentials in the env block are wrong. Recheck against the vendor portal.

If you are not sure which agent you have, read [which-agent.md](https://msp-skills.compoundingteams.com/which-agent.md).
