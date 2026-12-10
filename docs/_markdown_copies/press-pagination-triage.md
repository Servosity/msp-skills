> For AI agents: every page on this site is listed, with links to its Markdown copy, at https://msp-skills.compoundingteams.com/llms.txt. This is the Markdown copy of https://msp-skills.compoundingteams.com/press-pagination-triage/

# Newer-print sync and pagination ledger

Issue #467 spans 85 connectors printed on 4.34.x or 4.35.x. This ledger tracks four upstream changes across 340 connector and change pairs. Eight sync exemptions and the Pax8 typed MCP port were already recorded on the stack. The completed Pax8 CLI and typed MCP correction counts once under #5503 on #760.

| Upstream | Fixed here | Existing coverage | Inapplicable | Prior or parent | Partial or open |
| --- | ---: | ---: | ---: | ---: | ---: |
| #5503 | 4 | 0 | 17 | 1 | 63 |
| #5393 | 2 | 6 | 37 | 8 | 32 |
| #5430 | 10 | 1 | 5 | 0 | 69 |
| #5527 | 1 | 3 | 13 | 0 | 68 |

**How to read the evidence.** Each row gives an entry point under `skills/<connector>/cli/internal/cli/`, the compiled wire parameter names, and a focused fixture where one was identified. The pinned source digest is in `skills/<connector>/press/.printing-press.json`. A source label of “print” means this review relied on generated endpoint declarations and local fixtures. “Spec” means the audited source matched the recorded checksum. A fixture is evidence for the path it exercises. A connector-wide decision covers every applicable registration.

**Open questions.** For #5503 the outstanding question is whether a numeric CLI or typed MCP read can obtain a filtered collection total, recover its original size, and resume after a bounded local slice. For #5393 it is whether a declared count covers distinct stored identities within the same tenant and traversal. For #5430 it is which exact request argument can resume a live page after projection, including page origin and custom spelling. For #5527 it is whether the successful response can omit its collection field, and whether a remaining token is live or terminal. Open includes contracts with identified implementation work as well as endpoints that still need additional evidence. The per-connector rows name representative operations and fixtures.

The per-connector `TestLiveListContinuation` Cobra fixtures send both a reserved-character token and the literal string `0` through the returned flag for AFI, Apple Business, ESET Protect, Hook Security, TD SYNNEX customers, Warranty Apple and Zoom Phone. Backup Radar v3 covers both tokens in `TestLiveV3CursorContinuation`. Hook Security declares next_cursor required. Its terminal fixture supplies null.

The registered Jamf Pro, Veeam, TD SYNNEX and Backup Radar numeric tools mark output truncated only while rows from the current vendor page remain locally buffered. Their fixtures check the local slice, the vendor transition and exhaustion. Backup Radar v3 devices and health keep data and total_count at the top level through every slice. The tool-owned next_cursor resumes the current slice or next vendor page. The registered TD SYNNEX customers tool withholds native nextPageToken during the first local slice, returns its exact value at the vendor handoff and preserves null or omission across both slices of the final vendor page.

