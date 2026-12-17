# Nizlo RMM + AI for MSP and IT operations

> Vendor-contributed Nizlo integration, maintained by Nizlo. This contribution is
> hosted in the Servosity `msp-skills` community repository; Servosity is not
> affiliated with, endorsed by, or sponsored by Nizlo.

Use an AI agent to inspect a Nizlo workspace without giving it a mutation
surface. This skill ships a small standard-library Python helper for read-only
dashboard, customer, site, endpoint, and alert queries through Nizlo's
permission-limited personal access token API.

This Claude Code Skill is also readable by other agent-skill runtimes. It ships
no MCP server; the narrow local helper keeps the initial authority surface easy
to inspect.

## What it can answer

- How many endpoints are online, offline, servers, or awaiting reboot?
- Which active endpoints are offline or need attention?
- Which endpoints have not been seen for seven days, grouped by customer with
  their last-seen time and operating system?
- Which customers and sites match an operational search?
- Which critical or warning alerts are still active?
- What does the current fleet summary show before a maintenance window?

## Deliberately read-only

The helper permits only five GET routes. It cannot run scripts, create jobs,
change policies, acknowledge alerts, edit customers, or modify any other tenant
state. This keeps the first contribution useful for triage while making its
authority easy to review.

The [public OpenAPI contract](https://nizlo.com/openapi.json) documents the
customer, site, endpoint, and alert lists. The `dashboard` command uses the
separate console summary route. If an authorized deployment does not expose
that route, use the endpoint and alert lists for fleet triage.

## Quick start

1. In Nizlo, open **Admin > API access** and create a short-lived personal token
   with the minimum permissions required.
2. Put the one-time value in `NIZLO_API_TOKEN` locally, read at a hidden
   prompt (`read -rs NIZLO_API_TOKEN && export NIZLO_API_TOKEN` on macOS or
   Linux; `$env:NIZLO_API_TOKEN = Read-Host -MaskInput 'Nizlo token'` in
   PowerShell 7.1+). Never paste it into chat or commit it.
3. Run the offline check, then a read-only query (use `python` instead of
   `python3` on Windows):

```bash
python3 skills/nizlo/scripts/nizlo_api.py --selfcheck
python3 skills/nizlo/scripts/nizlo_api.py dashboard
python3 skills/nizlo/scripts/nizlo_api.py devices --status offline --page-size 100
python3 skills/nizlo/scripts/nizlo_api.py stale-endpoints --days 7
python3 skills/nizlo/scripts/nizlo_api.py alerts --status active --severity critical
```

The `stale-endpoints` workflow retrieves all active endpoint pages, applies the
requested UTC cutoff locally, and groups matching endpoints by customer ID and
name so same-named customers remain separate. Its JSON includes each endpoint's
ID, display name or hostname, OS, and exact `lastSeenAt` value; endpoints never
seen are included with a null timestamp.

Nizlo Cloud uses `https://app.nizlo.com/api/v1` by default. If Nizlo gives you
a different API root, set `NIZLO_BASE_URL` to it yourself. The helper accepts
only `https://` hosts on `nizlo.com` or its subdomains, because the token is
sent to that origin; there is deliberately no command-line flag for it.

## Authentication model

Personal access tokens are tenant-bound, time-limited, revocable, and scoped to
an explicit permission set that is intersected with the technician's current
role. The secret is shown once. Browser sessions, not bearer tokens, manage the
token lifecycle.

## Verification status

The helper includes an offline self-check for routing, redaction, and stale
endpoint grouping. This contribution has been checked against the vendor-owned
API contract and sandbox; it is not presented as independent MSP live
verification.

## License

Apache-2.0.
