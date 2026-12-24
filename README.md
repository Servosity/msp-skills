# Run your MSP tools by asking - MCP servers and Skills for the AI you already use

**MSP Skills** connects your PSA, RMM, backup, and more to the AI you already use - **Claude**, **ChatGPT**, **Codex**, **Cursor**, **Windsurf**, or any agent that runs local MCP servers. Ask a plain-English question about your stack and get a real answer back.
<!-- hero-live:start -->
108 connectors are live today - including Servosity, ConnectWise PSA, HubSpot, and HaloPSA - and more PSA, RMM, backup, and M365 connectors ship every week.
<!-- hero-live:end -->
Free, open source, runs on your laptop. A local SQLite mirror lets your agent answer cross-client questions the live API can't return in one shot - no rate-limit hits, no per-tech SaaS fee, and your data stays local unless you route it somewhere yourself. Built for MSP owners. No developer experience required.

> **New to the term?** What this repo calls an **MCP server** is what ChatGPT calls an *app* or *connector*, Claude on the web calls a *connector*, Microsoft Copilot calls a *connector*, and Claude Code calls a *Skill*. Same standard underneath: the [Model Context Protocol](https://modelcontextprotocol.io). Full plain-language answer: **[What is an MCP server?](https://msp-skills.compoundingteams.com/what-is-an-mcp-server/)**.

[![License: Apache 2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](./LICENSE)
[![Skills](https://img.shields.io/badge/skills-108-green.svg)](./catalog.json)
[![MCP](https://img.shields.io/badge/MCP-compatible-1f6feb.svg)](https://modelcontextprotocol.io)
[![Agent Skills](https://img.shields.io/badge/Agent_Skills-spec-2E7D32.svg)](https://agentskills.io)
![Status](https://img.shields.io/badge/status-beta-yellow.svg)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/Servosity/msp-skills/badge)](https://scorecard.dev/viewer/?uri=github.com/Servosity/msp-skills)

[![Run your MSP tools by asking - 14-second demo](./docs/assets/video/hero-14s.gif)](https://msp-skills.compoundingteams.com/)

<p align="center"><a href="https://msp-skills.compoundingteams.com/">▶ Watch the full demo</a> - every skill page has its own 30-second walkthrough (<a href="https://msp-skills.compoundingteams.com/skills/hubspot/">example</a>). Demo data is simulated; every command shown exists in the real CLI.</p>

## First time here? Paste this into Claude Code

You do not need to know which command does what. Open Claude Code and paste:

> Set up msp-skills for me from https://github.com/servosity/msp-skills. Read the repo's
> README, install the connectors that fit my stack, and walk me through anything only I can
> do (like approving a browser extension or signing in to a vendor portal).

Two notes that save the most time, on Windows and macOS alike:

- Adding the marketplace by its **full HTTPS URL** avoids an SSH key a fresh machine does not have:
  ```text
  /plugin marketplace add https://github.com/servosity/msp-skills.git
  /plugin install connect-tool@msp-skills
  ```
  The `.git` suffix matters.
- **Windows works.** Claude Code runs natively on Windows, and Git for Windows is optional.
  If you do not have Git, [connect-tool](./skills/connect-tool) installs without it:
  ```powershell
  irm https://raw.githubusercontent.com/servosity/msp-skills/main/skills/connect-tool/bootstrap.ps1 | iex
  ```

**Stuck on credentials?** That is what [connect-tool](./skills/connect-tool) is for: it drives
the Chrome you are already logged into, puts the API key straight into Windows Credential
Manager or the macOS Keychain, and refuses to say "connected" until a real authenticated call
returns your live data.

## What's in the box

<!-- catalog:start -->
> ⭐ **First-party, by Servosity:** the [domain-cert-tracker](./skills/domain-cert-tracker) connector and the [servosity](./skills/servosity) backup & DR connector + the [guided concierge](./skills/_meta) and the [connect-tool](./skills/connect-tool).

| Skill | System | Status | Install |
| --- | --- | --- | --- |
| ⭐ [msp-skills-concierge](./skills/_meta) | Connector recommendations + guided install for the msp-skills catalog | ![Meta](https://img.shields.io/badge/Meta-skill-6B7280) | [Marketplace](./skills/_meta/README.md) |
| [abnormal](./skills/abnormal) | cloud email security platform that detects and remediates phishing, business email compromise, account takeover, and vendor email compromise | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/abnormal/README.md) |
| [acronis](./skills/acronis) | Acronis Cyber Protect Cloud | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/acronis/README.md) |
| [action1](./skills/action1) | Patch management and vulnerability remediation across managed endpoints in every client organization | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/action1/README.md) |
| [afi](./skills/afi) | SaaS backup for Microsoft 365 and Google Workspace | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/afi/README.md) |
| [appdirect](./skills/appdirect) | AppDirect cloud commerce marketplace | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/appdirect/README.md) |
| [apple-business](./skills/apple-business) | Apple Business (Apple Business Manager): devices, MDM server assignments, AppleCare coverage, Activation Lock, users and audit events across every client org | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/apple-business/README.md) |
| [atera](./skills/atera) | all-in-one RMM, PSA, and remote-access platform for MSPs and internal IT teams | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/atera/README.md) |
| [autotask](./skills/autotask) | Autotask PSA | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/autotask/README.md) |
| [auvik](./skills/auvik) | Network monitoring: sites, devices, interfaces, and alerts across client networks for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/auvik/README.md) |
| [avanan](./skills/avanan) | Avanan (Check Point Harmony Email and Collaboration) email and SaaS collaboration security across every managed tenant | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/avanan/README.md) |
| [aws-billing](./skills/aws-billing) | AWS billing & Cost Explorer - plain-English bill breakdowns and waste flags | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/aws-billing/README.md) |
| [axcient](./skills/axcient) | Axcient x360Recover BCDR: fleet backup health, restore-point and RPO checks, AutoVerify boot-proof evidence, and per-client usage from a local mirror | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/axcient/README.md) |
| [backup-radar](./skills/backup-radar) | Backup Radar (ScalePad) backup monitoring: v3 client health, devices, ingest and retire plus the read-only v2 backups, results, inactive and retired APIs, mirrored into a local store | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/backup-radar/README.md) |
| [betterstack](./skills/betterstack) | Better Stack Uptime monitoring, incident management, on-call scheduling, and status pages | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/betterstack/README.md) |
| [bitdefender](./skills/bitdefender) | Bitdefender GravityZone (cloud or on-premises Control Center) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/bitdefender/README.md) |
| [blackpoint](./skills/blackpoint) | Blackpoint Cyber CompassOne MDR: tenants, detections, assets, vulnerabilities, posture and Cloud Response, plus a cross-tenant fleet view | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/blackpoint/README.md) |
| [blumira](./skills/blumira) | cloud SIEM and automated detection and response platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/blumira/README.md) |
| [cipp](./skills/cipp) | the CyberDrain Improved Partner Portal (CIPP), the open-source Microsoft 365 multi-tenant management platform for MSPs - Entra ID, Intune, Exchange Online, Defender and GDAP | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/cipp/README.md) |
| [cisco-duo](./skills/cisco-duo) | Cisco Duo multi-factor authentication: users, phones, bypass codes, authentication logs, and MSP subaccounts through the Duo Admin API | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/cisco-duo/README.md) |
| [cisco-meraki](./skills/cisco-meraki) | Cisco Meraki Dashboard cloud-managed networking (MX security appliances, MS switches, MR access points, MV cameras) across every client organization | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/cisco-meraki/README.md) |
| [cisco-umbrella](./skills/cisco-umbrella) | Cisco Umbrella DNS-layer security: destination lists, policies, deployments, reports, Investigate and MSP child orgs through the Umbrella v2 API | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/cisco-umbrella/README.md) |
| [cloudally](./skills/cloudally) | CloudAlly SaaS backup for Microsoft 365 and Google Workspace: partner, reseller and customer accounts, backup tasks and their status, users, billing and recovery jobs through the Management API v2 | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/cloudally/README.md) |
| [comet-backup](./skills/comet-backup) | White-label backup: users, devices, jobs, policies, and storage across every tenant on an MSP's Comet server | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/comet-backup/README.md) |
| ⭐ [connect-tool](./skills/connect-tool) | Authentication setup for any CLI, MCP server, or Skill, driven through your own logged-in Chrome. Windows and macOS | ![Meta](https://img.shields.io/badge/Meta-skill-6B7280) | [Marketplace](./skills/connect-tool/README.md) |
| [connectsecure](./skills/connectsecure) | ConnectSecure (formerly CyberCNS) vulnerability, asset and compliance management platform for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/connectsecure/README.md) |
| [connectwise-automate](./skills/connectwise-automate) | ConnectWise Automate (LabTech) RMM: device management, patching, scripting, monitors and alerts for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/connectwise-automate/README.md) |
| [connectwise-control](./skills/connectwise-control) | ConnectWise Control (ScreenConnect): remote support and access session management for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/connectwise-control/README.md) |
| [connectwise-manage](./skills/connectwise-manage) | ConnectWise PSA (Manage) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/connectwise-manage/README.md) |
| [connectwise-rmm](./skills/connectwise-rmm) | ConnectWise RMM (Asio) remote monitoring and management platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/connectwise-rmm/README.md) |
| [cork](./skills/cork) | Cork Vantage cyber risk, compliance, vulnerability, and cyber warranty platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/cork/README.md) |
| [cove](./skills/cove) | N-able Cove Data Protection cloud backup and recovery | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/cove/README.md) |
| [crowdstrike](./skills/crowdstrike) | CrowdStrike Falcon EDR: alerts, devices, Spotlight vulnerabilities, prevention policies, and MSSP Flight Control across every tenant | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/crowdstrike/README.md) |
| [datagate](./skills/datagate) | telecom billing platform: customers, agreements, invoices, and other resource lookups from a local mirror | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/datagate/README.md) |
| [datto-bcdr](./skills/datto-bcdr) | Datto BCDR: appliances, agents, screenshot-verification audits, stale-backup roll-ups, recoverability KPI, and cross-client alert triage from a local mirror | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/datto-bcdr/README.md) |
| [datto-rmm](./skills/datto-rmm) | Datto RMM: devices, alerts, patch and AV gaps, warranty, agent drift, and fleet QBR scorecards from a local mirror | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/datto-rmm/README.md) |
| [datto-saas](./skills/datto-saas) | Datto SaaS Protection (Backupify): seat audits, protection gaps, backup health ranking, exit inventories and plan-first bulk seat changes across every client from a local mirror | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/datto-saas/README.md) |
| [dnsfilter](./skills/dnsfilter) | DNSFilter DNS security and content filtering (MSP and client organizations) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/dnsfilter/README.md) |
| ⭐ [domain-cert-tracker](./skills/domain-cert-tracker) | Domain and TLS estate per client: registrations, expiries, registrar locks, DNS drift and certificates, from public RDAP, CT logs, DNS and TLS | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/domain-cert-tracker/README.md) |
| [domotz](./skills/domotz) | Domotz network monitoring and device discovery platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/domotz/README.md) |
| [dropsuite](./skills/dropsuite) | Dropsuite (NinjaOne SaaS Backup): fleet backup health, coverage gaps, seat and billing reconciliation, restore-test evidence across every client organization | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/dropsuite/README.md) |
| [eset-protect](./skills/eset-protect) | ESET PROTECT cloud console via the ESET Connect API | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/eset-protect/README.md) |
| [exchange-online](./skills/exchange-online) | Exchange Online, the Microsoft 365 mail service: mailboxes, permissions, forwarding, mail flow and quarantine across customer tenants | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/exchange-online/README.md) |
| [fortinet](./skills/fortinet) | FortiGate firewalls (FortiOS REST API), FortiManager and FortiGate Cloud | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/fortinet/README.md) |
| [google-workspace](./skills/google-workspace) | Google Workspace Admin (Directory, Reports, Reseller, Licensing, and Data Transfer APIs) across every client domain | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/google-workspace/README.md) |
| [grab-cookie](./skills/grab-cookie) | Session-credential capture for sites with no API key or OAuth path: httpOnly cookies and opaque bearer tokens. Windows verified, macOS untested | ![Meta](https://img.shields.io/badge/Meta-skill-6B7280) | [Marketplace](./skills/grab-cookie/README.md) |
| [gradient](./skills/gradient) | the Gradient MSP Synthesize billing-reconciliation vendor API | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/gradient/README.md) |
| [halopsa](./skills/halopsa) | HaloPSA, HaloITSM, HaloCRM | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/halopsa/README.md) |
| [hook-security](./skills/hook-security) | Hook Security phishing simulation and security awareness training platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/hook-security/README.md) |
| [hubspot](./skills/hubspot) | HubSpot CRM: contacts, companies, deals, tickets, engagements | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/hubspot/README.md) |
| [hudu](./skills/hudu) | IT documentation and knowledge-base platform for MSPs | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/hudu/README.md) |
| [huntress](./skills/huntress) | managed endpoint detection and response (EDR) security platform | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/huntress/README.md) |
| [immybot](./skills/immybot) | ImmyBot software deployment and desired-state automation: computers, deployments, maintenance sessions, and cross-tenant software inventory | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/immybot/README.md) |
| [itglue](./skills/itglue) | IT Glue documentation platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/itglue/README.md) |
| [jamf-pro](./skills/jamf-pro) | Jamf Pro: computers, mobile devices, policies, scripts, and packages across every client Jamf instance for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/jamf-pro/README.md) |
| [jira-service-management](./skills/jira-service-management) | Jira Service Management Cloud: requests, queues, SLAs, customers, organizations, Assets (CMDB) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/jira-service-management/README.md) |
| [kaseya-bms](./skills/kaseya-bms) | Kaseya BMS PSA - tickets, CRM, contracts, finance, and projects | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/kaseya-bms/README.md) |
| [kaseya-vsa](./skills/kaseya-vsa) | Kaseya VSA 10 RMM - devices, patches, software inventory, scripts, tasks, and alerts | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/kaseya-vsa/README.md) |
| [keeper](./skills/keeper) | Password manager administration for MSPs: managed companies, users, 2FA and admin posture, and licences across every client | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/keeper/README.md) |
| [knowbe4](./skills/knowbe4) | KnowBe4 KMSAT security awareness training and phishing-simulation reporting | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/knowbe4/README.md) |
| [levelio](./skills/levelio) | Level RMM and endpoint monitoring platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/levelio/README.md) |
| [liongard](./skills/liongard) | Liongard automated documentation and configuration change-detection platform for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/liongard/README.md) |
| [maxio](./skills/maxio) | Maxio Advanced Billing - subscription revenue, MRR, and retention intelligence | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/maxio/README.md) |
| [microsoft-graph](./skills/microsoft-graph) | Microsoft 365 / Entra tenant administration via Microsoft Graph | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/microsoft-graph/README.md) |
| [mimecast](./skills/mimecast) | Mimecast email security (API 2.0) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/mimecast/README.md) |
| [mspbots](./skills/mspbots) | MSPbots BI: datasets, KPI snapshots, ticket analytics, exports | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/mspbots/README.md) |
| [n-central](./skills/n-central) | N-able N-central RMM: devices, org tree, issue triage, cross-tenant search | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/n-central/README.md) |
| [nerdio](./skills/nerdio) | Nerdio Manager for MSP: Azure Virtual Desktop fleets, host pools, autoscale, desktop images, Intune devices, and cross-account billing | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/nerdio/README.md) |
| [netsapiens](./skills/netsapiens) | White-label VoIP platform (Crexendo, OITVOIP and others): domains, users, devices, phone numbers and call records across every client domain | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/netsapiens/README.md) |
| [ninjaone](./skills/ninjaone) | NinjaOne RMM: devices, patch compliance, backup gaps, AV blast-radius, health, drift | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/ninjaone/README.md) |
| [nizlo](./skills/nizlo) | Windows-first RMM for MSP and internal IT endpoint operations | ![Meta](https://img.shields.io/badge/Meta-skill-6B7280) | [Marketplace](./skills/nizlo/README.md) |
| [pagerduty](./skills/pagerduty) | PagerDuty incident response and on-call management platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/pagerduty/README.md) |
| [pandadoc](./skills/pandadoc) | PandaDoc proposal, quote, and e-signature document automation | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/pandadoc/README.md) |
| [pax8](./skills/pax8) | Pax8 cloud marketplace billing, subscriptions, reconciliation, MRR, and usage overages | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/pax8/README.md) |
| [pipedrive](./skills/pipedrive) | Pipedrive CRM: deals, pipelines, persons, organizations, activities | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/pipedrive/README.md) |
| [proofpoint](./skills/proofpoint) | Proofpoint Targeted Attack Protection (TAP) email security and threat intelligence | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/proofpoint/README.md) |
| [proxmox](./skills/proxmox) | Proxmox Virtual Environment (PVE) hypervisor clusters and Proxmox Backup Server (PBS) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/proxmox/README.md) |
| [prtg](./skills/prtg) | PRTG Network Monitor (API v2): sensors, devices, groups, probes, alarms, channels and fleet views across every client's PRTG core | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/prtg/README.md) |
| [quickbooks](./skills/quickbooks) | QuickBooks Online accounting: invoices, bills, payments, customers, vendors, AR/AP aging, DSO, cash forecast | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/quickbooks/README.md) |
| [quotewerks](./skills/quotewerks) | QuoteWerks Web quoting: quotes, orders, invoices, line items, products, repricing | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/quotewerks/README.md) |
| [resourceguru](./skills/resourceguru) | Resource Guru - resource scheduling, bookings, and per-day utilization | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/resourceguru/README.md) |
| [rewst](./skills/rewst) | Rewst RPA/workflow automation for MSPs: orchestrations, triggers, organizations and integration packs over a GraphQL API | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/rewst/README.md) |
| [riverside-fm](./skills/riverside-fm) | Riverside.fm - export transcripts, audio, and video from your recording studio | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/riverside-fm/README.md) |
| [rocketcyber](./skills/rocketcyber) | RocketCyber managed SOC: incidents, agents, detection events, Defender and Microsoft 365 posture, and suppression rules | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/rocketcyber/README.md) |
| [rootly](./skills/rootly) | Rootly incident management, alerting, and on-call response platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/rootly/README.md) |
| [runzero](./skills/runzero) | runZero | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/runzero/README.md) |
| [saas-alerts](./skills/saas-alerts) | SaaS Alerts SaaS security monitoring: alerts, Respond rule triggers and automated response, webhooks, and customer coverage across every Microsoft 365 and Google Workspace tenant | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/saas-alerts/README.md) |
| [salesbuildr](./skills/salesbuildr) | Salesbuildr MSP quoting and CPQ: quotes, opportunities, products, companies, pricing books | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/salesbuildr/README.md) |
| [sentinelone](./skills/sentinelone) | SentinelOne Singularity: threat triage, mitigation, agent fleet health, and protection-coverage gaps across customer sites | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/sentinelone/README.md) |
| ⭐ [servosity](./skills/servosity) | Servosity backup and DR: fleet attention, stale backups, QBR reports, restores, billing | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/servosity/README.md) |
| [sherweb](./skills/sherweb) | Sherweb cloud marketplace billing, subscriptions, customers, and margin across Microsoft CSP and cloud services | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/sherweb/README.md) |
| [skykick](./skills/skykick) | SkyKick Cloud Backup - Microsoft 365 Exchange and SharePoint backup assurance across every customer tenant | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/skykick/README.md) |
| [sonicwall](./skills/sonicwall) | SonicWall firewalls via Network Security Manager (NSM SaaS) and MySonicWall | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/sonicwall/README.md) |
| [sophos-central](./skills/sophos-central) | Sophos Central endpoint protection across every partner tenant: alerts, endpoints, isolation, tamper protection, account health, licences, billing and SIEM | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/sophos-central/README.md) |
| [superops](./skills/superops) | SuperOps PSA+RMM: tickets, SLAs, assets, alerts, clients, contracts, invoices, worklogs | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/superops/README.md) |
| [syncro](./skills/syncro) | Syncro PSA and RMM: tickets, invoicing, estimates, contracts, RMM alerts, and asset patch reporting for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/syncro/README.md) |
| [synology](./skills/synology) | Synology DSM NAS units and Active Backup for Business (ABB): backup tasks, job results, storage pools, volumes and disk SMART health | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/synology/README.md) |
| [tactical-rmm](./skills/tactical-rmm) | Self-hosted Tactical RMM: agent triage, patch posture, fleet-wide queries, and cohort script execution | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/tactical-rmm/README.md) |
| [td-synnex](./skills/td-synnex) | TD SYNNEX StreamOne ION cloud marketplace: customers, subscriptions, orders, renewals and per-customer margin | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/td-synnex/README.md) |
| [threatdown](./skills/threatdown) | ThreatDown OneView: endpoint protection, detections, isolation and response jobs across every managed customer site | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/threatdown/README.md) |
| [threatlocker](./skills/threatlocker) | ThreatLocker Portal: approvals, audit log, device health, and policy across customer tenants | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/threatlocker/README.md) |
| [threecx](./skills/threecx) | 3CX Phone System (cloud or on-premises PBX) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/threecx/README.md) |
| [unifi-network](./skills/unifi-network) | self-hosted UniFi Network controller managing devices, clients, firewall policies, ACLs, VLANs, VPN, and switching on a local gateway | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/unifi-network/README.md) |
| [veeam](./skills/veeam) | Veeam Service Provider Console (VSPC): multi-tenant backup monitoring, alarms, licensing and reseller management for MSPs | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/veeam/README.md) |
| [vsphere](./skills/vsphere) | VMware vCenter Server and vSphere (ESXi hosts, clusters, VMs, datastores and snapshots) | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/vsphere/README.md) |
| [warranty](./skills/warranty) | Dell, Lenovo and Apple device warranty lookups | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/warranty/README.md) |
| [watchguard](./skills/watchguard) | WatchGuard Cloud: Firebox, Endpoint Security (EPDR), ThreatSync, AuthPoint and NDR across every Service Provider managed account | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/watchguard/README.md) |
| [windows-server](./skills/windows-server) | Windows Server 2016 to 2025 health, inventory and safe service actions over WinRM | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/windows-server/README.md) |
| [wordpress](./skills/wordpress) | Publish and manage WordPress pages, posts, and media | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/wordpress/README.md) |
| [xero](./skills/xero) | the Xero cloud accounting platform | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/xero/README.md) |
| [zammad](./skills/zammad) | Zammad helpdesk and ticketing system (self-hosted or hosted) | ![Live-verified](https://img.shields.io/badge/Live--verified-by_a_real_MSP-2E7D32) | [Install](./skills/zammad/README.md) |
| [zoom-phone](./skills/zoom-phone) | cloud phone system for business: users, numbers, call queues, auto receptionists, desk phones and E911 | ![Awaiting live verification](https://img.shields.io/badge/Awaiting-live_verification-EAB308) | [Install](./skills/zoom-phone/README.md) |
<!-- catalog:end -->

> **About the badges.** `Live-verified` (green) means a real MSP confirmed this skill against a live production tenant - the badge carries the date and source. `Awaiting live verification` (amber) means it passes every mechanical gate (build, command-surface-vs-docs claims check, install dry-run) but no one has reported a live run yet - **be the first**: run it against your tenant and [report that it works](https://github.com/Servosity/msp-skills/issues/new?template=it-works.yml).

> 🛠 **Built live with MSPs.** Join a free weekly **Build Session** at **[compoundingteams.com/build-sessions](https://compoundingteams.com/build-sessions)** to watch a Skill built against a real MSP system - or bring your own.

## Install in 60 seconds

### Path A - paste one prompt into your AI agent (recommended)

<!-- install-featured:start -->
**Not sure which connector to pick? Let your agent decide.** Paste this into **Claude Code**, **Codex CLI**, or **Claude Cowork**:

> Read https://github.com/Servosity/msp-skills and, using everything you know about me and how my MSP works, recommend which connectors I should install - then install the ones I approve.

Prefer a guided version? The [concierge](./skills/_meta) does the same from inside Claude Code: `/plugin marketplace add Servosity/msp-skills`, then `/plugin install msp-skills-concierge@msp-skills`.

**Or install a specific connector.** The **Servosity** prompt:

> Install the Servosity Skill and MCP server from Servosity/msp-skills in this agent workspace. If this workspace uses a POSIX shell (macOS, Linux, WSL, or Bash), run `bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/servosity-v0.6.20/skills/servosity/install.sh)`. If it uses Windows PowerShell, run `iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/servosity-v0.6.20/skills/servosity/install.ps1 | iex`. Then authenticate with `SERVOSITY_MSP_TOKEN=<your-partner-token> servosity-cli doctor` and run `servosity-cli --help` to explore.

And the **ConnectWise PSA (Manage)** prompt:

> Install the ConnectWise PSA (Manage) Skill and MCP server from Servosity/msp-skills in this agent workspace. If this workspace uses a POSIX shell (macOS, Linux, WSL, or Bash), run `bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/connectwise-manage-v0.2.9/skills/connectwise-manage/install.sh)`. If it uses Windows PowerShell, run `iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/connectwise-manage-v0.2.9/skills/connectwise-manage/install.ps1 | iex`. Then authenticate per the README and run `connectwise-manage-cli --help` to explore.

The same prompt works for **every connector in the table above** - use the install line on that connector's page, which points at its current release (swapping only the name breaks the link). If your agent can't run shell, use Path B below.
<!-- install-featured:end -->

### Path B - run the installer yourself

**On macOS / Linux** (for any other connector, copy the line from its page in the table above; each points at that connector's current release):

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/servosity/msp-skills/servosity-v0.6.20/skills/servosity/install.sh)
```

**On Windows (PowerShell):**

```powershell
iwr -useb https://raw.githubusercontent.com/servosity/msp-skills/servosity-v0.6.20/skills/servosity/install.ps1 | iex
```

Each installer drops both the CLI and the MCP server, so you can use the Skill (Claude Code / Codex) and the MCP server (Claude Desktop / ChatGPT / Cursor / etc.) from one install. For Claude Desktop, ChatGPT, Cursor, Windsurf, Cline, Continue, Gemini, or Copilot wire-up, see [docs/which-agent.md](./docs/which-agent.md) and each skill's `mcp-install.md`.

> **Now what?** Once your connector's `--version` (or `doctor`) returns clean, you're 60 seconds from your first real query. **Bring your tenant + your hardest cross-client question to a free [Build Session](https://compoundingteams.com/build-sessions)** - we'll work it live with the MSP cohort and the same Skills you just installed.

## What your agent can do

<!-- agent-can-do:start -->
Outcomes, not hype - drawn from each of the 108 connectors' skill pages:

| Outcome | Skill | Command |
| --- | --- | --- |
| What new, unremediated email threats need attention right now? | abnormal | `abnormal-cli triage --since 24h --top 20` |
| Whose backups succeeded, failed, or went stale across every customer last night? | acronis | `acronis-cli health` |
| Which endpoints across all clients are missing the most patches? | action1 | `action1-cli fleet patch-posture` |
| Which resources have no backup protection at all? | afi | `afi-cli coverage-gaps --agent` |
| Which payments failed or stalled in the last week, across every company? | appdirect | `appdirect-cli payments unpaid --since 7d --json` |
| Which devices are not assigned to any MDM server, and is a missing default server the reason? | apple-business | `apple-business-cli devices unassigned --added-within 30d --agent` |
| Which agents have gone offline or stopped checking in? | atera | `atera-cli agents stale --days 30` |
| Which approved time entries haven't been invoiced yet? | autotask | `autotask-cli unbilled` |
| What hardware is past or approaching end-of-support across every client? | auvik | `auvik-cli eol --bucket expired` |
| What did Avanan catch across my tenants since the start of my shift? | avanan | `avanan-cli triage --since 24h` |
| Why did my bill change month-over-month? | aws-billing | `aws-billing-cli compare --from last-month --to this-month` |
| Whose backups failed or went stale across every client last night? | axcient | `axcient-cli health` |
| Which backups are failing or silent today, new or ongoing, and how many tickets are open on each? | backup-radar | `backup-radar-cli check --agent` |
| What's down right now and is anyone actually paged? | betterstack | `betterstack-cli down` |
| Which customers have unmanaged, outdated or unscanned endpoints? | bitdefender | `bitdefender-cli fleet health` |
| Which open detections are oldest across every client? | blackpoint | `blackpoint-cli triage --older-than 24h` |
| What are the worst open findings across all my client accounts right now? | blumira | `blumira-cli triage --status open` |
| Which tenants have users with no MFA registered, as one row per tenant? | cipp | `cipp-cli posture --dimension mfa` |
| Why can't this user get through Duo, and which fix applies? | cisco-duo | `cisco-duo-cli lockout triage "jane@example.com" --account-id "Acme Corp"` |
| Which client org is in the worst shape right now? | cisco-meraki | `cisco-meraki-cli fleet health --agent` |
| Which customers have roaming computers off, uninstalled, stale or without web protection, and how many seats each? | cisco-umbrella | `cisco-umbrella-cli fleet health --stale-days 7 --agent` |
| Which mailboxes across all my CloudAlly customers have not backed up in two days, or failed? (It reads the synced feed: run cloudally-cli sync --resources distributor_accounts-backup-statuses first.) | cloudally | `cloudally-cli backup health --stale-days 2 --group-by account` |
| Which protected items failed, are overdue or never backed up, across every tenant? | comet-backup | `comet-backup-cli health --state failed,overdue,never --json` |
| Which open vulnerabilities across every client are most likely to be exploited? | connectsecure | `connectsecure-cli exposure --min-epss 0.5 --severity Critical,High` |
| Which agents haven't checked in for 30+ days, by client? | connectwise-automate | `connectwise-automate-cli stale-agents --days 30 --agent` |
| Which access sessions are in this group? | connectwise-control | `connectwise-control-cli sessions list --session-type Access --group "All Machines" --agent` |
| Which tickets did we touch this week that have zero time logged against them? | connectwise-manage | `connectwise-manage-cli unbilled --since 7d` |
| Which endpoints are offline or silent for more than a day, by client? | connectwise-rmm | `connectwise-rmm-cli fleet stale --older-than 24h --agent` |
| Why did this client's risk score move, and which component drove it? | cork | `cork-cli score attribute <client-uuid> --since 30d` |
| Which devices failed their last backup since yesterday? | cove | `cove-cli devices failures --since 24h --json` |
| What should I triage first across all my client tenants right now? | crowdstrike | `crowdstrike-cli fleet alerts --status new` |
| Pull this month's invoices | datagate | `datagate-cli invoices --period-start 2026-08-01T00:00:00Z --period-end 2026-08-31T23:59:59Z --json` |
| Which protected machines failed their last backup screenshot verification? | datto-bcdr | `datto-bcdr-cli screenshots --failed --stale-days 7 --agent` |
| Which devices haven't checked in for 30 days, across every client? | datto-rmm | `datto-rmm-cli fleet stale --days 30 --agent` |
| Which seats across every client are unprotected, newest first? | datto-saas | `datto-saas-cli seats gaps --since 30d --agent` |
| Why is this domain blocked for this client, and which policy and rule did it? | dnsfilter | `dnsfilter-cli why-blocked "example.com" --org "Acme Dental"` |
| What expires within 30 days, lost its lock or changed, per client? | domain-cert-tracker | `domain-cert-tracker-cli report --days 30 --agent` |
| Is anything on fire across all my sites? | domotz | `domotz-cli fleet health --agent` |
| What is failing, stuck or stale across every client right now? | dropsuite | `dropsuite-cli health --stale-after 48h --failing --agent` |
| Which customers have devices that need attention, are muted or stopped checking in? | eset-protect | `eset-protect-cli fleet health` |
| Can mail auto-forward out of this tenant, and does the outbound spam policy or a remote domain block it? | exchange-online | `exchange-online-cli forwarding-audit 0550b473-9fd2-4dbb-a058-a1640b4bf458 --sweep --agent` |
| Give me one posture verdict across every client FortiGate, showing only findings that are new since the last run. | fortinet | `fortinet-cli fleet audit --new` |
| Which accounts across all my clients lack 2-Step Verification, with unenrolled admins first? | google-workspace | `google-workspace-cli mfa-gaps --all-tenants --agent` |
| Push a whole file of usage counts and rebuild billing exactly once? | gradient | `gradient-cli usage push --file ./counts.csv --agent` |
| What's about to breach SLA in the next 24 hours? | halopsa | `halopsa-cli sla breaching --within 24h --team Support --json` |
| Which clients have the highest phishing click rate? | hook-security | `hook-security-cli client-risk --top 10` |
| Which open deals have gone cold with no engagement in the last three weeks? | hubspot | `hubspot-cli stale deals --days 21 --owner me` |
| Which clients have the worst documentation completeness? | hudu | `hudu-cli audit completeness --agent` |
| Which incidents are oldest across every client org? | huntress | `huntress-cli fleet-incidents --sort age` |
| What failed in last night's maintenance window, by root cause? | immybot | `immybot-cli session-triage --since 24h` |
| Which client owns this device, serial number, or contact? | itglue | `itglue-cli search "Fortinet"` |
| Which client has this Mac, iPad or iPhone, by serial, name, username or email? | jamf-pro | `jamf-pro-cli fleet find C02XK1ABJG5H --agent` |
| Which tickets breach SLA in the next two hours, across every queue? | jira-service-management | `jira-service-management-cli breaches --within 2h` |
| Which queues are underwater and what's going stale before standup? | kaseya-bms | `kaseya-bms-cli queue-health --agent` |
| Which pending OS updates are exposed on the most devices, across every client? | kaseya-vsa | `kaseya-vsa-cli patch-exposure --by kb --severity critical,important --agent` |
| How is every client doing on 2FA, weak passwords and BreachWatch? | keeper | `keeper-cli posture report --days 90 --agent` |
| Who clicked the bait in more than one phishing test? | knowbe4 | `knowbe4-cli repeat-clickers --min-clicks 2 --since 90d` |
| Which devices are most at risk across alerts, patches, score, and staleness? | levelio | `levelio-cli at-risk --top 20` |
| What changed across all my clients in the last 24 hours? | liongard | `liongard-cli drift --since 24h` |
| What's our current MRR and ARR right now? | maxio | `maxio-cli mrr now` |
| Which SKUs are we paying for but not fully using, ranked by wasted seats? | microsoft-graph | `microsoft-graph-cli licenses waste --agent` |
| Why didn't this message arrive: held, rejected, released or delivered, and by which policy? | mimecast | `mimecast-cli why --from billing@vendor.example --to alice@example.com --since 3d --agent` |
| Is our open-ticket backlog up or down versus last week? | mspbots | `mspbots-cli trend open_tickets --agg count` |
| What's red right now, grouped by customer and ranked by severity? | n-central | `n-central-cli triage --by customer` |
| Which host pools have autoscale off or drifting across every customer? | nerdio | `nerdio-cli fleet autoscale-audit` |
| Which clients are over or near a user, call queue, auto attendant or conference limit? | netsapiens | `netsapiens-cli fleet seats --flagged --json` |
| Which organizations are below 95% patch compliance? | ninjaone | `ninjaone-cli patch-compliance --min-pct 95` |
| What's on fire right now, ranked by SLA risk? | pagerduty | `pagerduty-cli pulse` |
| Which documents were sent but never completed? | pandadoc | `pandadoc-cli stalled --days 14` |
| Where is my billing leaking - invoiced for a cancelled product, or active but never billed? | pax8 | `pax8-cli reconcile` |
| Which open deals has nobody touched in two weeks, worst dollar value first? | pipedrive | `pipedrive-cli stale --quiet-days 14 --agent` |
| What malicious clicks and messages got through overnight? | proofpoint | `proofpoint-cli backfill --since 12h` |
| Which client VMs lack a good, recent backup (verified, where it is on PBS)? | proxmox | `proxmox-cli posture --only problems --agent` |
| Which client core is in the worst shape right now? | prtg | `prtg-cli fleet status --agent` |
| Who owes us money, bucketed 0-30 / 31-60 / 61-90 / 90+? | quickbooks | `quickbooks-cli ar-aging --agent` |
| Where does the Acme quote stand? | quotewerks | `quotewerks-cli docs search --customer "Acme" --type QUOTE` |
| Who is overbooked across the whole fleet this month? | resourceguru | `resourceguru-cli overbooked --start 2026-06-01 --end 2026-06-30 --agent` |
| Is automation healthy for this client right now? | rewst | `rewst-cli health --org <orgId> --since 24h --agent` |
| Back up everything in a studio to disk? | riverside-fm | `riverside-fm-cli bulk export --studio my-studio --out ./archive` |
| What broke across all my clients overnight? | rocketcyber | `rocketcyber-cli triage --since 24h` |
| Who's on call right now across every service and schedule? | rootly | `rootly-cli oncall-now` |
| Which of our assets are most exposed right now? | runzero | `runzero-cli triage --agent` |
| What fired across every customer in the last 24 hours, critical first? | saas-alerts | `saas-alerts-cli triage --since 24h --min-severity medium` |
| Which sent or approved quotes are aging, and how much is at risk? | salesbuildr | `salesbuildr-cli quote stale --days 14` |
| What should I triage first across all my client sites right now? | sentinelone | `sentinelone-cli threats triage` |
| Where is my attention needed today, ranked worst-first? | servosity | `servosity-cli attention --top 5` |
| What is my net margin per customer this month - receivable minus payable? | sherweb | `sherweb-cli margin --month 2026-04` |
| Which customers have a protection gap right now? | skykick | `skykick-cli fleet-health --flag-gaps --agent` |
| Give me one insurance-posture row per client firewall: firmware, end of support, advisories, licences, admin TOTP and SSL-VPN exposure. | sonicwall | `sonicwall-cli posture` |
| What needs attention across all my customers today? | sophos-central | `sophos-central-cli fleet triage` |
| Who's about to breach SLA, grouped by technician? | superops | `superops-cli sla-watch --by tech --window 4h` |
| Which customers have logged time we never invoiced? | syncro | `syncro-cli billing uninvoiced` |
| Is every client NAS OK? One row per NAS with backup outcomes, stale devices, worst storage state and sync age. | synology | `synology-cli fleet status` |
| What's the overall health of my fleet right now? | tactical-rmm | `tactical-rmm-cli fleet health` |
| Which subscriptions renew in the next 30 days with auto-renew switched off? | td-synnex | `td-synnex-cli subscriptions renewals --within 30d --auto-renew off` |
| Which endpoints haven't checked in for 24 hours, across every site? | threatdown | `threatdown-cli fleet stale --hours 24 --agent` |
| What application approvals are pending across all my clients right now? | threatlocker | `threatlocker-cli approvals triage --all-tenants` |
| Which client phone systems are failing or warning, and why? | threecx | `threecx-cli fleet health --agent` |
| What changed in this site's config since my last check? | unifi-network | `unifi-network-cli drift --site default --json` |
| Which backup jobs are failing across all my customers? | veeam | `veeam-cli fleet-health --agent` |
| Which VMs are blocked from migrating, and what is blocking each one? | vsphere | `vsphere-cli migration blockers --severity block --agent` |
| Which client devices are out of warranty or expire in the next 90 days? | warranty | `warranty-cli report --within 90d --agent` |
| Which customer needs attention first across Firebox, endpoints, ThreatSync and licenses? | watchguard | `watchguard-cli accounts health --agent` |
| Which of my servers need attention today, and why? | windows-server | `windows-server-cli health --agent` |
| Publish a landing page from HTML without opening wp-admin? | wordpress | `wordpress-cli pages create --title "Spring Promo" --content "<h1>Spring Promo</h1>" --status publish` |
| Who owes us, and how overdue is each invoice? | xero | `xero-cli aging --agent` |
| Who on the team is overloaded, and who is idle? | zammad | `zammad-cli agent-load --json` |
| Which users, common areas and sites have a missing or unverified emergency address? | zoom-phone | `zoom-phone-cli e911 audit --json --select findings.kind,findings.name,findings.detail` |
<!-- agent-can-do:end -->

Cross-skill questions compose too: find every ticket about backup failures across all clients by combining `halopsa-cli tickets search` with `servosity-cli stale-backups`.

## Works with your agent

The five agents MSP owners actually use:

| Your AI agent | Why MSPs use it | How to install MSP Skills |
| --- | --- | --- |
| **Claude Desktop** (Mac/Windows app) | The most common MSP-owner choice - no terminal, just a chat window | Run installer, then Settings > Extensions to register the MCP server |
| **ChatGPT** (desktop app) | The brand most MSPs already pay for | Run installer, then add the MCP server in Settings > MCP servers as a local (STDIO) server. ChatGPT on the web is not supported yet |
| **Claude Code** (CLI) | For the technical-leaning MSP owner or your senior tech | Paste the install prompt above |
| **Codex CLI** (OpenAI) | OpenAI's terminal agent for the same audience | Paste the install prompt above |
| **Claude Cowork** (Anthropic, GA Mar 2026) | Desktop agent that runs shell on your behalf | Paste the install prompt above |

> **Also works with** Cursor, Windsurf, Cline, Continue.dev, Zed, GitHub Copilot, and Gemini CLI. MSP Skills speaks the open MCP standard, so any current or future agent that runs local (STDIO) MCP servers can use it. Full per-tool deep-dive: **[docs/which-agent.md](./docs/which-agent.md)**.

> **Run more than one agent?** Install MSP Skills across all 51+ supported agents at once: `npx skills add Servosity/msp-skills@latest` (requires Node.js, then run the per-skill installer for the CLI/MCP binaries). Details in [docs/which-agent.md](./docs/which-agent.md#install-across-all-your-agents-at-once).

## What makes this different

### Local mirror, not live calls

Most AI tools and MCP servers for PSAs and backup systems call the vendor's API on every question your agent asks. That works fine for "show me ticket #4421." It falls over at QBR time, when you're asking "how many backup-failure tickets across all 47 clients last quarter, grouped by engine?" - that's 47 paginated REST calls, rate-limit headaches, and a context window full of raw JSON the model has to re-read.

MSP Skills syncs each connected system into a local SQLite mirror with full-text search. Cross-client and cross-engine questions become one local query: instant, offline, and the AI sees the answer, not the raw data.

### Works with the AI you already use

You don't have to switch agents to use MSP Skills. Same package, two interfaces: a **Claude Code / Codex Skill** for shell-style agents, and an **MCP server** for Claude Desktop, ChatGPT, Cursor, Windsurf, Cline, Continue.dev, Gemini, and Copilot. One install drops both binaries on your machine. Use one or both - your call. No vendor lock-in, no proprietary plugin format, no SaaS subscription that ties you to a single AI.

### MSP owner first, not developer first

You don't have to know JSON, regex, or what "stdio transport" means. Paste one sentence into Claude Code or Codex and your agent reads the Skill, installs the binary, and walks you through authentication. Every command has a tier (read / write / destructive) and a recommended agent policy in each skill's `governance.md` - reads are always safe, and the recommended agent rule is to preview writes with `--dry-run` and require your approval before any mutation. The hard stuff is hidden; the safety bar is high.

## Safety model

These skills hold privileged, multi-tenant access to systems that run MSP businesses, so safety is a first-class concern, not a footnote:

- **You supply your own credentials at runtime.** Nothing is stored in this repo.
- **Every skill ships a permission matrix.** Each skill's `governance.md` tags commands read / write / destructive and tells you how to scope an agent. The safe default for an autonomous agent is **read plus previewed writes** (`--dry-run` first, human approval before the real thing); gate destructive and credential-touching operations behind a human.

## Frequently asked questions

### Does this work with ChatGPT?

In the **ChatGPT desktop app**, yes. It runs MCP servers locally (STDIO), which is how MSP Skills runs, and shares MCP configuration with Codex on the same machine ([OpenAI](https://learn.chatgpt.com/docs/extend/mcp)). Add a connector under **Settings > MCP servers** as a STDIO server whose command is its MCP binary (for example `halopsa-mcp`), or add it once to Codex's `~/.codex/config.toml`. We ran our live-verified Zammad connector in local mode through the Codex engine built into the desktop app: all 38 tools loaded and a read-only query came back.

**ChatGPT on the web** is not supported today. It needs a remote (HTTP) server, and [SECURITY.md](./SECURITY.md) says not to run a connector in HTTP mode until it is reprinted. If your team works there, a [hosted gateway or your vendor's own hosted server](https://msp-skills.compoundingteams.com/answers/mcp-servers-for-msps-2026/#when-a-hosted-gateway-is-the-better-pick) is the better pick. Step-by-step: [ChatGPT setup](https://msp-skills.compoundingteams.com/integrations/chatgpt/).

### Does this work with Claude?

Yes - **Claude Code** and **Claude Desktop**. **Claude.ai on the web** is not supported yet: it needs a remote (HTTP) server, which [SECURITY.md](./SECURITY.md) pauses. Claude Code reads the Skill directly. For Claude Desktop, run the installer, then go to **Settings > Extensions** to register the MCP server - the panel walks you through it without editing JSON. (Power users can still hand-edit `claude_desktop_config.json` via Settings > Developer > Edit Config if you prefer.) Both paths are first-class.

### Is my PSA, CRM, or backup data safe? Does it leave my network?

Your data stays on **your machine**. MSP Skills runs locally: the CLI and the MCP server are binaries on your laptop. The SQLite mirror sits in a local directory under your user account. The AI agent (Claude, ChatGPT, Codex) only sees what the CLI or MCP server returns - typically the result of a query, not raw bulk data. Credentials are read from your environment or your agent's config; they're never bundled into this repo or transmitted to MSP Skills servers (there are none). The only paths that move data anywhere else are ones you switch on and point at a URL of your own: `--deliver webhook:<url>`, a feedback endpoint you set, and the `--transport http` MCP listener on the connectors that have it.

<details>
<summary><strong>More questions</strong> - Codex/Cursor/Copilot support, coding skill needed, rate limits, vendor AI overlap, Windows, cost, trying one client first, non-MCP agents</summary>

### Does this work with Codex, Cursor, Windsurf, Cline, GitHub Copilot, or Gemini CLI?

Yes - all of them. Each speaks MCP (some natively, some via an extension or marketplace). The cross-tool table at the top of this README links each one's install path. The pattern is the same: install the MSP Skills binary, point your AI tool at it, authenticate. Tool-specific gotchas (Copilot uses `servers` in `mcp.json` not `mcpServers`, Cline needs an `npx` workaround on Windows, etc.) are documented in [docs/which-agent.md](./docs/which-agent.md). Web-only apps (ChatGPT on the web, Microsoft 365 Copilot, the Gemini app) need a remote server, which MSP Skills does not support yet.

### Do I need to know how to code?

No. The recommended install path is to paste one sentence into Claude Code or Codex - your agent reads `SKILL.md` and does the install. The fallback is a one-line installer per OS (bash or PowerShell). Neither path requires writing code, editing JSON in a text editor, or installing Node, Python, Docker, or a database. You will need to enter API credentials your PSA or backup tool gives you.

### Will this hit my vendor's API rate limits?

Almost never. Each connector syncs your data into a local SQLite mirror once, then incrementally; subsequent questions (triage, SLA breaches, client cards, cross-client analytics) run against the local mirror, not the live API. The big-batch QBR queries that get you 429'd with API-passthrough tools become a single SQL join here.

### How is this different from my vendor's built-in AI?

Vendor-native AI is great for ticket-by-ticket work - rewriting replies, summarizing one ticket, classifying sentiment. MSP Skills is the **MSP-owner-on-the-couch-with-Claude** layer: cross-client analytics, ad-hoc questions across thousands of tickets, multi-system queries that join your PSA with your backup tool. The two complement each other; you don't have to choose.

### Can I run this on Windows?

Yes. The PowerShell installer in "Install in 60 seconds" above is the same install path as macOS / Linux, just packaged for PowerShell. The CLI and MCP binaries are native Windows builds. Cline users on Windows may need a small `npx` workaround documented in [docs/which-agent.md](./docs/which-agent.md).

### What does it cost?

The Skills, the CLI binaries, and the MCP servers are **free**. Apache-2.0 licensed - free to use commercially, free to fork. Servosity does not charge for API access required to run the Servosity skill. Other PSA, RMM, and backup vendors set their own API-access terms. You pay only for whichever AI agent you use (Claude, ChatGPT, Codex, etc.), and those are billed by your AI provider, not by us.

### Can I try it on one client first?

Yes. Every command takes a client / company filter (e.g. `halopsa-cli client card "Acme Corp"`, `servosity-cli company show 4421`). Read-tier commands change nothing; you can try them against your live system safely. For writes, each skill's `governance.md` tags every command with a recommended agent policy - preview with `--dry-run` and approve before the real thing. The safe starting move is a read-only triage against one client, see the output, then widen scope.

### What if my AI doesn't speak MCP?

If your AI doesn't yet support MCP and isn't Claude Code / Codex CLI (which read SKILL.md directly), MSP Skills won't fit yet. Every connector's CLI binary still works standalone in a shell - you can pipe its output into anything. As more AI tools add MCP (the protocol is moving fast in 2026), they'll work with MSP Skills automatically without anything changing on our side.

</details>

## Built and tested live with MSPs

These skills are built and tested with real MSPs running them against their own production systems, live, in our free weekly Build Sessions (Thursdays). An MSP brings a system we have not covered - your PSA, RMM, backup product, or security tool - and we co-build the Claude Code Skill and MCP server live. You watch, you ask, you walk away with a working integration, and every shipped Skill lands here the day it merges.

RSVP for the next one at **[compoundingteams.com/build-sessions](https://compoundingteams.com/build-sessions)**.

## Roadmap

We co-build the next skills live with MSPs in the weekly Build Session. The targets the MSP community asks for most, in demand order:

- **NinjaOne fleet hygiene** (the fastest-growing RMM; silent-failure detector)
- **Autotask PSA** (ConnectWise PSA and HaloPSA shipped - Autotask completes the big three)
- **IT Glue / Hudu** (RMM ticket-to-doc: resolution to documentation)
- **M365 governance / Copilot data-exposure pre-check**
- **Datto RMM, Kaseya VSA, Atera, Syncro**

Want one of these next? Bring the system to a Build Session (above) or open an issue.

## Don't see the system you need?

**Easiest path - tell your AI.** Paste this into Claude Code, Codex, Claude Desktop, or ChatGPT:

> Open an issue on https://github.com/servosity/msp-skills using the skill-request template. The system I want is **[YOUR SYSTEM NAME]** - my one question for the AI would be **"[YOUR QUESTION]"**, I'm on **[Mac or Windows]**, and my MSP has about **[N] techs**. Submit it.

Your AI fills the form and posts the issue. Done. (You'll need to be signed in to GitHub in your browser or have a GitHub CLI token where your AI can see it.)

**Don't have an AI set up yet?** Open the issue directly: **[Submit a skill request →](https://github.com/Servosity/msp-skills/issues/new?template=skill-request.yml)**. First time filing a GitHub issue? See **[docs/requesting-a-skill.md](./docs/requesting-a-skill.md)** for a 90-second walkthrough.

More votes (👍 reactions on an issue) move a system up the roadmap. Share with one MSP friend who'd want the same skill.

## Contribute a Skill or MCP

If your MSP uses a system we have not covered, send a PR. We co-build alongside contributors in Build Sessions when that is easier than going it alone.

A skill PR includes: `SKILL.md` (with `vendor` frontmatter), a `README.md` with the non-affiliation banner, `install.sh` + `install.ps1`, `mcp-install.md` if it ships an MCP server, and ideally `pain-point.md` + `governance.md`. CI enforces the contract (DCO sign-off, frontmatter schema, required files, no secrets, no personal paths). See [CONTRIBUTING.md](./CONTRIBUTING.md) for the full checklist and the non-affiliation banner template.

## About Compounding Teams

MSPs are the channel that brings AI to small business. The durable moat is the [Compounding Teams](https://compoundingteams.com) methodology for running an MSP where every interaction with a tool, a customer, or a system makes the next one better. Loops close, feedback returns to the source, work compounds instead of evaporating. `msp-skills` is the part of that methodology you can install: the executable layer that lets your AI agent operate alongside your team in the same systems, with the same context, every day.

<details>
<summary><strong>Glossary</strong> (for the non-developer)</summary>

- **Skill** - a markdown file (and a binary it drives) that tells a Claude Code / Codex agent how to operate a specific tool. Think of it as a recipe card the AI reads on the fly.
- **MCP** - Model Context Protocol. The open standard that lets AI apps (Claude Desktop, ChatGPT, Cursor, Windsurf, etc.) call tools on a separate server (yours).
- **MCP server** - the small program on your machine that exposes the tools. Every MSP Skills connector ships one (e.g. `halopsa-mcp`, `servosity-mcp`).
- **PSA** - Professional Services Automation. The system MSPs use for tickets, contracts, time, billing. HaloPSA, ConnectWise, Autotask are PSAs.
- **BCDR / Backup and DR** - Business Continuity and Disaster Recovery. Servosity is a BCDR vendor.
- **Cross-client analytics** - questions that span multiple clients ("how many backup failures across all 47 clients last quarter") rather than one ("show me ticket #4421").

</details>

---

**Standards.** Conforms to the open [Agent Skills spec](https://agentskills.io) (Anthropic, Dec 2025; 40+ agents). MCP-compatible - works with any MCP-capable agent including [Hermes](https://hermes-agent.nousresearch.com) and [OpenClaw](https://docs.openclaw.ai), with `metadata.openclaw` frontmatter pre-wired so `openclaw skills install` works on every skill.

Built by [Servosity](https://www.servosity.com). Maintained by Damien Stevens. Apache-2.0 licensed. See [TRADEMARKS.md](./TRADEMARKS.md) for vendor non-affiliation and [SECURITY.md](./SECURITY.md) to report a vulnerability. Methodology: [Compounding Teams](https://compoundingteams.com). Generated CLIs and MCP servers built with [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press).

<!-- footer-releases:start -->
_Last updated: 2026-12-24. Latest releases: [abnormal-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/abnormal-v0.1.15) · [acronis-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/acronis-v0.1.15) · [action1-v0.1.19](https://github.com/servosity/msp-skills/releases/tag/action1-v0.1.19) · [afi-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/afi-v0.1.15) · [appdirect-v0.1.17](https://github.com/servosity/msp-skills/releases/tag/appdirect-v0.1.17) · [apple-business-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/apple-business-v0.1.8) · [atera-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/atera-v0.1.13) · [autotask-v0.1.19](https://github.com/servosity/msp-skills/releases/tag/autotask-v0.1.19) · [auvik-v0.2.16](https://github.com/servosity/msp-skills/releases/tag/auvik-v0.2.16) · [avanan-v0.1.20](https://github.com/servosity/msp-skills/releases/tag/avanan-v0.1.20) · [aws-billing-v0.1.14](https://github.com/servosity/msp-skills/releases/tag/aws-billing-v0.1.14) · [axcient-v0.2.23](https://github.com/servosity/msp-skills/releases/tag/axcient-v0.2.23) · [backup-radar-v0.1.10](https://github.com/servosity/msp-skills/releases/tag/backup-radar-v0.1.10) · [betterstack-v0.1.14](https://github.com/servosity/msp-skills/releases/tag/betterstack-v0.1.14) · [bitdefender-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/bitdefender-v0.1.12) · [blackpoint-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/blackpoint-v0.1.8) · [blumira-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/blumira-v0.1.13) · [cipp-v0.1.16](https://github.com/servosity/msp-skills/releases/tag/cipp-v0.1.16) · [cisco-duo-v0.1.9](https://github.com/servosity/msp-skills/releases/tag/cisco-duo-v0.1.9) · [cisco-meraki-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/cisco-meraki-v0.1.11) · [cisco-umbrella-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/cisco-umbrella-v0.1.8) · [cloudally-v0.2.7](https://github.com/servosity/msp-skills/releases/tag/cloudally-v0.2.7) · [comet-backup-v0.1.6](https://github.com/servosity/msp-skills/releases/tag/comet-backup-v0.1.6) · [connectsecure-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/connectsecure-v0.1.12) · [connectwise-automate-v0.1.14](https://github.com/servosity/msp-skills/releases/tag/connectwise-automate-v0.1.14) · [connectwise-control-v0.1.16](https://github.com/servosity/msp-skills/releases/tag/connectwise-control-v0.1.16) · [connectwise-manage-v0.2.9](https://github.com/servosity/msp-skills/releases/tag/connectwise-manage-v0.2.9) · [connectwise-rmm-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/connectwise-rmm-v0.1.11) · [cork-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/cork-v0.1.15) · [cove-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/cove-v0.1.15) · [crowdstrike-v0.1.18](https://github.com/servosity/msp-skills/releases/tag/crowdstrike-v0.1.18) · [datagate-v0.1.10](https://github.com/servosity/msp-skills/releases/tag/datagate-v0.1.10) · [datto-bcdr-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/datto-bcdr-v0.1.15) · [datto-rmm-v0.1.18](https://github.com/servosity/msp-skills/releases/tag/datto-rmm-v0.1.18) · [datto-saas-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/datto-saas-v0.1.7) · [dnsfilter-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/dnsfilter-v0.1.8) · [domain-cert-tracker-v0.1.6](https://github.com/servosity/msp-skills/releases/tag/domain-cert-tracker-v0.1.6) · [domotz-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/domotz-v0.1.15) · [dropsuite-v0.1.6](https://github.com/servosity/msp-skills/releases/tag/dropsuite-v0.1.6) · [eset-protect-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/eset-protect-v0.1.7) · [exchange-online-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/exchange-online-v0.1.7) · [fortinet-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/fortinet-v0.1.12) · [google-workspace-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/google-workspace-v0.1.12) · [gradient-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/gradient-v0.1.15) · [halopsa-v0.2.28](https://github.com/servosity/msp-skills/releases/tag/halopsa-v0.2.28) · [hook-security-v0.1.3](https://github.com/servosity/msp-skills/releases/tag/hook-security-v0.1.3) · [hubspot-v0.3.3](https://github.com/servosity/msp-skills/releases/tag/hubspot-v0.3.3) · [hudu-v0.1.22](https://github.com/servosity/msp-skills/releases/tag/hudu-v0.1.22) · [huntress-v0.1.18](https://github.com/servosity/msp-skills/releases/tag/huntress-v0.1.18) · [immybot-v0.1.19](https://github.com/servosity/msp-skills/releases/tag/immybot-v0.1.19) · [itglue-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/itglue-v0.1.12) · [jamf-pro-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/jamf-pro-v0.1.7) · [jira-service-management-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/jira-service-management-v0.1.11) · [kaseya-bms-v0.1.16](https://github.com/servosity/msp-skills/releases/tag/kaseya-bms-v0.1.16) · [kaseya-vsa-v0.1.9](https://github.com/servosity/msp-skills/releases/tag/kaseya-vsa-v0.1.9) · [keeper-v0.1.5](https://github.com/servosity/msp-skills/releases/tag/keeper-v0.1.5) · [knowbe4-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/knowbe4-v0.1.15) · [levelio-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/levelio-v0.1.13) · [liongard-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/liongard-v0.1.15) · [maxio-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/maxio-v0.1.15) · [microsoft-graph-v0.2.15](https://github.com/servosity/msp-skills/releases/tag/microsoft-graph-v0.2.15) · [mimecast-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/mimecast-v0.1.7) · [mspbots-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/mspbots-v0.1.13) · [n-central-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/n-central-v0.1.13) · [nerdio-v0.1.18](https://github.com/servosity/msp-skills/releases/tag/nerdio-v0.1.18) · [netsapiens-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/netsapiens-v0.1.8) · [ninjaone-v0.1.28](https://github.com/servosity/msp-skills/releases/tag/ninjaone-v0.1.28) · [pagerduty-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/pagerduty-v0.1.15) · [pandadoc-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/pandadoc-v0.1.12) · [pax8-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/pax8-v0.1.15) · [pipedrive-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/pipedrive-v0.1.12) · [proofpoint-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/proofpoint-v0.1.12) · [proxmox-v0.1.10](https://github.com/servosity/msp-skills/releases/tag/proxmox-v0.1.10) · [prtg-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/prtg-v0.1.8) · [quickbooks-v0.1.22](https://github.com/servosity/msp-skills/releases/tag/quickbooks-v0.1.22) · [quotewerks-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/quotewerks-v0.1.7) · [resourceguru-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/resourceguru-v0.1.12) · [rewst-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/rewst-v0.1.15) · [riverside-fm-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/riverside-fm-v0.1.11) · [rocketcyber-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/rocketcyber-v0.1.15) · [rootly-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/rootly-v0.1.12) · [runzero-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/runzero-v0.1.15) · [saas-alerts-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/saas-alerts-v0.1.8) · [salesbuildr-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/salesbuildr-v0.1.15) · [sentinelone-v0.2.11](https://github.com/servosity/msp-skills/releases/tag/sentinelone-v0.2.11) · [servosity-v0.6.20](https://github.com/servosity/msp-skills/releases/tag/servosity-v0.6.20) · [sherweb-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/sherweb-v0.1.13) · [skykick-v0.1.13](https://github.com/servosity/msp-skills/releases/tag/skykick-v0.1.13) · [sonicwall-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/sonicwall-v0.1.11) · [sophos-central-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/sophos-central-v0.1.11) · [superops-v0.1.21](https://github.com/servosity/msp-skills/releases/tag/superops-v0.1.21) · [syncro-v0.1.12](https://github.com/servosity/msp-skills/releases/tag/syncro-v0.1.12) · [synology-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/synology-v0.1.7) · [tactical-rmm-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/tactical-rmm-v0.1.15) · [td-synnex-v0.1.9](https://github.com/servosity/msp-skills/releases/tag/td-synnex-v0.1.9) · [threatdown-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/threatdown-v0.1.11) · [threatlocker-v0.3.18](https://github.com/servosity/msp-skills/releases/tag/threatlocker-v0.3.18) · [threecx-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/threecx-v0.1.7) · [unifi-network-v0.1.14](https://github.com/servosity/msp-skills/releases/tag/unifi-network-v0.1.14) · [veeam-v0.1.15](https://github.com/servosity/msp-skills/releases/tag/veeam-v0.1.15) · [vsphere-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/vsphere-v0.1.7) · [warranty-v0.1.7](https://github.com/servosity/msp-skills/releases/tag/warranty-v0.1.7) · [watchguard-v0.1.11](https://github.com/servosity/msp-skills/releases/tag/watchguard-v0.1.11) · [windows-server-v0.1.6](https://github.com/servosity/msp-skills/releases/tag/windows-server-v0.1.6) · [wordpress-v0.1.14](https://github.com/servosity/msp-skills/releases/tag/wordpress-v0.1.14) · [xero-v0.1.16](https://github.com/servosity/msp-skills/releases/tag/xero-v0.1.16) · [zammad-v0.1.19](https://github.com/servosity/msp-skills/releases/tag/zammad-v0.1.19) · [zoom-phone-v0.1.8](https://github.com/servosity/msp-skills/releases/tag/zoom-phone-v0.1.8)._
<!-- footer-releases:end -->
