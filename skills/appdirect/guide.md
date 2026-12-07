# AppDirect CLI

**Every documented AppDirect marketplace operation in one binary, plus offline sync and billing-reconciliation joins.**

AppDirect partners manage thousands of subscriptions across hundreds of companies through a click-heavy console or hand-rolled curl with hourly-expiring OAuth tokens. This CLI mints and caches tokens invisibly, wraps the full marketplace REST surface (subscriptions, companies, users, billing, assisted sales, catalog), and syncs it all to local SQLite so commands like 'reconcile', 'subs changed', and 'pipeline' answer cross-entity questions no console screen can.

## Install

This CLI ships as a Claude Code Skill and MCP server in [Servosity/msp-skills](https://github.com/Servosity/msp-skills). The installer downloads the `appdirect-cli` and `appdirect-mcp` binaries into `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows). It does not register the skill with your agent and writes no MCP client config - see [mcp-install.md](./mcp-install.md) for that wire-up.

1. macOS / Linux:
   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/appdirect-v0.1.15/skills/appdirect/install.sh)
   ```
2. Windows (PowerShell):
   ```powershell
   iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/appdirect-v0.1.15/skills/appdirect/install.ps1 | iex
   ```
3. Verify: `appdirect-cli --version`
4. Ensure `~/.local/bin` (macOS / Linux) or `%LOCALAPPDATA%\Programs\msp-skills` (Windows) is on `$PATH`.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed until verification succeeds.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=appdirect). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install Servosity/msp-skills/skills/appdirect --force
```

Inside a Hermes chat session:

```bash
/skills install Servosity/msp-skills/skills/appdirect --force
```