| Connector and entry point | #5503 | #5393 | #5430 | #5527 | Offline evidence |
| --- | --- | --- | --- | --- | --- |
| **abnormal**
`GET /soar/tokens`
`promoted_soar.go` | Open | N/A | Open | Open | Spec. Wire `offset, pageNumber`. The compiled pager selects `data`. The response schema declares `status, status_code, data, pagination`. #5527: confirm whether a successful page can omit the top-level projection (activities, attack_frequency, attack_stopped and 17 more), including intermediate pages that still carry a cursor. All 12 sync pagination configurations, including the fallback for unmatched resource names, advance from offset, pageNumber on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **acronis**
`GET /api/2/tenants/{tenant_id}/users`
`tenants_users_list-tenant.go` | Open | Open | Open | Open | Spec. Wire `after`. Tenant users return paging.cursors. Check the activities envelope separately from the custom remote search. #5527: confirm whether a successful page can omit the top-level projection (items), including intermediate pages that still carry a cursor. |
| **action1**
`GET /users`
`users_get.go` | Open | Open | Open | Open | Spec. Wire `from`. Users return total_items, next_page and prev_page. Roles also expose from. Verify whether next_page is authoritative when the filtered total changes. #5527: confirm whether a successful page can omit the top-level projection (items), including intermediate pages that still carry a cursor. |
| **afi**
`GET /api/v1/orgs/{org_id}/orgs`
`orgs_orgs_list.go` | N/A | N/A | Fixed | Fixed | Spec. Wire `page_token`. Nine v1 lists use optional items and next_page_token; a cursor-only empty page can precede records. Fixture `afi_list_items_test.go`. |
| **appdirect**
`GET /lead/v2/leads`
`lead_resource-app-reseller-api-get-all-get.go` | Open | Open | Open | Open | Print. Wire `after, page, start`. The compiled pager selects `content`. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (content, order, quotes and 1 more), including intermediate pages that still carry a cursor. |
| **apple-business**
`GET /apps`
`apps_list.go` | N/A | Fixed | Fixed | N/A | Spec. Wire `cursor`. All 21 list responses require data. meta.paging.nextCursor and links.next carry the cursor. Optional meta.paging.total counts resources. Fixture `sync_page_count_test.go`. |
| **autotask**
`GET /Appointments/entityInformation`
`sync.go` | Open | Open | Open | Open | Spec. Query responses have items and pageDetails with nextPageUrl. Establish whether pageDetails.count is the number returned on this page or the total filtered query. #5527: confirm whether a successful page can omit the top-level projection (data, fields, items), including intermediate pages that still carry a cursor. |
| **auvik**
`GET /v1/alert/history/info`
`sync.go` | N/A | Open | Open | Open | Spec. links.next advances page[after]; page[first] sets the forward size. The full-sync fixture checks no page[last] leaks into a forward walk. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. Fixture `auvik_sync_paging_test.go`. |
| **avanan**
`POST /v1.0/msp/msp-partners`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (responseData), including intermediate pages that still carry a cursor. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **aws-billing**
`SDK service adapters` | N/A | Covered | Covered | Covered | Spec. SDK service paginators include Organizations NextToken and Cost Explorer NextPageToken. Organizations and inventory use SDK paginators and Cost Explorer loops until NextPageToken is empty. |
| **backup-radar**
`GET /backups`
`backups_list.go` | Fixed | Fixed | Fixed | Open | Spec. Wire `Page, cursor`. v3 /clients/devices and /clients/health use total_count and next_cursor. v2 /backups uses one-based Page, Size, Total, TotalPages and Results. The v2 and v3 credentials differ. #5527: confirm whether a successful page can omit the top-level projection (Results, data), including intermediate pages that still carry a cursor. Fixture `sync_page_count_test.go`. The devices and health CLI fixtures retain the filtered count for omitted and null terminal cursors. The registered v2 backups tool resumes a 51-row vendor window with a scoped local cursor even when its total is missing. |
| **betterstack**
`POST /heartbeat-groups`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. Fixture `statuspage_audit_test.go`. |
| **bitdefender**
`POST /v1.2/jsonrpc/incidents#getIncident`
`incidents.get` | Open | Prior | Open | N/A | Spec. GravityZone read-only JSON-RPC sends page and perPage inside request bodies. Check individual methods that report pagesCount or total. Fixture `gz_fleet_test.go`. |
| **blackpoint**
`GET /assets`
`assets_list.go` | Open | N/A | Open | Open | Spec. Wire `page, skip`. The compiled pager selects `data`. The response schema declares `data, meta, meta.currentPage, meta.pageSize, meta.totalItems, meta.totalPages`. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. All 14 sync pagination configurations, including the fallback for unmatched resource names, advance from page, skip on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **blumira**
`GET /org/users`
`org_controller-direct-list-users.go` | Open | N/A | Open | Open | Print. Wire `page`. The compiled pager selects `data`. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. Fixture `blumira_pager_test.go`. |
| **cipp**
`GET /ListUserSigninLogs`
`promoted_list-user-signin-logs.go` | Open | Prior | Open | Open | Spec. ListTenants and ListPerUserMFA have custom --all handling. Verify whether manualPagination handles cursor-only responses or an explicit page count. #5527: confirm whether a successful page can omit the top-level projection (Results), including intermediate pages that still carry a cursor. |
| **cisco-meraki**
`GET /organizations/{organizationId}/sase/sites`
`organizations_sase_get-organization-sites.go` | Open | Open | Open | Open | Spec. The API sends RFC 5988 Link headers with startingAfter. Full sync and the CLI require header-aware traversal. #5527: confirm whether a successful page can omit the top-level projection (allowedRules, applicationCategories, assigned and 13 more), including intermediate pages that still carry a cursor. Fixture `meraki_link_pagination_test.go`. |
| **cisco-umbrella**
`GET /reports/v2/activity`
`activity_get-activities.go` | Open | Open | Open | Open | Spec. Wire `cursor, offset, page`. The compiled pager selects `data`. The response schema declares `data, meta`. #5527: confirm whether a successful page can omit the top-level projection (attributesCategories, continents, data and 2 more), including intermediate pages that still carry a cursor. |
| **comet-backup**
`POST /api/v1/admin/list-users`
`users.list` | Open | Prior | Open | Open | Spec. Inspect each form-encoded administrative POST listing separately from its mutation siblings. |
| **connectsecure**
`GET /r/company/edr`
`edr_list.go` | Open | N/A | Open | Open | Spec. Wire `skip`. The compiled pager selects `data`. The response schema declares `status, data`. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. All 216 sync pagination configurations, including the fallback for unmatched resource names, advance from skip on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **connectwise-automate**
`GET /Alerts`
`alerts_list.go` | Open | N/A | Open | Open | Print. Wire `page`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: none of 30 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **connectwise-control**
`GET /Services/SessionGroupService.ashx/session-groups`
`sync.go` | N/A | N/A | N/A | N/A | Spec. GET SessionGroupService.ashx/session-groups returns an array with no query window. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **connectwise-rmm**
`GET /api/platform/v1/service/ticketing/tickets`
`tickets_list.go` | Open | N/A | Open | Open | Print. The compiled pager selects `tickets`. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (Result, Results, Templates and 4 more), including intermediate pages that still carry a cursor. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **cork**
`GET /clients`
`promoted_clients.go` | Open | N/A | Open | Open | Print. Wire `page`. The compiled pager selects `items`. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (items), including intermediate pages that still carry a cursor. All 19 sync pagination configurations, including the fallback for unmatched resource names, advance from page on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **cove**
`POST /jsonapi`
`locations.list` | Open | Prior | Open | N/A | Spec. JSON-RPC methods share POST /jsonapi. Inspect EnumerateAccountStatistics body paging and result fields. |
| **crowdstrike**
`GET /mssp/queries/children/v1`
`mssp_query-children.go` | Open | Open | Open | Open | Spec. Wire `after, offset`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: none of 38 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. |
| **datto-rmm**
`GET /v2/account/sites`
`account_get-sites.go` | Open | Open | Open | Open | Spec. Wire `page`. GET /v2/account/sites uses pageDetails.nextPageUrl and max. The generated cursor is named page. Verify pages with only pageDetails. #5527: none of 39 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. Fixture `datto_rv1_livepages_test.go`. |
| **datto-saas**
`GET /saas/{saasCustomerId}/applications`
`promoted_applications.go` | Open | N/A | Open | Open | Spec. Report lists declare _page and _perPage. Check the corresponding response headers and body total before deriving a continuation. #5527: confirm whether a successful page can omit the top-level projection (items), including intermediate pages that still carry a cursor. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **dnsfilter**
`GET /v1/users`
`users_index.go` | Open | Open | Open | Open | Spec. Wire `page[cursor], page[number]`. The compiled pager selects `data`. The response schema declares `data, links, links.self`. #5527: confirm whether a successful page can omit the top-level projection (data, skus, user_agent_releases and 1 more), including intermediate pages that still carry a cursor. Fixture `sync_meta_pages_test.go`. |
| **domain-cert-tracker**
`GET https://crt.sh/`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 6 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **domotz**
`GET /agent`
`agent_list.go` | N/A | N/A | Open | N/A | Spec. Wire `page_number`. All six generated page_number lists declare array responses. Verify any HTTP-header continuation before adding a CLI cursor. All 7 sync pagination configurations, including the fallback for unmatched resource names, advance from page_number on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **dropsuite**
`GET /users/{id}/tenants`
`organizations_list-tenants.go` | Open | N/A | Open | Open | Spec. Wire `page`. The compiled pager selects `data, pagination.next_page`. The response schema declares `pagination, data, pagination.current_page, pagination.per_page, pagination.next_page, pagination.next_url, pagination.prev_page`. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. All 13 sync pagination configurations, including the fallback for unmatched resource names, advance from page on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **eset-protect**
`GET /v1/devices`
`devices_list.go` | N/A | Covered | Fixed | Covered | Spec. Wire `pageToken`. vulnerability-management OpenAPI declares pageSize and pageToken on all four vulnerability GETs. Scan details can omit both rows and the final token. The incident-management OpenAPI for POST /v2/detection-groups:search declares only filter and returnTotalSize on input and detectionGroups on output. Fixture `eset_sync_pages_test.go`. |
| **exchange-online**
`POST /adminapi/v2.0/{tenantId}/Mailbox#Get-Mailbox`
`send_on_behalf.list` | Open | Prior | Open | Open | Spec. The admin API wraps PowerShell cmdlets under POST. Check result paging separately for each read cmdlet. |
| **fortinet**
`GET /cmdb/user/ldap`
`ldap_servers_list.go` | Open | N/A | Open | Open | Spec. The compiled pager selects `results`. The response schema declares `results`. #5527: confirm whether a successful page can omit the top-level projection (results), including intermediate pages that still carry a cursor. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **google-workspace**
`GET /admin/datatransfer/v1/applications`
`sync.go` | N/A | Covered | Open | Covered | Spec. Directory lists use nextPageToken. A token-only intermediate page is valid. Existing export and sync tests exercise it. Fixture `gws_review_paging_test.go`. |
| **gradient**
`POST /vendor-api/organization/accounts`
`sync.go` | N/A | N/A | N/A | N/A | Spec. Organization accounts return a bare array with no page parameter. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **hook-security**
`GET /v1/groups`
`promoted_groups.go` | N/A | N/A | Fixed | N/A | Spec. Wire `cursor`. All twelve list schemas require data and next_cursor. A null next_cursor ends the walk. Fixture `live_list_page_test.go`. |
| **hubspot**
`GET /crm/v3/owners`
`hubspot-owners-crm_get-v3-owners-v3-owners.go` | Open | Open | Open | Open | Spec. Wire `after`. CRM collection responses use paging.next.after. Batch reads are separate POST operations. #5527: none of 54 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. Fixture `hs_nb_paging_test.go`. |
| **hudu**
`GET /activity_logs`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 51 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. Fixture `sync_page_size_test.go`. |
| **huntress**
`GET /v1/agents`
`agents_get-v1.go` | N/A | Covered | Open | Open | Spec. Wire `page_token`. Identities sync already verifies pagination.total_count. 23 typed pagers use pagination.next_page_token; two remediation GETs declare bare arrays, and reseller invoice line items have a malformed nested properties schema. #5527: confirm whether a successful page can omit the top-level projection (accounts, agents, escalations and 13 more), including intermediate pages that still carry a cursor. Fixture `sync_total_count_end_test.go`. |
| **immybot**
`GET /api/v1/computers/paged`
`computers_get-paged.go` | Open | Open | Open | Open | Spec. Wire `Page, Skip, skip`. The compiled pager selects `results`. The response schema declares `count, results`. #5527: confirm whether a successful page can omit the top-level projection (claims, data, devices and 1 more), including intermediate pages that still carry a cursor. |
| **jamf-pro**
`GET /api/v2/groups`
`groups_list.go` | Fixed | N/A | Fixed | Open | Spec. Wire `page`. 49 paged GETs declare results and totalCount; GET /api/v1/sites/{id}/objects returns a bare array. A 51-row vendor page exercises the MCP 50-row slice before remote continuation. #5527: confirm whether a successful page can omit the top-level projection (advanced_computer_searches, configuration_profiles, declarations and 12 more), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. Fixture `live_list_page_test.go; mcp/jamf_list_window_test.go`. The built computers-preview CLI keeps the operator’s choice of --size, --pagesize or --page-size on every --all request. Registered computers-preview traverses local and vendor continuations with each original size spelling. |
| **jira-service-management**
`GET /request`
`request_list.go` | Open | Open | Open | Open | Spec. Wire `cursor, page, start, startAt`. The compiled pager selects `values`. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (keys, perSchemaUsageInfo, values), including intermediate pages that still carry a cursor. Fixture `jsm_pagination_test.go`. |
| **kaseya-bms**
`GET /v2/timelogs`
`promoted_timelogs.go` | Open | N/A | Open | Open | Spec. Wire `PageNumber`. The compiled pager selects `Result`. The response schema declares `Result`. #5527: confirm whether a successful page can omit the top-level projection (Result, Value), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **kaseya-vsa**
`GET /sites`
`sites_list.go` | Open | N/A | Open | Open | Spec. Wire `$skip`. The compiled pager selects `Data`. The response schema declares `Data, Meta`. #5527: confirm whether a successful page can omit the top-level projection (Data), including intermediate pages that still carry a cursor. All 23 sync pagination configurations, including the fallback for unmatched resource names, advance from $skip on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **keeper**
`GET /health`
`health.get` | N/A | Prior | N/A | N/A | Spec. Keeper Commander runs native commands. The CLI builds allowlisted complete Commander reports; companies list invokes msp-info --format=json --verbose. |
| **knowbe4**
`GET /users`
`users_list.go` | Open | N/A | Open | Open | Spec. Wire `page`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: none of 24 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. All 10 sync pagination configurations, including the fallback for unmatched resource names, advance from page on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **liongard**
`GET /access-keys`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 34 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **maxio**
`GET /subscriptions_mrr.json`
`promoted_subscriptions-mrr-json.go` | Open | N/A | Open | Open | Spec. Wire `page`. The compiled pager selects `subscriptions_mrr`. The response schema declares `subscriptions_mrr`. #5527: confirm whether a successful page can omit the top-level projection (proforma_invoices, segments, subscriptions_components and 1 more), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **microsoft-graph**
`GET /devices`
`sync.go` | Open | Open | Open | Open | Spec. OData returns value and @odata.nextLink, sometimes with an opaque $skiptoken. Use the existing group and team list fixtures before introducing a numeric window. #5527: confirm whether a successful page can omit the top-level projection (value), including intermediate pages that still carry a cursor. Fixture `msgraph_list_pages_test.go`. |
| **mimecast**
`GET /journaling/cloud-gateway/v1/services`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (data, outboundIpAddresses, services), including intermediate pages that still carry a cursor. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **mspbots**
`GET /api/widget/{resourceId}`
`widget.get` | Open | Prior | Open | Open | Print. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 2 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. |
| **nerdio**
`GET /rest-api/v1/accounts`
`sync.go` | Open | Open | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 76 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. |
| **netsapiens**
`GET /cdrs`
`cdrs_list.go` | Open | Open | Open | Open | Spec. Wire `start`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (cdr_conference, meeting_events), including intermediate pages that still carry a cursor. |
| **ninjaone**
`GET /v2/backup/jobs`
`backup_get-jobs.go` | Open | Open | Open | Open | Spec. Wire `after, cursor`. The compiled pager selects `results, cursor`. The response schema declares `cursor, results`. #5527: confirm whether a successful page can omit the top-level projection (results, tags), including intermediate pages that still carry a cursor. Fixture `ninja_all_paging_test.go`. |
| **pagerduty**
`GET /change_events`
`change-events_list.go` | Open | Open | Open | Open | Spec. Wire `after, cursor, offset`. The compiled pager selects `change_events`. The response schema declares `change_events`. #5527: confirm whether a successful page can omit the top-level projection (cache_variables, change_events, contact_methods and 23 more), including intermediate pages that still carry a cursor. Fixture `pagerduty_cred_rules_test.go`. |
| **pax8**
`GET /orders`
`orders_find.go` | Parent | Open | Open | Open | Spec. Wire `page`. GET /companies uses page.number, size, totalPages and totalElements. #760 owns the numeric CLI and typed MCP checks. #5527: confirm whether a successful page can omit the top-level projection (content), including intermediate pages that still carry a cursor. |
| **proxmox**
`GET /nodes/{node}/tasks`
`tasks_list.go` | Open | Open | Open | Open | Spec. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (children, data), including intermediate pages that still carry a cursor. |
| **prtg**
`GET /users`
`users_list.go` | N/A | N/A | Open | N/A | Spec. Wire `offset`. All 24 offset registrations declare array results. Verify response headers for additional continuation evidence. All 16 sync pagination configurations, including the fallback for unmatched resource names, advance from offset on full pages without a body cursor. Both root and dependent sync use that configuration. Fixture `prtg_fleet_raw_test.go`. |
| **quickbooks**
`GET /query`
`sync.go` | Open | Covered | Open | Open | Print. The eight sync entries call GET /query. A full page advances its in-query STARTPOSITION and an empty QueryResponse completes the scan. Investigate how bare-reader commands project an omitted QueryResponse.Customer separately. #5527: confirm whether a successful page can omit the top-level projection (Account, Bill, Customer and 5 more), including intermediate pages that still carry a cursor. Fixture `qbo_sync_paging_test.go`. |
| **rewst**
`POST /graphql`
`sync.go` | Open | Open | Open | N/A | Print. The GraphQL page fields are nested in data, including data.actionsForOrg. The upstream empty-list predicate explicitly excludes dotted projections. #5527: audited 91 CLI read call sites and 101 declared sync projections. All declared paths are dotted. |
| **riverside-fm**
`GET /user`
`user.get` | Open | Prior | Open | Open | Spec. The dedicated Riverside paginator traverses project clips. Determine what the raw project endpoint exposes on its final page. #5527: none of 19 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. Fixture `riverside_pages_test.go`. |
| **rocketcyber**
`GET /agents`
`sync.go` | Open | Open | Open | Open | Print. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (data), including intermediate pages that still carry a cursor. |
| **runzero**
`GET /account/events.json`
`account_export-events-json.go` | Open | Open | Open | Open | Spec. Wire `start_key`. The compiled pager selects `next_key`. Confirm the successful response shape and termination in a vendor example. #5527: none of 68 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. |
| **salesbuildr**
`GET /category`
`sync.go` | Open | Open | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (results, values), including intermediate pages that still carry a cursor. |
| **sentinelone**
`GET /tags`
`tags_get.go` | Open | Open | Open | Open | Spec. Wire `cursor`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: none of 127 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. |
| **servosity**
`GET /issues/`
`issues_list.go` | Open | Open | Open | Open | Print. Wire `cursor, page`. DRF list shapes differ: issues return next/previous/results, while backup MFA codes include count. Cursor and page modes have separate native semantics. #5527: confirm whether a successful page can omit the top-level projection (results), including intermediate pages that still carry a cursor. Fixture `drf_pagination_test.go`. |
| **sonicwall**
`GET /tenants`
`tenants_list.go` | Open | N/A | Open | Open | Spec. Wire `page`. Five standard page lists return arrays. MySonicWall tenants also has a custom list handler; its shape must be checked independently. #5527: confirm whether a successful page can omit the top-level projection (access_rules, address_objects, availableVersions and 2 more), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **sophos-central**
`GET /siem/v1/events`
`siem_events.go` | Open | Open | Open | Open | Spec. Wire `cursor, page, pageFromKey`. The compiled pager selects `items, next_cursor, has_more`. The response schema declares `has_more, items, next_cursor`. #5527: confirm whether a successful page can omit the top-level projection (bands, items), including intermediate pages that still carry a cursor. Fixture `sophos_paging_test.go`. |
| **superops**
`GET /graphql`
`worklogs.list` | Open | Open | Open | N/A | Spec. Multiple reads share a GraphQL transport. Inspect the selected operation and its pageInfo, offset, or total rather than the HTTP method alone. #5527: audited 14 CLI read call sites and 0 declared sync projections. All declared paths are dotted. |
| **synology**
`GET /webapi/entry.cgi?api=SYNO.Core.Share&method=list&version=1`
`sync.go` | Open | Open | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: confirm whether a successful page can omit the top-level projection (device_list, disks, logs and 8 more), including intermediate pages that still carry a cursor. |
| **tactical-rmm**
`GET /accounts/apikeys/`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 85 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **td-synnex**
`GET /accounts/{accountId}/orders`
`promoted_orders.go` | Fixed | Covered | Fixed | Open | Spec. Wire `pageToken`. Four paged ION lists use pageToken. Subscriptions use pagination.offset and paginationResponse.totalSize. The CLI walks short pages and the MCP replays a bounded slice. The top-level string totalCount has a different scope. Carts return carts without a total. The read-only report-data POST accepts a Report definition and returns nested results.rows. #5527: confirm whether a successful page can omit the top-level projection (cartitems, carts, categories and 8 more), including intermediate pages that still carry a cursor. Fixture `ion_book_complete_test.go`. The customers CLI consumes opaque 0 and recognizes an omitted terminal token. Without totalSize, registered subscriptions advance after a full vendor page and stop after a short or empty page. Tests traverse 52 rows and two full 51-row windows followed by an empty probe. The typed platform-envelope fixture checks all 52 IDs at a 59,995-byte pre-metadata boundary. |
| **threatdown**
`GET /v1/users`
`users_list.go` | Open | Open | Open | Open | Spec. Wire `next_cursor`. The compiled pager selects `users, next_cursor`. The response schema declares `users, total_count, next_cursor`. #5527: confirm whether a successful page can omit the top-level projection (app_block_rule_sets, categories, content_filtering_rules and 23 more), including intermediate pages that still carry a cursor. |
| **threatlocker**
`GET /OnlineDevices/OnlineDevicesGetByParameters`
`promoted_online-devices.go` | Open | N/A | Open | Open | Spec. Wire `pageNumber`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: none of 26 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. All 9 sync pagination configurations, including the fallback for unmatched resource names, advance from pageNumber on full pages without a body cursor. Both root and dependent sync use that configuration. |
| **threecx**
`GET /Fxs`
`fxs_list.go` | Open | N/A | Open | Open | Spec. Wire `$skip`. The compiled pager retains the raw response. The response schema declares `@odata.count, value`. #5527: confirm whether a successful page can omit the top-level projection (CountryCodes, Extensions, Users), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **veeam**
`GET /users`
`users_get.go` | Fixed | N/A | Fixed | N/A | Spec. Wire `offset`. 381 generated offset GETs require data. The CLI and typed MCP use meta.pagingInfo.offset, count and total. A server-capped page advances by its actual count. Nonempty errors suppress the count proof. The two VM container expansion POSTs expose offset but their compiled MCP registrations require confirmation and have no read continuation. All 200 sync pagination configurations, including the fallback for unmatched resource names, advance from offset on full pages without a body cursor. Both root and dependent sync use that configuration. Fixture `live_list_page_test.go and mcp/vspc_list_window_test.go`. |
| **vsphere**
`GET /api/vcenter/cluster`
`sync.go` | N/A | N/A | N/A | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 44 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **warranty**
`GET /orgDevices`
`apple_list.go` | N/A | N/A | Fixed | N/A | Spec. Wire `cursor`. The Apple tier GET /orgDevices requires data. The schema names meta.paging.nextCursor and limit, with no total. Dell and Lenovo use separate operations. Fixture `live_list_page_test.go`. |
| **watchguard**
`GET /rest/platform/activation/v1/recentactivations`
`activations_list-recent.go` | Open | Open | Open | Open | Spec. Wire `$skip, offset, skip`. The compiled pager selects `results`. The response schema declares `results, pagination, pagination.offset, pagination.limit, pagination.totalResults`. #5527: confirm whether a successful page can omit the top-level projection (bios, data, items and 3 more), including intermediate pages that still carry a cursor. |
| **windows-server**
`GET /certificates`
`sync.go` | N/A | N/A | N/A | Open | Spec. The compiled bridge operations enumerate WinRM resources such as /volumes and /services without a numeric window. #5527: none of 15 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. resourceSupportsPagination explicitly returns false for all resources. The generated missing-cursor branch is unreachable. |
| **xero**
`GET /Journals`
`journals_get.go` | Open | N/A | Open | Open | Print. Wire `offset, page`. The compiled pager retains the raw response. Confirm the successful response shape and termination in a vendor example. #5527: confirm whether a successful page can omit the top-level projection (Accounts, HistoryRecords, Items), including intermediate pages that still carry a cursor. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **zammad**
`GET /groups`
`sync.go` | Open | N/A | Open | Open | Spec. Check the named operation and its native list response before attributing the generated pagination fixes. #5527: none of 20 compiled CLI read call sites or 0 declared sync projections selects a single-segment list field. Verify the native reader and the raw vendor empty-page shape. All registered paged sync resources send a numeric page or offset. Full pages advance from the requested window. |
| **zoom-phone**
`GET /phone/sites`
`sites_list-phone.go` | N/A | Open | Fixed | Open | Spec. Wire `next_page_token`. 83 pagers declared next_page_token. The /phone/reports/operationlogs schema also uses that spelling and includes total_records; --page-token resumes it. #5527: confirm whether a successful page can omit the top-level projection (account_blocked_rules, alert_settings, audios and 62 more), including intermediate pages that still carry a cursor. Fixture `live_list_page_test.go`. |
