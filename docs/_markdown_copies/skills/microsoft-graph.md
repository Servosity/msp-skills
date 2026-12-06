> For AI agents: every page on this site is listed, with links to its Markdown copy, at https://msp-skills.compoundingteams.com/llms.txt. This is the Markdown copy of https://msp-skills.compoundingteams.com/skills/microsoft-graph/

# The Microsoft Graph MCP Server - free, local, built for MSPs

> Independent, open source, inspectable. Every line of code is on GitHub
> under Apache-2.0 - built for the MSP community, vendor-neutral by design.
> Not affiliated with, endorsed by, or sponsored by Microsoft Corporation.

**Passes all 4 mechanical gates** (build · command-surface · claims · install). Awaiting its first MSP receipt - [be the first, 60 seconds →](https://msp-skills.compoundingteams.com/verified/#receipt).

Yes - there is an MCP server for Microsoft Graph. It's free, open source, and runs on your own machine, so your client data stays local unless you route it somewhere yourself. It connects Microsoft Graph to Claude, ChatGPT, Copilot, or any MCP-capable agent, and installs in about 60 seconds.

Microsoft retires the Graph CLI (mgc) on August 28, 2026 and points admins at the heavier PowerShell SDK. This is the lightweight successor: one cross-platform binary, no .NET or PowerShell runtime. Ask your AI "which M365 licenses are we wasting," "who holds privileged admin right now," or "what's new in Defender since yesterday," and get cross-tenant answers computed offline from a local SQLite mirror - one query instead of CSV exports and portal tab-hopping.

New to the term? An **MCP server** is the same thing ChatGPT calls an app or connector, Claude on the web calls a connector, and Claude Code calls a Skill. [One thing, many names →](https://msp-skills.compoundingteams.com/what-is-an-mcp-server.md)

[Install in 60s →](https://msp-skills.compoundingteams.com/skills/microsoft-graph/#install)   [View on GitHub →](https://github.com/servosity/msp-skills/tree/main/skills/microsoft-graph)

## Instead of clicking through Microsoft Graph, just ask

**Instead of** Exporting subscribedSku CSVs from the M365 admin center and reconciling assigned-versus-used seats in a spreadsheet to find license spend you can reclaim at renewal
**just ask:** *"Which M365 licenses are we paying for but not using?"*
Your agent runs: `microsoft-graph-cli licenses waste --agent`

**Instead of** Clicking through Entra > Roles and administrators, opening each privileged role, and reading its members one role at a time to see who can administer the tenant
**just ask:** *"Who holds global admin or other privileged roles right now?"*
Your agent runs: `microsoft-graph-cli admins audit --agent`

**Instead of** Paging through the Defender portal every morning to work out which alerts are new and still open since yesterday
**just ask:** *"What security alerts are new and still open since yesterday?"*
Your agent runs: `microsoft-graph-cli security triage --since 24h --agent`

## See it in 30 seconds

[Watch the 30-second demo](https://msp-skills.compoundingteams.com/assets/video/microsoft-graph/demo-30s.mp4)

Demo data is simulated. Every command shown exists in the real CLI.

## What it does

| Question your MSP keeps asking | Command your agent runs |
| --- | --- |
| Which SKUs are we paying for but not fully using, ranked by wasted seats? | `microsoft-graph-cli licenses waste --agent` |
| Which disabled or guest accounts still hold a paid license? | `microsoft-graph-cli licenses orphans --json` |
| Who exactly is consuming one specific SKU before I reclaim seats? | `microsoft-graph-cli licenses map "ENTERPRISEPACK" --agent` |
| Who holds a privileged directory role right now, and which holders are guest or disabled? | `microsoft-graph-cli admins audit --agent` |
| What open security alerts are new since yesterday, by severity and source? | `microsoft-graph-cli security triage --since 24h --agent` |
| Which Intune devices are non-compliant, unencrypted, or stale this month? | `microsoft-graph-cli managed-devices drift --days 30 --agent` |
| Which groups are ownerless, empty, or guest-heavy across the tenant? | `microsoft-graph-cli groups risk --agent` |
| Which third-party apps have been consented into the tenant, and which are over-privileged, admin-consented, or user-consented shadow IT? | `microsoft-graph-cli apps consent --agent` |
| Where does this tenant stand overall - users, license waste, admins, alerts, device drift? | `microsoft-graph-cli tenant snapshot --agent` |
| Which Teams Phone numbers does the tenant hold, and which are unassigned? | `microsoft-graph-cli phone-numbers list --agent` |
| Which users have Enterprise Voice on, with which numbers and Teams policies? | `microsoft-graph-cli teams-users list --filter 'isEnterpriseVoiceEnabled eq true' --agent` |

Full command reference at [github.com/servosity/msp-skills/blob/main/skills/microsoft-graph/guide.md](https://github.com/servosity/msp-skills/blob/main/skills/microsoft-graph/guide.md).

## What makes this one different

Most Microsoft Graph integrations and MCP servers proxy each question into a live Graph call - fine for one record, but a tenant-wide question becomes a paginate-and-join dance the AI burns context on, and Graph throttles the bulk reads those questions need. This skill pulls the MSP-relevant surface into a local SQLite mirror, so the cross-entity answers - license waste, orphaned SKUs, privileged-access audit, device drift, tenant snapshot - become one local join: instant, offline, and the AI sees the answer, not pages of raw Graph JSON.

It is the lightweight replacement for the retiring mgc rather than a competitor to the platform: the M365 admin center, Entra, Defender, and Intune portals stay best for in-console workflows and writes, while this skill brings the read-and-report core to whichever AI agent you already use - as one cross-platform binary with no .NET or PowerShell runtime - and answers the cross-entity questions no single portal screen composes.

## The pain this closes

- Microsoft is retiring the Microsoft Graph CLI (mgc) on August 28, 2026 - deprecated since September 2025, no new features, security fixes only - and steering everyone to the PowerShell SDK (Microsoft 365 Developer Blog, "Microsoft Graph CLI retirement"). MSPs who scripted tenant reporting on a lightweight cross-platform binary now face a heavier .NET/PowerShell dependency on every machine that runs it.
- The questions an MSP actually asks about a tenant - how much license spend is recoverable, who holds admin, which devices are drifting out of compliance - span multiple Graph entities, and no single Graph endpoint returns them. The admin center and Defender/Intune portals answer one object at a time, so each question becomes a CSV export plus a spreadsheet join or a click-path across modules.
- Microsoft Graph throttles bulk reads and paginates everything behind @odata.nextLink, so any script that wants a tenant-wide view - all users with their licenses, every privileged role with its members - has to fetch, page, cache, and join locally rather than ask the API for the answer directly.

## Install

Works in any of these agents - pick yours:

| Agent | Quick install |
| --- | --- |
| **Claude Desktop** | [Step-by-step →](https://msp-skills.compoundingteams.com/integrations/claude-desktop.md) |
| **ChatGPT** (desktop app) | [Step-by-step →](https://msp-skills.compoundingteams.com/integrations/chatgpt.md) |
| **Claude Code** | [Step-by-step →](https://msp-skills.compoundingteams.com/integrations/claude-code.md) |
| **Codex CLI** | [Step-by-step →](https://msp-skills.compoundingteams.com/integrations/codex.md) |
| Cursor, Windsurf, Cline, Continue, Zed, Copilot, Gemini, Hermes, OpenClaw | [Which agent? →](https://msp-skills.compoundingteams.com/which-agent.md) |

**Quickest path** for everyone else (terminal):

**macOS / Linux:**

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/servosity/msp-skills/microsoft-graph-v0.2.12/skills/microsoft-graph/install.sh)
```

**Windows (PowerShell):**

```powershell
iwr -useb https://raw.githubusercontent.com/servosity/msp-skills/microsoft-graph-v0.2.12/skills/microsoft-graph/install.ps1 | iex
```

After install, authenticate once with your Microsoft Graph credentials, then verify with `microsoft-graph-cli --version`.

## Safety model

| Tier | Examples | Recommended agent policy |
| --- | --- | --- |
| Read | microsoft-graph-cli licenses waste --agent; microsoft-graph-cli admins audit --agent; microsoft-graph-cli apps consent --agent; microsoft-graph-cli security triage --since 24h --agent; microsoft-graph-cli managed-devices drift --days 30 --agent; microsoft-graph-cli groups risk --agent; microsoft-graph-cli tenant snapshot --agent; microsoft-graph-cli users list --top 50 --agent; microsoft-graph-cli phone-numbers list --agent; microsoft-graph-cli teams-users list --agent; microsoft-graph-cli pull; microsoft-graph-cli search "disk full" | Allow |
| Sensitive read (own tenant only) | microsoft-graph-cli transcripts list --meeting '<meeting-id>' --agent; microsoft-graph-cli transcripts download --meeting '<meeting-id>' --transcript '<transcript-id>' - meeting content, refused for any tenant but MICROSOFT_GRAPH_HOME_TENANT, never stored | Allow only for your own meetings; MICROSOFT_GRAPH_MCP_NO_TRANSCRIPTS=1 switches them off for MCP |
| Local writes | microsoft-graph-cli auth login; microsoft-graph-cli profile save; microsoft-graph-cli local-data purge --yes - change only this machine's credential file, profiles, learn store or local data | Allow |
| Tenant writes | None - no command creates, changes or deletes anything in your tenant | Not applicable |

The skill drives the microsoft-graph-cli and microsoft-graph-mcp binaries, authenticating with a MICROSOFT_GRAPH_TOKEN from the environment or the 0600 credentials file `auth login` writes - never logged, and sent only to the Microsoft Graph API. No command writes to your tenant: users, groups, directory roles, licenses, devices, managed devices, security alerts and incidents, third-party app consent (`apps consent`), Teams Phone numbers and user voice settings, and the cross-entity analytics only read. Teams meeting transcripts are read in your own tenant only and never stored. The strongest control is the scope of the token you mint - grant read-only Graph scopes and the CLI can only read. Full details in [governance.md](https://github.com/servosity/msp-skills/blob/main/skills/microsoft-graph/governance.md).

## Frequently asked questions

### Is there an MCP server for Microsoft Graph?

Yes - this one. A free, open source MCP server and Claude Code Skill for Microsoft Graph, built for MSPs. It runs locally on your machine, works with Claude, ChatGPT, Copilot, and any MCP-capable agent, and installs in about 60 seconds.

### Is the Microsoft Graph MCP server safe for client data?

Yes, by design - and the exceptions are ones you switch on yourself. The CLI, the MCP server, and any local data mirror run on your own machine, and nothing is sent to MSP Skills or any third party unless you ask for it. Three paths can move data off the machine, all opt-in: `--deliver webhook:<url>` posts a command's output to a URL you name; `MICROSOFT_GRAPH_FEEDBACK_AUTO_SEND=true` posts feedback you typed to the URL in `MICROSOFT_GRAPH_FEEDBACK_ENDPOINT` (with no endpoint set, `feedback` only writes a local file); `--transport http` opens a local MCP listener you then choose whether to expose. Credentials stay in your environment, and every command is safety-tiered (read, write, destructive) so your agent only gets the permissions you grant. Full policy in the safety model on this page.

### Does this work with ChatGPT?

Yes, in the ChatGPT desktop app. It runs MCP servers locally (STDIO), the way microsoft-graph-mcp runs, and shares MCP configuration with Codex: add microsoft-graph-mcp under Settings > MCP servers as a STDIO server, or add it once to Codex's ~/.codex/config.toml. ChatGPT on the web is not supported by msp-skills yet: it needs a remote (HTTP) server, which msp-skills does not support yet; see the install guide. If your team works there, a [hosted gateway](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick) is the better pick; check that your AI app is on the gateway's setup list.

### Do I need to know how to code?

No. Paste one sentence into Claude Code or Codex and your agent does the install, or run a one-line installer. You enter your credentials once.

### Is my Microsoft 365 data safe?

Your data stays on your machine. The CLI, MCP server, and the local SQLite mirror are all local. The AI sees query results, not raw bulk data, and credentials are never bundled or transmitted by MSP Skills - the token is read from your environment or from the 0600 credentials file `auth login` writes, and is sent only to the Microsoft Graph API (and the client secret only to the Entra token endpoint).

### Will this hit my Microsoft Graph throttling limits?

The local mirror exists so reads stop hitting Graph. After the first `pull`, the cross-entity views (licenses waste/orphans/map, admins audit, security triage, managed-devices drift, groups risk, tenant snapshot) run against local SQLite with zero API calls. Live calls follow @odata.nextLink and respect a `--rate-limit` throttle, and pull treats resources your token can't reach as warnings, not failures.

### Is this the replacement for the Microsoft Graph CLI (mgc) that's being retired?

It is built as the lightweight successor for the MSP read-and-report core - directory, licensing, security, and device surfaces - as one cross-platform Go binary with no .NET or PowerShell runtime. Microsoft's own recommended path is the PowerShell SDK; this is the option for teams who want a scriptable single binary and their AI agent instead. It is not affiliated with or endorsed by Microsoft.

### Does it use a delegated or app-only token?

Either. Run `auth login --tenant <id> --client-id <id> --client-secret <secret>` to mint and cache an app-only (client-credentials) token for unattended MSP use, or export a pre-minted token as MICROSOFT_GRAPH_TOKEN. Read scopes such as Directory.Read.All, RoleManagement.Read.Directory, SecurityAlert.Read.All, and DeviceManagementManagedDevices.Read.All must be granted and admin-consented. App-only tokens have no /me, so `users me` is delegated-only.

### How do I audit which third-party apps have been consented into a tenant?

Run `microsoft-graph-cli apps consent --agent`. It inventories every non-Microsoft enterprise application (service principal) and the access it holds - joining service principals, delegated consent grants (oauth2PermissionGrants), and application/app-only permissions (appRoleAssignments) into one risk-ranked table. It flags over-privileged apps, admin-consented (tenant-wide) apps, privilege-escalation permissions, and user-consented shadow IT, all read-only. Microsoft's own first-party apps are counted but not listed so the report is just the consent you granted or inherited. Needs read scopes Application.Read.All, Directory.Read.All, and DelegatedPermissionGrant.Read.All.

### Can it read Teams meeting transcripts?

Only in your own tenant. An MSP's credentials can reach its clients' tenants, but a client's meetings are never the MSP's to read, so `transcripts list`, `transcripts download` and `transcripts all` refuse any token whose tenant is not MICROSOFT_GRAPH_HOME_TENANT, a user who signed in from another tenant (GDAP or guest), and an app-only token unless MICROSOFT_GRAPH_TRANSCRIPTS_APP_ONLY=1 and a Teams application access policy limits the app to named users. Nothing is kept on disk. Set MICROSOFT_GRAPH_MCP_NO_TRANSCRIPTS=1 to switch them off for MCP.

### What does it cost?

Free. Apache-2.0 licensed. You pay only for whichever AI agent you already use.

## More Security connectors

Run more than one Security tool, or comparing options? These connectors work the same way: [Abnormal Security](https://msp-skills.compoundingteams.com/skills/abnormal.md) · [Avanan](https://msp-skills.compoundingteams.com/skills/avanan.md) · [Bitdefender GravityZone](https://msp-skills.compoundingteams.com/skills/bitdefender.md) · [Blackpoint Cyber](https://msp-skills.compoundingteams.com/skills/blackpoint.md) · [Blumira](https://msp-skills.compoundingteams.com/skills/blumira.md) · [CIPP + Microsoft 365](https://msp-skills.compoundingteams.com/skills/cipp.md) · [Cisco Duo](https://msp-skills.compoundingteams.com/skills/cisco-duo.md) · [Cisco Umbrella](https://msp-skills.compoundingteams.com/skills/cisco-umbrella.md) · [ConnectSecure](https://msp-skills.compoundingteams.com/skills/connectsecure.md) · [Cork](https://msp-skills.compoundingteams.com/skills/cork.md) · [CrowdStrike Falcon](https://msp-skills.compoundingteams.com/skills/crowdstrike.md) · [DNSFilter](https://msp-skills.compoundingteams.com/skills/dnsfilter.md) · [ESET PROTECT](https://msp-skills.compoundingteams.com/skills/eset-protect.md) · [Exchange Online](https://msp-skills.compoundingteams.com/skills/exchange-online.md) · [Fortinet](https://msp-skills.compoundingteams.com/skills/fortinet.md) · [Google Workspace](https://msp-skills.compoundingteams.com/skills/google-workspace.md) · [Hook Security](https://msp-skills.compoundingteams.com/skills/hook-security.md) · [Huntress](https://msp-skills.compoundingteams.com/skills/huntress.md) · [Keeper Admin and MSP Console](https://msp-skills.compoundingteams.com/skills/keeper.md) · [KnowBe4](https://msp-skills.compoundingteams.com/skills/knowbe4.md) · [Mimecast](https://msp-skills.compoundingteams.com/skills/mimecast.md) · [Proofpoint TAP](https://msp-skills.compoundingteams.com/skills/proofpoint.md) · [RocketCyber](https://msp-skills.compoundingteams.com/skills/rocketcyber.md) · [runZero](https://msp-skills.compoundingteams.com/skills/runzero.md) · [SaaS Alerts](https://msp-skills.compoundingteams.com/skills/saas-alerts.md) · [SentinelOne](https://msp-skills.compoundingteams.com/skills/sentinelone.md) · [SonicWall](https://msp-skills.compoundingteams.com/skills/sonicwall.md) · [Sophos Central](https://msp-skills.compoundingteams.com/skills/sophos-central.md) · [ThreatDown](https://msp-skills.compoundingteams.com/skills/threatdown.md) · [ThreatLocker](https://msp-skills.compoundingteams.com/skills/threatlocker.md) · [WatchGuard Cloud](https://msp-skills.compoundingteams.com/skills/watchguard.md)

## Status

Beta. Validated against the Microsoft Graph API surface and being validated with MSPs running it live against their own production tenants in our weekly **[Build Sessions](https://compoundingteams.com/build-sessions)**.

Build Sessions are free and stay free - [The Build Room](https://compoundingteams.com) is where the deep work happens.

---

**Standards.** Conforms to the open [Agent Skills spec](https://agentskills.io) (Anthropic, Dec 2025; 40+ agents). MCP-compatible - works with any MCP-capable agent including [Hermes](https://hermes-agent.nousresearch.com). OpenClaw-ready (frontmatter pre-wired, awaiting OpenClaw launch).

Maintained by [Servosity](https://www.servosity.com) for the MSP community. Apache-2.0 licensed. Built with [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press).