Hermes [speaks MCP natively](https://hermes-agent.nousresearch.com), so it can also use the `appdirect-mcp` server directly - same install path, same environment variables. Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

> Install the appdirect skill from https://github.com/Servosity/msp-skills/tree/main/skills/appdirect. The skill defines how its required CLI (`appdirect-cli`) can be installed via the `openclaw:` frontmatter block.

OpenClaw isn't generally available yet; the frontmatter wiring is pre-shipped and will activate the moment OpenClaw launches.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle  -  Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/Servosity/msp-skills/releases?q=appdirect).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `APPDIRECT_CLIENT_ID` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Servosity/msp-skills/appdirect-v0.1.15/skills/appdirect/install.sh)          # macOS / Linux
```
```powershell
iwr -useb https://raw.githubusercontent.com/Servosity/msp-skills/appdirect-v0.1.15/skills/appdirect/install.ps1 | iex            # Windows
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "appdirect": {
      "command": "appdirect-mcp",
      "env": {
        "APPDIRECT_CLIENT_ID": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`appdirect-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `APPDIRECT_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `APPDIRECT_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export APPDIRECT_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
appdirect-mcp --transport http
```

Set `APPDIRECT_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

AppDirect uses OAuth 2.0 client-credentials per marketplace. Create an API client in your marketplace settings (Settings > API Clients), then set three environment variables: APPDIRECT_BASE_URL (your marketplace's API root, e.g. https://marketplace.appdirect.com/api), APPDIRECT_CLIENT_ID, and APPDIRECT_CLIENT_SECRET. The CLI mints bearer tokens from /oauth2/token on your marketplace host (or APPDIRECT_TOKEN_URL) automatically and re-mints on expiry - no manual token handling. Client-credentials grants are limited to the ROLE_PARTNER and ROLE_PARTNER_READ scopes; user-context endpoints outside those scopes will return 403.

## Quick Start

```bash
# Verify configuration and connectivity before touching the API
appdirect-cli doctor --dry-run

# Pull companies, subscriptions, invoices, and payments into the local store
appdirect-cli sync --full

# Flag billing mismatches across every company before month-close
appdirect-cli reconcile --since 30d

# See what was created, ended, or went inactive this week
appdirect-cli subs changed --since 7d

# Find a company, user, or product across everything synced
appdirect-cli search "acme" --limit 10

```

## Unique Features

### Local joins that close the books
- **`reconcile`**  -  Flag active subscriptions with no matching invoice, orphan invoices, and failed or unpaid payments across every company before month-close.

  _Reach for this when asked whether billing matches reality across the marketplace  -  it answers in one call what otherwise takes hundreds of per-company console lookups._

  ```bash
  appdirect-cli reconcile --since 30d --agent
  ```
- **`payments unpaid`**  -  List failed or unavailable-gateway payments across all companies, sorted by amount and age.

  _Use this for the weekly failed-payment chase instead of paging through company billing screens._

  ```bash
  appdirect-cli payments unpaid --since 7d --json
  ```
- **`company show`**  -  One customer's full picture - subscriptions, invoices, and open opportunities, and the command that lists its users - in a single view.

  _Pick this for onboarding or support questions about a specific customer instead of four separate API calls._

  ```bash
  appdirect-cli company show 12345678-aaaa-bbbb-cccc-1234567890ab --json
  ```

### Change radar
- **`subs changed`**  -  See subscriptions created, ended, or in an inactive status (suspended/cancelled/failed) across all companies in a time window.

  _Use this for churn checks and weekly change review across the whole marketplace._

  ```bash
  appdirect-cli subs changed --since 7d --json
  ```

### Pipeline as data
- **`pipeline`**  -  Roll up the assisted-sales pipeline by status or owner with opportunity counts and ages.

  _Use this when asked for a pipeline rollup by status or owner instead of opening each opportunity._

  ```bash
  appdirect-cli pipeline --group-by status --agent
  ```
- **`pipeline stale`**  -  Find open opportunities created more than N days ago, oldest first.

  _Use this to surface stalled deals before they die quietly._

  ```bash
  appdirect-cli pipeline stale --days 14 --json
  ```

## Recipes

### Month-close billing reconciliation

```bash
appdirect-cli reconcile --since 30d --agent --select findings.kind,findings.subscriptionId,findings.companyName
```

Narrow the reconciliation report to just the mismatch type, subscription, and company for fast agent triage.

### Weekly failed-payment chase

```bash
appdirect-cli payments unpaid --since 7d --json
```

Failed or unavailable-gateway payments across all companies, sorted by amount and age.

### What changed this week

```bash
appdirect-cli subs changed --since 7d --json
```

Cross-company subscription lifecycle diff - created, ended, or in an inactive status.

### Pipeline review before forecast call

```bash
appdirect-cli pipeline --group-by status --agent
```

Opportunity counts and ages rolled up by status from the local store.

### Customer snapshot for a support ticket

```bash
appdirect-cli company show 12345678-aaaa-bbbb-cccc-1234567890ab --json
```

Users, subscriptions, invoices, and open opportunities for one company in a single payload.

## Usage

Run `appdirect-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `APPDIRECT_CONFIG_DIR`, `APPDIRECT_DATA_DIR`, `APPDIRECT_STATE_DIR`, or `APPDIRECT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `APPDIRECT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export APPDIRECT_HOME=/srv/appdirect
appdirect-cli doctor
```

On Windows (PowerShell):

```powershell
$env:APPDIRECT_HOME = "C:\ProgramData\appdirect"
appdirect-cli doctor
```

Under `APPDIRECT_HOME=/srv/appdirect`, the four dirs resolve to `/srv/appdirect/config`, `/srv/appdirect/data`, `/srv/appdirect/state`, and `/srv/appdirect/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:APPDIRECT_HOME = "C:\srv\appdirect"
appdirect-cli doctor
```

Under `$env:APPDIRECT_HOME = "C:\srv\appdirect"`, the four dirs resolve to `C:\srv\appdirect\config`, `C:\srv\appdirect\data`, `C:\srv\appdirect\state`, and `C:\srv\appdirect\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "appdirect": {
      "command": "appdirect-mcp",
      "env": {
        "APPDIRECT_HOME": "/srv/appdirect"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `APPDIRECT_DATA_DIR` overrides an explicit `--home` for that kind. Use `APPDIRECT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `APPDIRECT_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `appdirect-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are never cached on disk. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `appdirect-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `appdirect-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `APPDIRECT_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `APPDIRECT_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### account

Manage account

- **`appdirect-cli account resource-company-create-active-user-post`** - Create a marketplace user with membership in the given company.

The created user is active, and is associated with the specified company (membership).
User is set with a temporary password; the password is emailed to the recipients specified in the request body.

The domain part of the user's email address must match one of the verified domains associated with the company the user will be created in.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-create-company-membership-patch`** - Update role assignments for one or more company memberships (users).

API clients acting on behalf of an end user must first call [Read assignable roles for company membership](#read-assignable-roles-for-company-membership) to retrieve the list of roles they are allowed to update.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-create-company-membership-post`** - Add a new or existing user as a member of a marketplace company.

If no user exists with the given email address a new user account ([Users](#users)) will be created. Use the allowLogin body parameter to control if a new user account should be invited to the marketplace with login access or created as a managed user without login access. See [CreateUserAccountV2](#createuseraccountv2) for more information on the allowLogin parameter.

Depending on channel configuration, an invited membership is either created immediately, or when the invited user accepts the invitation.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-create-company-post`** - Create a new marketplace company
- **`appdirect-cli account resource-company-delete-company-membership-delete`** - Delete a marketplace user's company membership.

If this is the only company the user was member of, user is marked as deleted.
A user that has active entitlements, owns products or is externally managed can't be deleted.
- **`appdirect-cli account resource-company-get-invited-users-get`** - Retrieve a marketplace company's user invitations.
- **`appdirect-cli account resource-company-get-verified-domains-get`** - Retrieve a marketplace company's verified domains.
- **`appdirect-cli account resource-company-invite-csvusers-post`** - Invite multiple users to a marketplace company using a CSV file.
This method expects a Content-Type request header with a value of “multipart/form-data”, “text/plain” or “text/csv”.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-invite-managed-user-post`** - Invite a managed user as a member of a marketplace company. If the user is a member of a managed company, the managed company identifier must be used in this request. The operation will then also convert the managed company to a regular company.
- **`appdirect-cli account resource-company-invite-users-post`** - Invite multiple users to a marketplace company using list of Invitation resources.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-partial-update-company-membership-patch`** - Enable or disable marketplace user's company membership.

This only changes the user company membership's enabled status; all other attributes are ignored.
- **`appdirect-cli account resource-company-patch-company-patch`** - Partially update marketplace company account information. This only adds or updates the values for the properties that you include in the call; all other properties are ignored.
- **`appdirect-cli account resource-company-read-all-companies-get`** - Retrieve all marketplace companies.</br></br>Rate limit: Bucket size is 20 requests, with a leak rate of 5 requests per second.<br></br>Rate limit uses [leaky bucket algorithm](https://en.wikipedia.org/wiki/Leaky_bucket). Usage of a leaky bucket algorithm allows client applications to make an unlimited number of requests over a large time horizon but prevents excessively large bursts over a short one.
- **`appdirect-cli account resource-company-read-assignable-roles-get`** - Retrieve marketplace roles that can be assigned by this company membership.
- **`appdirect-cli account resource-company-read-company-activities-get`** - Retrieve company or user activities.

The displayType parameter dictates whether activities for the given user or activities for the whole company are returned.
- **`appdirect-cli account resource-company-read-company-get`** - Retrieve a marketplace company by ID or external ID. If you use the ID, you can omit a prefix or use 'id:' as the prefix. If you use the external ID, you must always specify the 'externalId:' prefix.
- **`appdirect-cli account resource-company-read-company-membership-get`** - Retrieve a marketplace user's company membership information.
- **`appdirect-cli account resource-company-read-company-memberships-get`** - List a marketplace company's user memberships.
- **`appdirect-cli account resource-company-read-domain-get`** - Get a specific company domain
- **`appdirect-cli account resource-company-read-domains-get`** - Retrieve a marketplace company's domains.
- **`appdirect-cli account resource-company-read-user-assignments-get`** - Retrieve a marketplace user's application assignments.

Returns assignments that are not FAILED or CANCELLED.
- **`appdirect-cli account resource-company-read-user-checklist-get`** - Retrieve a marketplace user's checklist.
- **`appdirect-cli account resource-company-request-purchase-post`** - Request to purchase an application for the given marketplace company and user.

This causes an email notification to be sent to company administrators (system and billing admins).
- **`appdirect-cli account resource-company-revoke-invitation-delete`** - Revoke a user's invitiation to a marketplace company.
- **`appdirect-cli account resource-company-update-company-membership-put`** - Update a marketplace user's company membership.

Updates the following roles based on the provided user company membership data: Product Support, Sales Support, Reseller Manager, Customer Support, Reseller, Billing Admin, Company Admin, Developer.
This also enables/disables the membership based on provided user company membership data.

**Note: You cannot set the Marketplace Manager role through the API.**
- **`appdirect-cli account resource-company-update-company-picture-put`** - Update a marketplace company’s profile picture, for example, with an image of a logo.
This method requires a Content-Type request header with a value of “multipart/form-data”. The updated company resource is returned.
- **`appdirect-cli account resource-company-update-company-put`** - Update a marketplace company.
- **`appdirect-cli account resource-group-batch-create-or-update-group-memberships-post`** - Create batched group memberships change requests.
- **`appdirect-cli account resource-group-create-post`** - Create a user group for a marketplace company.
- **`appdirect-cli account resource-group-delete-delete`** - Delete a user group for the requested marketplace company.
- **`appdirect-cli account resource-group-delete-group-membership-delete`** - Delete a user from a marketplace company's user group.
- **`appdirect-cli account resource-group-read-all-get`** - Retrieve a marketplace company's user groups.
- **`appdirect-cli account resource-group-read-company-groups-for-user-get`** - Retrieve the list of groups the company membership is in.
- **`appdirect-cli account resource-group-read-get`** - Retrieve a marketplace company's user group.
- **`appdirect-cli account resource-group-read-group-membership-get`** - Retrieve a user/company membership resource.
- **`appdirect-cli account resource-group-read-group-memberships-get`** - List members of a user group for the requested marketplace company.
- **`appdirect-cli account resource-group-save-group-membership-put`** - Add a user to marketplace company's user group.
- **`appdirect-cli account resource-group-update-put`** - Update user group for the requested marketplace company.
- **`appdirect-cli account resource-invitation-update-invitation-with-registration-post`** - Accept a user's invitation to a marketplace company
- **`appdirect-cli account resource-my-apps-read-app-by-pending-id`** - Retrieve a marketplace user's application when assignment is pending.
- **`appdirect-cli account resource-my-apps-read-app-by-user-entitlement`** - Retrieve a marketplace user's application when assignment is complete.
- **`appdirect-cli account resource-my-apps-read-apps`** - List all applications assigned to a marketplace company user.
- **`appdirect-cli account resource-my-apps-update-apps-order`** - Update the order in which applications will should show up on the MyApps page.
- **`appdirect-cli account resource-read-company-assignable-roles-get`** - Retrieves a list of marketplace roles that the current, logged-in user can assign to any user in any marketplace company.
- **`appdirect-cli account resource-subscription-create-subscription-assignment-post`** - Create an application assignment for a marketplace user.
- **`appdirect-cli account resource-subscription-delete-subscription-assignment-delete`** - Delete a marketplace user's application assignment.
- **`appdirect-cli account resource-subscription-read-saml-certificate-get`** - Retrieve a subscriptions's public SAML verification certificate.
- **`appdirect-cli account resource-subscription-read-saml-info-get`** - Retrieve a subscription's SAML metadata.
- **`appdirect-cli account resource-subscription-read-subscription-assignment-count-head`** - Retrieve the number of users assigned to a subscription.
- **`appdirect-cli account resource-subscription-read-subscription-assignment-get`** - Retrieve a marketplace user's application assignment for a given subscription.
- **`appdirect-cli account resource-subscription-read-subscription-assignments-get`** - Retrieve the list of marketplace application assignments for the given subscription.
- **`appdirect-cli account resource-subscription-request-subscription-reactivation-post`** - Send a subscription reactivation request.

This endpoint sends a notification to the subscription owner.
If company-wide billing is enabled, this endpoint also sends a notification to all company administrators (Company Admin and Billing Admin).
- **`appdirect-cli account resource-user-patch-user-profile-patch`** - Update a marketplace user's profile. Also marks user's checklist with profile as completed.
- **`appdirect-cli account resource-user-read-all-users-get`** - Retrieves all marketplace users
- **`appdirect-cli account resource-user-read-reseller-user-get`** - Reads a reseller user's company associations
- **`appdirect-cli account resource-user-read-user-get`** - Retrieves a marketplace user by ID or external ID. If you use the ID, you can omit a prefix or use 'id:' as the prefix. If you use the external ID, you must always specify the 'externalId:' prefix.
- **`appdirect-cli account resource-user-read-user-memberships-get`** - Retrieve a user's company memberships.
- **`appdirect-cli account resource-user-read-user-profile-get`** - Retrieve profile information for a marketplace user.
- **`appdirect-cli account resource-user-set-temporary-password-put`** - Set a temporary password for the given marketplace user.
User must be active and specified password must meet user's company password policy.
Effective company is the last company used by the user.
- **`appdirect-cli account resource-user-update-current-company-put`** - Update a marketplace user's last used company.
- **`appdirect-cli account resource-user-update-inactive-user-patch`** - Activate a marketplace user using its associated activation token.
- **`appdirect-cli account resource-user-update-user-patch`** - Update ('patch') one or more fields in the user details. This only adds or updates the values for the properties that you include in the call; all other properties, and data already saved for them, are ignored
- **`appdirect-cli account resource-user-update-user-picture-put`** - Update a marketplace user’s profile picture.
This method expects a Content-Type request header with a value of “multipart/form-data”. The updated user resource is returned.
- **`appdirect-cli account resource-user-update-user-profile-put`** - Update a marketplace user's profile. Also marks user's checklist with profile as completed.
- **`appdirect-cli account resource-user-update-user-put`** - Updates a marketplace user

### app-market

Manage app market

- **`appdirect-cli app-market create-payment-method`** - When using a token, the validated payment method is assigned to the current user on the current marketplace. When providing all of the payment method data, the payment gateway is called, and the payment method is validated and assigned to the user.
- **`appdirect-cli app-market create-payment-method-token`** - Calls the payment gateway to validate the payment method, which is not yet associated with a user. A front-end should call this endpoint directly, not a back-end. Requires a public developer key (use the AD-Public-Developer-Key header), which you must obtain from AppDirect.
- **`appdirect-cli app-market create-transfer-method`** - Creates a new Transfer Method for the requesting (authenticated) user
- **`appdirect-cli app-market create-transfer-platform-configuration`** - Create a transfer platform configuration in the marketplace of the current user
- **`appdirect-cli app-market delete-payment-method`** - The payment method is deleted from the system and cannot be used anymore.
- **`appdirect-cli app-market delete-transfer-method`** - Deletes the transfer method with the specified ID
- **`appdirect-cli app-market delete-transfer-platform-configuration`** - Deletes the specified transfer platform configuration. It cannot be used anymore
- **`appdirect-cli app-market get-default-payment-methods`** - Returns the default payment methods for the specified user in the specified company
- **`appdirect-cli app-market get-payment-method-types`** - Returns all supported Payment Method Types. These are the only types of payment method that can be created.
- **`appdirect-cli app-market get-payment-methods`** - Returns all available payment methods for the specified user in the specified company.
- **`appdirect-cli app-market get-transfer-method`** - Retrieves the Transfer Method for the given ID
- **`appdirect-cli app-market get-transfer-methods`** - Retrieves the transfer methods associated with the requesting (authenticated) user
- **`appdirect-cli app-market get-transfer-platform-configuration`** - Retrieves the transfer platform configuration by ID
- **`appdirect-cli app-market get-transfer-platform-configurations`** - Retrieves all transfer platform configurations for the marketplace of the current user
- **`appdirect-cli app-market set-default-payment-method`** - Sets a default payment method for the specified user
- **`appdirect-cli app-market update-transfer-platform-configuration`** - Updates the specified transfer platform configuration

### app-reseller

Manage app reseller

- **`appdirect-cli app-reseller resource-account-v1-company-api-detail-get`** - Retrieves the current reseller company details.
- **`appdirect-cli app-reseller resource-account-v1-company-api-get-get`** - Retrieves companies depending on context: in the Reseller context, this endpoint lists all companies linked to the current reseller company; in the Reseller Manager context, it lists all referral and reseller companies in the current marketplace
- **`appdirect-cli app-reseller resource-account-v1-company-api-post-post`** - Create a new company linked to the current reseller.
- **`appdirect-cli app-reseller resource-account-v1-customer-company-association-api-delete-delete`** - Deletes a company association.
- **`appdirect-cli app-reseller resource-account-v1-customer-company-association-api-get-get`** - Retrieves all customer company associations. This request requires either the Reseller company ID or the Customer company ID, which you can retrieve with the [List companies](#list-companies) request.
- **`appdirect-cli app-reseller resource-account-v1-customer-company-association-api-post-post`** - Creates an association (link) between a customer company and a reseller company.
- **`appdirect-cli app-reseller resource-account-v1-user-api-get-get`** - In the Reseller Manager context, this request retrieves all Resellers and Referral users. In the Reseller context, it retrieves all users that belong to companies linked to the reseller.
- **`appdirect-cli app-reseller resource-account-v1-user-api-post-post`** - Create a new user in a company linked to the Reseller company.
- **`appdirect-cli app-reseller resource-account-v1-user-detail-api-get-get`** - Get a single user details
- **`appdirect-cli app-reseller resource-billing-v1-assignment-api-delete`** - Unassign a product from a user.
- **`appdirect-cli app-reseller resource-billing-v1-order-uiapi-get`** - Retrieves a list of all user orders of a linked company. You can filter the list using optional query parameters.
- **`appdirect-cli app-reseller resource-billing-v1-subscription-api-delete`** - Note: This endpoint is being deprecated. // Cancel a subscription on behalf of a user who is a member of a company linked to the current reseller
- **`appdirect-cli app-reseller resource-billing-v1-subscription-api-get`** - Note: This endpoint is being deprecated. // Retrieves a list of all user subscriptions of a linked company. You can filter the list using optional query parameters.
- **`appdirect-cli app-reseller resource-billing-v1-subscription-api-get-one`** - Note: This endpoint is being deprecated. // Read a subscription by ID
- **`appdirect-cli app-reseller resource-billing-v1-subscription-api-post`** - Note: This endpoint is being deprecated. // Create a new subscription on behalf of a user who is a member of a marketplace company linked to the current reseller company
- **`appdirect-cli app-reseller resource-billing-v1-subscription-api-put`** - Note: This endpoint is being deprecated. // Upgrade or downgrade a subscription on behalf of a user who is a member of a marketplace company linked to the current reseller company.<br/>When you upgrade or downgrade subscriptions, you must provide both the paymentPlanId and the orderLines objects in the request even if the units are not changing.
- **`appdirect-cli app-reseller resource-v1-payment-method-api-get`** - Deletes a user's payment methods
- **`appdirect-cli app-reseller resource-v1-payment-method-api-post`** - Creates a payment method on behalf of the specified user
- **`appdirect-cli app-reseller resource-v1-payment-methods-api-get`** - Retrieves a list of the specified user's payment methods
- **`appdirect-cli app-reseller resource-v1-subscription-assignment-api-get`** - Retrieves a list of assignments for a given subscription. You can filter the list using optional query parameters.
- **`appdirect-cli app-reseller resource-v1-subscription-assignment-api-post`** - Assign a seat of a purchased product to a user who is a member of a linked marketplace company
- **`appdirect-cli app-reseller sellable-product-editions-catalog-v1-api-get-get`** - Get product editions, costs and markups.
- **`appdirect-cli app-reseller sellable-products-catalog-v1-api-get-get`** - Retrieve all products that a Reseller can sell.

### appdirect-sync

Manage appdirect sync

- **`appdirect-cli appdirect-sync resource-developer-account-create-developer-account-post`** - This call creates a developer account. Maximum of global requests of 20 per 2 seconds.
- **`appdirect-cli appdirect-sync resource-developer-account-expire-developer-account-post`** - This call expires a developer account. Maximum of global requests of 20 per 2 seconds.
- **`appdirect-cli appdirect-sync resource-user-assign-user-post`** - This call assigns a user. Maximum of global requests of 20 per 2 seconds.
- **`appdirect-cli appdirect-sync resource-user-unassign-user-post`** - This call unassigns a user. Maximum of global requests of 20 per 2 seconds.
- **`appdirect-cli appdirect-sync user-assignment-get`** - This call retrieves a user assignment. Maximum of global requests of 20 per 2 seconds.

### appwise

Manage appwise

- **`appdirect-cli appwise disconnecting`** - Disconnects an existing user account from Search. To access this API, you must configure product-scoped OAuth2 authentication for the application.
- **`appdirect-cli appwise events`** - Publishes content events that contain new or changed data in referenced resources. To access this API, you must configure product-scoped OAuth2 authentication for your application.
- **`appdirect-cli appwise provisioning`** - Creates a new user connection for Search. A connection (accountName) associates the app (application UUID) and user information (userId, companyId, and handle). The connection is used to, for example, identify events related to the user's app account. accountName Format: {user_handle}@{user_uuid}@{company_uuid}
Note: Application UUID = Product UUID
- **`appdirect-cli appwise users-index-search`** - Search a unified index of content derived from a user's connected accounts. Requires a user-based token.

### assisted-sales

Manage assisted sales

- **`appdirect-cli assisted-sales add-items`** - Add one or more items to an opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales apply-discount`** - Apply a discount to an opportunity. More than one discount (one per call) can be applied to an opportunity. The response is an updated opportunity summary.
The discount is applied to all eligible products. However, redemption limits apply. When the redemption limits exceed the contents of the opportunity, the discount is not applied.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales change-owner`** - Changes the owner of an opportunity. When the owner changes, all products are removed from the opportunity.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales clone-opportunity`** - Clone an existing opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales create-opportunity`** - Creates a new opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales create-or-update-shipping-address`** - Create or replace a shipping address for physical goods that require one on an opportunity. There is one shipping address per opportunity.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales create-quote`** - Creates a quote version from a quote source

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales delete-opportunities`** - Removes a list of opportunities

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales delete-opportunity-item`** - Removes an item from the opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales edit-item`** - Edit an item on the opportunity.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales execute-action`** - Execute the action passed by the parameter on the quote version

Required: Accept-Language header with Locale format. For example: en-US"
- **`appdirect-cli assisted-sales finalize-opportunity`** - Finalize an opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales get-opportunity-validation-results`** - Retrieve the latest validation results for an opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales get-quote-by-id`** - Get a quote version from a quote ID

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales get-required-fields-definitions`** - For a customer/sales agent combination, returns the vendor-required fields for one or more products, and a description of the fields. Request can be made before or after an opportunity is created. It returns the fields that will be required, and any values previously saved on the AppDirect platform that can be prepopulated when an opportunity is created. It does not return required field values edited, added, or saved with an opportunity.

Some vendors (for example, Microsoft) have business rules that exclude required fields from the response when the vendor already has the information stored on their platform for the customer/sales agent/product combination.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales get-shipping-address`** - Retrieve the shipping address for the opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-items`** - Lists all items in an opportunity.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-opportunities`** - Retrieve a list of opportunities. Returned opportunities are limited to role visibility: 
 Marketplace Manager, Partner, Partner Read: all opportunities. 
 Reseller Manager: all opportunities owned by Reseller companies. 
 Reseller, SSR: all opportunities owned by the company to which the Reseller or SSR belongs. 
 When users have multiple roles, visibility is the sum of visibility for all their roles. 
 Additional filter parameters are available for some roles.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-opportunity`** - Read an opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-opportunity-summary`** - Read the pricing summary of an opportunity

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-pricing-plan-costs`** - Read initial costs for a pricing plan of an opportunity item.

'Required: Accept-Language' header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-pricing-plan-costs-without-opportunity`** - Read initial costs for a pricing plan of an opportunity item without specifying an opportunity.

'Required: Accept-Language' header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales read-quotes`** - List quote versions based on a source type and ID

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales remove-discount`** - Remove a discount from an opportunity. The response is an updated opportunity summary.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales request-opportunity-review`** - Submit the opportunity to the manager for review. After it is submitted, the sales agent cannot modify the opportunity. Managers can still modify and finalize it.

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales update-opportunity`** - Updates an existing opportunity: name, purchase effective date and purchase custom attributes

Required: Accept-Language header with Locale format. For example: en-US
- **`appdirect-cli assisted-sales update-required-fields-on-items`** - Update required fields for all products from the same vendor on an opportunity, with identical required field values.

When a vendor requires the same required fields for all products (also known as vendor 'cart level' required fields), the required field values must be identical for all the vendor's products on an opportunity. To ensure all values remain identical, always include the itemIds for all the vendor's products on the opportunity in the array, even if required field values are already saved for some items.

Warning: Previously saved required field values for the items in the array will be removed.

Required: Accept-Language header with Locale format. For example: en-US

### billing

Manage billing

- **`appdirect-cli billing resource-other-change-subscription-put`** - Change the specified subscription for the specified user and company with the provided data.</br>You cannot perform assisted sales, in which the buyer purchases a product for or on behalf of someone else, through the API.</br>When you use the Change Subscription Details request to update a subscription that was created though the user interface as an assisted sale, a new order is created for the specified user ID and company. Because the new order is not created as an assisted sale, the salesSupportUser parameter is returned with a value of null.
- **`appdirect-cli billing resource-other-create-payment-instrument-post`** - Create a payment instrument for the given user and company using the provided data
- **`appdirect-cli billing resource-other-create-subscription-post`** - Create a subscription for the given user and company using the provided data
- **`appdirect-cli billing resource-other-delete-payment-instrument-delete`** - Delete a payment instrument
- **`appdirect-cli billing resource-other-patch-invoice-patch`** - Currently only used to void an invoice by updating the invoice status
- **`appdirect-cli billing resource-other-pay-invoice-post`** - If the invoice is unpaid, will process the payment and return the result. Will return an exception otherwise
- **`appdirect-cli billing resource-other-preview-change-subscription-put`** - Preview the changes for the given subscription using the provided data
- **`appdirect-cli billing resource-other-preview-create-subscription-post`** - Preview creating a subscription for the given user and company using the provided data
- **`appdirect-cli billing resource-other-read-company-invoices-get`** - List all of the invoices for the given company
- **`appdirect-cli billing resource-other-read-company-payments-get`** - List all of  the payments for the given company
- **`appdirect-cli billing resource-other-read-company-purchase-orders-get`** - List all of the purchase orders for the given company
- **`appdirect-cli billing resource-other-read-company-subscriptions-get`** - List all of the subscriptions for the given company
- **`appdirect-cli billing resource-other-read-default-payment-instrument-get`** - Retrieve the default payment instrument for a given user and company
- **`appdirect-cli billing resource-other-read-invoice-get`** - Retrieve an Invoice
- **`appdirect-cli billing resource-other-read-invoice-payments-get`** - List all payment data for an invoice
- **`appdirect-cli billing resource-other-read-invoices-get`** - List all invoice data
- **`appdirect-cli billing resource-other-read-order-invoices-get`** - List all purchase order invoices
- **`appdirect-cli billing resource-other-read-order-payments-get`** - List all purchase order payments
- **`appdirect-cli billing resource-other-read-payment-get`** - Retrieve a payment given its payment number
- **`appdirect-cli billing resource-other-read-payment-instrument-get`** - Retrieve a payment instrument
- **`appdirect-cli billing resource-other-read-payment-invoices-get`** - List all invoices attached to a given payment
- **`appdirect-cli billing resource-other-read-payments-get`** - List all payments matching the input filters
- **`appdirect-cli billing resource-other-read-purchase-order-get`** - Retrieve a purchase order.</br></br>Rate limit: Bucket size is 20 requests, with a leak rate of 4 requests per second.<br></br>Rate limit uses [leaky bucket algorithm](https://en.wikipedia.org/wiki/Leaky_bucket). Usage of a leaky bucket algorithm allows client applications to make an unlimited number of requests over a large time horizon but prevents excessively large bursts over a short one.
- **`appdirect-cli billing resource-other-read-purchase-orders-get`** - List all purchase orders
- **`appdirect-cli billing resource-other-read-subscription-purchase-orders-get`** - List all the purchase orders for the given subscription
- **`appdirect-cli billing resource-other-read-user-company-product-context-get`** - Retrieve a product context for a supplied user and a company they belong to
- **`appdirect-cli billing resource-other-read-user-invoices-get`** - List all of the invoices for the given user
- **`appdirect-cli billing resource-other-read-user-payment-instruments-get`** - List all of the payment instruments for the given user
- **`appdirect-cli billing resource-other-read-user-payments-get`** - List all of the payments for the given user
- **`appdirect-cli billing resource-other-read-user-product-context-get`** - Retrieve a product context for the current user
- **`appdirect-cli billing resource-other-read-user-purchase-orders-get`** - List all of the purchase orders for the given user
- **`appdirect-cli billing resource-other-read-user-subscriptions-get`** - List all of the subscriptions for the given user
- **`appdirect-cli billing resource-other-update-order-configuration-put`** - Update purchase order configuration details
- **`appdirect-cli billing resource-other-update-payment-instrument-put`** - Update the payment instrument for the given user and company using the provided data
- **`appdirect-cli billing resource-other-update-subscription-patch`** - Use this request to manage subscription lifecycles (suspend and activate subscriptions), update external IDs, and add or change subscription custom attribute values.
- **`appdirect-cli billing resource-subscription-cancel-addon-instance-delete`** - Delete the given add-on instance on the given subscription
- **`appdirect-cli billing resource-subscription-cancel-subscription-delete`** - Requests cancellation of the given subscription
- **`appdirect-cli billing resource-subscription-change-addon-instance-put`** - Update the given add-on instance on the given subscription using the provided data
- **`appdirect-cli billing resource-subscription-create-addon-instance-post`** - Create an add-on instance on the given subscription using the given data
- **`appdirect-cli billing resource-subscription-preview-cancel-subscription-get`** - Preview a subscription cancellation for the given subscription ID
- **`appdirect-cli billing resource-subscription-preview-change-addon-instance-put`** - Preview change of an addon instance for a subscription
- **`appdirect-cli billing resource-subscription-preview-create-addon-instance-post`** - Preview creation of an addon instance for a subscription
- **`appdirect-cli billing resource-subscription-read-addon-instances-get`** - Read addon instances for a subscription
- **`appdirect-cli billing resource-subscription-read-subscription-get`** - Retrieve the subscription for the given subscription ID
- **`appdirect-cli billing resource-subscription-read-subscription-invoices-get`** - List all of the invoices for the given subscription
- **`appdirect-cli billing resource-subscription-read-subscription-payments-get`** - List all the payments for the given subscription
- **`appdirect-cli billing resource-subscription-read-subscriptions-get`** - The list may be filtered using the optional filter parameters

### channel

Manage channel

- **`appdirect-cli channel create-company-group`** - Creates a segment folder
- **`appdirect-cli channel create-dynamic-segment`** - Creates a dynamic segment. Dynamic segments contain user selected automatically based on filter values, as opposed to manual segments, in which Marketplace Managers select companies manually.
- **`appdirect-cli channel create-segment`** - Creates a manual segment. Manual segments allow Marketplace Managers to select companies manually, as opposed to dynamic segments, which contain user selected automatically based on filter values.
- **`appdirect-cli channel delete-and-add-companies`** - Creates or removes associations between segments and companies
- **`appdirect-cli channel delete-company-group`** - Deletes a segment folder, all associated segments, and all product associations
- **`appdirect-cli channel get-available-and-associated-companies`** - Returns a paginated list of all marketplace companies and indicates whether they are associated with the segment
- **`appdirect-cli channel get-company-group-segments`** - Returns a paginated list of segments
- **`appdirect-cli channel get-company-groups`** - Returns a paginated list of segment folders for the marketplace
- **`appdirect-cli channel read-dynamic-segment`** - Reads a dynamic segment
- **`appdirect-cli channel read-filter-parameter`** - Returns a list of parameters for the dynamic filter
- **`appdirect-cli channel remove-segment`** - Deletes a segment from a segment folder
- **`appdirect-cli channel resource-other-create-discount-post`** - Creates a discount with the provided data. Note that percentage discounts cannot exceed two decimal places (for example, 10.15).
- **`appdirect-cli channel resource-other-currency-exchange-rate-patch`** - Deactivate a Currency Exchange Rate. To stop supporting currency exchange on your marketplace, deactivate a rate. This will prevent the exchange rate from being used to convert usage.
- **`appdirect-cli channel resource-other-currency-exchange-rates-get`** - Retrieve all of the current and historical exchange rates set on the marketplace.
- **`appdirect-cli channel resource-other-currency-exchange-rates-post`** - Define a new exchange rate to be used when custom metered usage is reported to your marketplace by a Developer in a currency that isn't supported by your marketplace. This enables you to invoice your customers in your marketplace currency, even though a Developer's external price list for metered usage charges (like Amazon Web Services) might be in a different currency.
- **`appdirect-cli channel resource-other-delete-discount-delete`** - Deletes the discount with the specified discount ID or UUID.
- **`appdirect-cli channel resource-other-read-currency-exchange-rate-get`** - Retrieve the details of a specific Currency Exchange Rate.
- **`appdirect-cli channel resource-other-read-discount-get`** - Retrieves the discount for the given discount ID or UUID.
- **`appdirect-cli channel resource-other-read-discounts-get`** - Lists all available discounts.
The parameters can be used to filter the results.
- **`appdirect-cli channel resource-other-read-event-by-id-get`** - This call returns all details for a specific event.
- **`appdirect-cli channel resource-other-read-events-get`** - This call lists  all events on your marketplace.
- **`appdirect-cli channel resource-other-update-discount-put`** - Updates the specified discount with the provided data. Note that percentage discounts cannot exceed two decimal places (for example, 10.15).
- **`appdirect-cli channel resource-product-read-products-get`** - Retrieve all products in the production catalog, including products that are not marked as visible on either the marketplace or network.
- **`appdirect-cli channel resource-product-read-staging-catalog-get`** - This call lists all products in the Staging Catalog of your marketplace.
- **`appdirect-cli channel resource-settings-api-get-get`** - Use the GET method to list channel settings for a specific channel.
- **`appdirect-cli channel resource-settings-api-update-patch`** - Use the PATCH method to update one or more channel settings.
- **`appdirect-cli channel test-dynamic-segment`** - Determines whether the specified user matches the specified dynamic segment
- **`appdirect-cli channel update-company-group`** - Updates a segment folder
- **`appdirect-cli channel update-dynamic-segment`** - Updates a dynamic segment
- **`appdirect-cli channel update-segment`** - Updates a manual segment

### checkout

Manage checkout

- **`appdirect-cli checkout create-and-finalize-shopping-cart`** - Creates and finalizes a shopping cart in a single request
- **`appdirect-cli checkout create-shopping-cart`** - Creates a shopping cart
- **`appdirect-cli checkout create-shopping-cart-fee`** - Creates a fee and applies it to the specified cart
- **`appdirect-cli checkout create-shopping-cart-item`** - Adds the specified item to the shopping cart
- **`appdirect-cli checkout create-shopping-cart-validation-by-shopping-cart-id`** - Validates and retrieves the validation summary of the specified shopping cart
- **`appdirect-cli checkout delete-discount-by-shopping-cart-id`** - Deletes a discount by code from shopping cart items. To remove the discount from specific items only, send the item IDs as parameters. Otherwise, the discount will be removed from all items.
- **`appdirect-cli checkout delete-shopping-cart`** - Deletes the specified shopping cart
- **`appdirect-cli checkout delete-shopping-cart-accredited-agents`** - Removes the accredited agent from the specified cart
- **`appdirect-cli checkout delete-shopping-cart-fee`** - Removes fees from the specified cart
- **`appdirect-cli checkout delete-shopping-cart-item`** - Removes the specified item from the shopping cart
- **`appdirect-cli checkout finalize-shopping-cart`** - Returns requested shopping cart
- **`appdirect-cli checkout get-item-details`** - Retrieves product details such as branding, pricing, and so on.
- **`appdirect-cli checkout get-pre-auth`** - Retrieves the payment pre-authorization for the specified cart.
- **`appdirect-cli checkout get-pricing-summary`** - Retrieves a pricing summary for the cart. The pricing summary includes the detailed and effective costs as well as the billing schedule and recurring charges. The effective cost indicates the price that the customer pays whereas the detailed cost provides the price sources used in the calculation of the effective cost. Prices are not prorated and tax is not included in the pricing summary.
- **`appdirect-cli checkout get-pricing-summary-by-shopping-cart-id`** - Retrieves a pricing summary for the cart. The pricing summary includes the detailed and effective costs as well as the billing schedule and recurring charges. The effective cost indicates the price that the customer pays whereas the detailed cost provides the price sources used in the calculation of the effective cost. Prices are not prorated and tax is not included in the pricing summary.
- **`appdirect-cli checkout get-shopping-cart`** - Retrieves the specified shopping cart
- **`appdirect-cli checkout get-shopping-cart-associations`** - Returns the associations included in the shopping cart
- **`appdirect-cli checkout get-shopping-cart-item`** - Returns the specified shopping cart item
- **`appdirect-cli checkout get-shopping-cart-validation-by-shopping-cart-id`** - Retrieves the validation summary for the specified shopping cart, but does not validate the cart. You must use the "Validate persisted shopping carts" request to generate a summary before you can use this request.
- **`appdirect-cli checkout list-shopping-cart-items`** - Returns all items included in the shopping cart
- **`appdirect-cli checkout list-shopping-carts`** - Returns all ACTIVE and FINISHED shopping carts
- **`appdirect-cli checkout notify-locked-carts`** - Finds all locked carts in ACTIVE status and sends approval request notifications for each one. Locked carts must be approved before they can be finalized.
- **`appdirect-cli checkout preview-shopping-cart`** - Returns a preview of the shopping cart with pricing summary information and a list of errors, if any
- **`appdirect-cli checkout preview-shopping-cart-by-id`** - Previews the specified, persisted shopping cart
- **`appdirect-cli checkout update-shopping-cart`** - Updates the specified shopping cart
- **`appdirect-cli checkout update-shopping-cart-accredited-agents`** - Associates an accredited Agent with the specified cart
- **`appdirect-cli checkout update-shopping-cart-item`** - Updates the specified shopping cart item
- **`appdirect-cli checkout validate-shopping-cart`** - Validates and retrieves the validation summary of the specified shopping cart payload

### integration

Manage integration

- **`appdirect-cli integration resource-other-bill-usage-post`** - Submit usage data to be billed for the given account identifier
- **`appdirect-cli integration resource-other-bill-usage-v2-get`** - Retrieve whether the metered usage events submitted with a Billing Usage V2 request were successfully processed. In the Billing Usage V2 response, locate the path that is unique to the request (queryUsageStatus). Use it to retrieve the processing status for the submitted usage events, and error details if applicable.
- **`appdirect-cli integration resource-other-bill-usage-v2-post`** - Submit preconfigured, custom, or volume-priced metered usage data to be billed for a customer account. <br/> <br/> Volume pricing usage is always preconfigured, not custom. It is processed at 6:00 PM UTC, either on the last day of the billing period or, if delayed billing is configured (always recommended for volume pricing), on the last day of a defined number of days after the billing period ends. It must be submitted in requests that do not include other pricing models.
- **`appdirect-cli integration resource-other-domain-verification-status-post`** - Status verification

### lead

Manage lead

- **`appdirect-cli lead resource-app-reseller-api-activities-get`** - Retrieves a list of all lead activities visible for a given context. You can filter the list using optional query parameters.
- **`appdirect-cli lead resource-app-reseller-api-assign-post`** - Assigns a lead to a Reseller company. The assignee will be able to see that lead as long as is not assigned to another company. The owner of the lead retains visibility even if it is assigned to another company.
- **`appdirect-cli lead resource-app-reseller-api-associate-post`** - Associates a lead with an existing marketplace user and company
- **`appdirect-cli lead resource-app-reseller-api-convert-approval-post`** - Approves the conversion request made by a Reseller company
- **`appdirect-cli lead resource-app-reseller-api-convert-post`** - Converts the lead to a marketplace company
- **`appdirect-cli lead resource-app-reseller-api-convert-request-post`** - Request permission to convert the lead to a marketplace company
- **`appdirect-cli lead resource-app-reseller-api-create-post`** - Creates a manual, company profile or product profile lead. Manual leads are visible to only those who created them. Company profile leads are visible to the Reseller that created the profile page as well as the Reseller Managers and Marketplace Managers. Product profile leads are visible to Marketplace Managers and Reseller Managers and can be configured so that the Developers who own the product profile can also see them.<br/>Required parameters:<br/>Company name<br/>Contact email<br/>Lead type<br/>Partner<br/>If the lead type is PRODUCT, the product ID<br>If the lead type is COMPANY, the reseller company ID<br/>The required parameter correspond to the request payload in [LeadCreationRequest](#leadcreationrequest)
- **`appdirect-cli lead resource-app-reseller-api-delete-delete`** - Deletes or disqualifies a lead (depending on type and assignment)
- **`appdirect-cli lead resource-app-reseller-api-get-all-get`** - Retrieves a list of all leads visible for a given context. You can filter the list using optional query parameters. Manual leads are visible to only those who created them. Company profile leads are visible to the Reseller that created the profile page as well as the Reseller Managers and Marketplace Managers. Product profile leads are visible to Marketplace Managers and Reseller Managers and can be configured so that the Developers who own the product profile can also see them.
- **`appdirect-cli lead resource-app-reseller-api-get-get`** - Retrieves a single lead and its details
- **`appdirect-cli lead resource-app-reseller-api-update-patch`** - Updates the contact information or notes from a lead

### marketplace

Manage marketplace

- **`appdirect-cli marketplace resource-answer-create-product-question-answer-post`** - This call creates an answer to a product question submitted on your marketplace.
- **`appdirect-cli marketplace resource-answer-delete-product-question-answer-delete`** - This call deletes an answer from your marketplace.
- **`appdirect-cli marketplace resource-answer-read-product-question-answer-get`** - This call returns all answer details for a specific product.
- **`appdirect-cli marketplace resource-answer-read-product-question-answers-get`** - List answers of a given question on an product
- **`appdirect-cli marketplace resource-answer-update-product-question-answer-put`** - This call updates an existing answer on your marketplace.
- **`appdirect-cli marketplace resource-bundle-read-bundle-get`** - This call returns all details about a specific bundle.
- **`appdirect-cli marketplace resource-bundle-read-bundle-status-get`** - This call returns the current state of the bundle.
- **`appdirect-cli marketplace resource-bundle-read-bundles-get`** - This call lists all bundles on the marketplace.
- **`appdirect-cli marketplace resource-comment-create-product-review-comment-post`** - This call creates a new review comment on your marketplace.
- **`appdirect-cli marketplace resource-comment-delete-product-review-comment-delete`** - This call deletes a review comment from your marketplace.
- **`appdirect-cli marketplace resource-comment-read-product-review-comment-get`** - This call returns all the comment details from a specific product.
- **`appdirect-cli marketplace resource-comment-read-product-review-comments-get`** - This call lists all  review comments on your marketplace.
- **`appdirect-cli marketplace resource-comment-update-product-review-comment-put`** - This call updates a product comment on your marketplace.
- **`appdirect-cli marketplace resource-edition-read-edition-get`** - This call returns all details related to a specific product edition
- **`appdirect-cli marketplace resource-navigation-read-navigator-get`** - This call lists all product groups (attributes, categories, and customer tags) that are used on your marketplace.
- **`appdirect-cli marketplace resource-payment-plan-read-payment-plan-get`** - Read payment plan information
- **`appdirect-cli marketplace resource-payment-plan-read-payment-plan-id-get`** - Read payment plan by product edition
- **`appdirect-cli marketplace resource-payment-plan-read-payment-plans-get`** - List payment plans for a given product edition
- **`appdirect-cli marketplace resource-product-read-addon-listing-get`** - Lists add-on products visible on the current marketplace. An "add-on" is a separate catalog product linked to a parent product via an AppAssociation of type ADDON. Each entry contains the full add-on product payload (same shape as a /listing entry) plus a reference to the parent product. The `parentProductId` and `parentProductUuid` parameters are mutually exclusive  -  supplying both returns 400 Bad Request.
- **`appdirect-cli marketplace resource-product-read-app-listing-get`** - This call lists products based on specific parameters such as attribute, category, date, or type.
- **`appdirect-cli marketplace resource-product-read-product-get`** - This request returns all details about a specific product on your marketplace. The product in the response contains invisible editions if you are using OAuth to access the endpoint and the current user has either a Marketplace Manager role or a Sales Support role.</br>Maximum of 5 requests per second per caller.</br>To receive language-specific content in your response, ensure that your marketplace supports the specified language. Also ensure that you have a version of your product in the specified language.
- **`appdirect-cli marketplace resource-product-read-product-recommendations-get`** - This call lists all  products that other customers have bought in addition to the one specified.
Returns recommendations for additional purchases (currently simply returning what others who have bought the product have also bought).
This may be augmented later to include additional recommendation strategies but always in the context of a single product
- **`appdirect-cli marketplace resource-product-read-status-get`** - This call returns the status of a product on your marketplace.
- **`appdirect-cli marketplace resource-product-read-vendor-products-get`** - Lists all products offered by the specified vendor. On the product profile page, the results appear in the Related Products list, in ascending order by product ID. To retrieve the vendor ID, use the [List all companies](#list-all-companies) endpoint (vendor companies have the "vendor" property set to "true").
- **`appdirect-cli marketplace resource-question-delete-product-question-delete`** - This call deletes a product question from your marketplace.
- **`appdirect-cli marketplace resource-question-read-product-question-get`** - This call returns all question details for a specific product.
- **`appdirect-cli marketplace resource-question-read-product-questions-get`** - This call lists all questions listed on your marketplace.
- **`appdirect-cli marketplace resource-question-update-product-question-put`** - This call allows you to update a product question on your marketplace.
- **`appdirect-cli marketplace resource-review-create-product-review-post`** - This call creates a new product review on your marketplace.
- **`appdirect-cli marketplace resource-review-delete-product-review-delete`** - Delete a review
This call deletes a product review from your marketplace.
- **`appdirect-cli marketplace resource-review-read-product-review-get`** - This call returns all details for a specific review.
- **`appdirect-cli marketplace resource-review-read-product-reviews-get`** - This call lists all reviews and associated information listed on your marketplace.
- **`appdirect-cli marketplace resource-review-update-product-review-put`** - Update a review
This call updates an existing product review on your marketplace.

### marketplace-product

Manage marketplace product

- **`appdirect-cli marketplace-product resource-product-active-setting-read-settings-get`** - Retrieve the settings, sections, tabs that should be visible to end user on the marketplace product settings UI for a given marketplace.
- **`appdirect-cli marketplace-product resource-product-setting-read-settings-by-ref-id-get`** - Retrieve product settings, including product information, general settings, product group, and billing settings for a product on a given marketplace.
- **`appdirect-cli marketplace-product resource-product-setting-read-settings-get`** - Retrieve product settings, including product information, general settings, product group, and billing settings for a product on a given marketplace.
- **`appdirect-cli marketplace-product resource-product-setting-update-settings-by-ref-id-put`** - Update product settings on a given marketplace by product reference ID
- **`appdirect-cli marketplace-product resource-product-setting-update-settings-put`** - Update product settings for a product on a given marketplace.

### notification

Manage notification

- **`appdirect-cli notification resource-default-template-api-create-or-update-default-common-email-template-post`** - Create or update a default common email template element.
- **`appdirect-cli notification resource-default-template-api-create-or-update-default-email-template-post`** - Create or update default email template. Reserved for super support users.
- **`appdirect-cli notification resource-default-template-api-get-default-common-email-template-get`** - Read default common email element by type.
- **`appdirect-cli notification resource-default-template-api-get-default-email-template-get`** - Read default email template by type. Reserved for super support user.
- **`appdirect-cli notification resource-default-template-api-get-default-template-definitions-get`** - Read default notification templates available for the current channel.
Reserved for super support users.
- **`appdirect-cli notification resource-template-api-create-or-update-common-email-template-post`** - This call allows you to create a new template element (for example, a variable) or update an existing one.
- **`appdirect-cli notification resource-template-api-create-or-update-email-template-post`** - This call creates a new email template or updates an existing template.
- **`appdirect-cli notification resource-template-api-create-or-update-sms-template-post`** - This call create a new element or updates an existing SMS template.
- **`appdirect-cli notification resource-template-api-get-common-email-template-get`** - Retrieve common email element by type for the current channel
- **`appdirect-cli notification resource-template-api-get-common-templates-definitions-get`** - List common element definitions that is present in each notification that is sent e.g. an unsubscribe message in an email footer.
- **`appdirect-cli notification resource-template-api-get-email-template-get`** - This call returns all details from a specific email template type.
- **`appdirect-cli notification resource-template-api-get-sms-template-get`** - This call returns all details for a specific sms template type.
- **`appdirect-cli notification resource-template-api-get-template-definitions-get`** - List notification templates for the current channel
- **`appdirect-cli notification resource-template-api-get-template-parameters-get`** - This call returns all parameter details from a notification template for a specified template type.

### product-uploader-api

Manage product uploader api

- **`appdirect-cli product-uploader-api resource-data-uploader-create-catalog-post`** - Create a new product catalog using a CSV file. This endpoint allows you to create a completely new catalog with product information.
- **`appdirect-cli product-uploader-api resource-data-uploader-publish-catalog-post`** - Publish a product catalog using a CSV file. This endpoint makes the catalog available for use in the marketplace.
- **`appdirect-cli product-uploader-api resource-data-uploader-update-catalog-post`** - Update an existing product catalog using a CSV file. This endpoint allows you to modify existing product information in the catalog.

### products

Manage products

- **`appdirect-cli products delete-file`** - Deletes a specific file resource from a product. Currently supports deletion of PDF files only. The file is identified by the product reference ID and file identifier. This operation permanently removes the file from the product and cannot be undone.
- **`appdirect-cli products delete-image`** - Deletes a specific image resource from a product. The image is identified by the product reference ID, upload type, locale, and path to delete. This operation permanently removes the image from the product and cannot be undone.
- **`appdirect-cli products upload-and-link-image`** - Uploads an image file and links it to a specific product resource. Supports various image types for different use cases like logos, screenshots, and overview images. The uploaded image is automatically processed and stored in the appropriate format for the specified upload type.
- **`appdirect-cli products upload-and-link-pdf-file`** - Uploads a PDF file and links it to a specific product as documentation or resource material. PDF files can be configured for visibility (public or reseller-only) and can have custom names and identifiers. Commonly used for user manuals, installation guides, terms of service, and other product documentation.

### reconciliation

Manage reconciliation

- **`appdirect-cli reconciliation`** - Retrieve ledger lines generated for a specific role. Example, retrieve all ledger lines that a reseller manager has against all resellers

### reporting

Manage reporting

- **`appdirect-cli reporting resource-other-delete-report-delete`** - This call deletes a report from your marketplace
- **`appdirect-cli reporting resource-other-read-report-get`** - This call returns all details from a specific report.
- **`appdirect-cli reporting resource-other-read-reports-v1-get`** - Lists all reports that are automatically generated on your marketplace.
- **`appdirect-cli reporting resource-report-download-reports-v2-get`** - Download an individual report
- **`appdirect-cli reporting resource-report-read-reports-v2-get`** - Lists all reports generated from your marketplace.

### reseller

Manage reseller

- **`appdirect-cli reseller read-transfer`** - Retrieves the summary of a transfer, which includes the date of the transfer, the transfer status, currency, net payable and net receivable
- **`appdirect-cli reseller read-transfer-details`** - Retrieves the ledger lines of a transfer
- **`appdirect-cli reseller read-transfers`** - Retrieves all transfers

### shopping-carts

Operations related to shopping carts



### company


- **`appdirect-cli company show`** - One customer's full picture - subscriptions, invoices, and open opportunities, and the command that lists its users - in a single view.


### payments


- **`appdirect-cli payments unpaid`** - List failed or unavailable-gateway payments across all companies, sorted by amount and age.


### pipeline


- **`appdirect-cli pipeline`** - Roll up the assisted-sales pipeline by status or owner with opportunity counts and ages.

- **`appdirect-cli pipeline stale`** - Find open opportunities created more than N days ago, oldest first.


### reconcile


- **`appdirect-cli reconcile`** - Flag active subscriptions with no matching invoice, orphan invoices, and failed or unpaid payments across every company before month-close.


### subs


- **`appdirect-cli subs changed`** - See subscriptions created, ended, or in an inactive status (suspended/cancelled/failed) across all companies in a time window.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`appdirect-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`appdirect-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`appdirect-cli learnings list`** - Inspect taught rows
- **`appdirect-cli learnings forget <query>`** - Undo a teach
- **`appdirect-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`appdirect-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`appdirect-cli teach-pattern`** - Install a query/resource template up front
- **`appdirect-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `APPDIRECT_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `appdirect-cli` opens the database, older binaries refuse it with a version error  -  upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
appdirect-cli account resource-company-get-invited-users-get mock-value

# JSON for scripting and agents
appdirect-cli account resource-company-get-invited-users-get mock-value --json
# Filter to specific fields
appdirect-cli account resource-company-get-invited-users-get mock-value --json --select content,links,page

# Dry run  -  show the request without sending
appdirect-cli account resource-company-get-invited-users-get mock-value --dry-run

# Agent mode  -  JSON + compact + no prompts in one flag
appdirect-cli account resource-company-get-invited-users-get mock-value --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `8` async job submitted but not finished (rerun the printed recovery command; do not resubmit), `10` config error.

## Health Check

```bash
appdirect-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `appdirect-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/appdirect-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\appdirect-cli\config.toml` on Windows; `--home`, `APPDIRECT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `APPDIRECT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `APPDIRECT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `APPDIRECT_CLIENT_ID` | auth_flow_input | Yes |  |
| `APPDIRECT_CLIENT_SECRET` | auth_flow_input | Yes | Set during initial auth setup. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `appdirect-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

### Keeping credentials off disk (optional)

By default the connector caches the token it mints in `credentials.toml` (mode 0600) so the next
command does not have to mint another one. Set `APPDIRECT_NO_CONFIG_WRITE=1` to turn that
off: nothing is written, and each run mints a fresh token instead. Use it when
your secrets live in Keychain, Windows Credential Manager, or any launcher that
injects them as environment variables at process start, and you do not want a
copy on disk.

| What changes | With `APPDIRECT_NO_CONFIG_WRITE=1` |
| --- | --- |
| Token cache | Not written. A fresh token is minted per invocation. |
| `auth login` / `auth set-token` | Refuse, naming the variable, instead of reporting a save that did not happen. |
| `auth logout` | Still clears stored credentials. The erase is not a credential write. |
| MCP server | Honours the same variable, so a Claude Desktop install gets no token cache either. |

Set it in the shell for CLI use, or through the install prompt of the same name
for the MCP server. Any value other than blank, `0`, `false`, `no` or `off`
turns it on. See issue #270.


## Credential safety

- Every API request and the bearer token go only to the scheme, host and port of `APPDIRECT_BASE_URL` (default `https://marketplace.appdirect.com/api`). The client ID and secret go only to the token URL: `APPDIRECT_TOKEN_URL`, else `/oauth2/token` on your marketplace's own host, so a reseller marketplace mints from itself, never from AppDirect's. A redirect to any other host is refused, so a credential never reaches it.
- Any output, file or MCP result that would repeat `APPDIRECT_CLIENT_ID`, `APPDIRECT_CLIENT_SECRET`, a minted token or a credential-named value from a response is replaced whole by "[credkit: withheld from <sink>: it carried a credential this program holds]", whether it repeats the value whole, as a piece of 8 or more characters, or in a decoded form (base64, hex, percent, JSON escapes and the other encodings the credential leak contract lists). The check can withhold ordinary text it cannot finish reading; it says so the same way. Responses are never cached on disk, and credential-named fields are dropped before anything reaches the local store.
- Only `credentials.toml` (mode 0600) holds a credential. A client ID and secret supplied by the environment are never written to disk, and nor is the token minted for them: the process keeps it in memory (the MCP server reuses it until it expires). A token is cached in `credentials.toml` only beside the client pair stored there (not at all under `APPDIRECT_NO_CONFIG_WRITE=1`), and a token is only ever sent for the client and marketplace it was minted for.
- `--dry-run` sends nothing and never mints a token. Over MCP, a call that changes AppDirect returns a preview and sends only with `confirm: true`, and a tool argument can never name a file to read or write.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `appdirect-cli doctor` to check credentials
- Verify the environment variable is set: `echo $APPDIRECT_CLIENT_ID`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized on every call**  -  Check APPDIRECT_CLIENT_ID / APPDIRECT_CLIENT_SECRET and confirm the API client is enabled in your marketplace's Settings > API Clients.
- **Requests hit the wrong marketplace or DNS fails**  -  Set APPDIRECT_BASE_URL to your own marketplace's API root, e.g. https://marketplace.example.com/api (every AppDirect tenant has its own URL).
- **403 Forbidden on specific endpoints**  -  Client-credentials tokens carry only ROLE_PARTNER / ROLE_PARTNER_READ; endpoints requiring user context need a different grant type.
- **reconcile / pipeline / company show return empty results**  -  Run `appdirect-cli sync --full` first - these commands read the local store.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**TribeHR/AppDirect-PHP-Wrapper**](https://github.com/TribeHR/AppDirect-PHP-Wrapper)  -  PHP (3 stars)
- [**quotaguard/appdirect**](https://github.com/quotaguard/appdirect)  -  Ruby

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
