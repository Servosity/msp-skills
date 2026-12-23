// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"acronis-pp-cli/internal/client"
	"acronis-pp-cli/internal/store"
)

// acronisRootTenant asks the authenticated API which tenant owns this client.
// Never choose the first tenant in a partner's accessible tenant collection.
func acronisRootTenant(ctx context.Context, c *client.Client) (string, error) {
	path := "/api/2/users/me"
	clientID := os.Getenv("ACRONIS_CLIENT_ID")
	if clientID == "" && c.Config != nil {
		clientID = c.Config.ClientID
	}
	if clientID != "" {
		path = "/api/2/clients/" + url.PathEscape(clientID)
	}
	data, err := c.Get(ctx, path, nil)
	if err != nil {
		return "", fmt.Errorf("resolve root tenant: %w; supply an explicit tenant scope", err)
	}
	var obj struct {
		TenantID string `json:"tenant_id"`
	}
	if err := json.Unmarshal(data, &obj); err != nil || obj.TenantID == "" {
		return "", fmt.Errorf("root tenant missing from authenticated identity; supply an explicit tenant scope")
	}
	return obj.TenantID, nil
}

// acronisUnpagedDependent reports whether a per-tenant list is a single,
// unpaginated response. Acronis documents no limit or after on
// /tenants/{id}/users and /tenants/{id}/offering_items (issue #783).
func acronisUnpagedDependent(resource string) bool {
	return resource == "users" || resource == "offering_items"
}

// acronisDependentPage adapts one per-tenant page to the store. The tenant
// users list is bare user UUIDs, so each becomes {"id": uuid}. An unpaginated
// list that names any continuation (the shared paginator's nextCursor or
// hasMore, or Acronis's paging.cursors.after) is refused, never stored as
// complete.
func acronisDependentPage(resource string, data json.RawMessage, items []json.RawMessage, nextCursor string, hasMore bool) ([]json.RawMessage, error) {
	if !acronisUnpagedDependent(resource) {
		return items, nil
	}
	if nextCursor != "" || hasMore || acronisHasContinuation(data) {
		return nil, fmt.Errorf("%s returned a next-page cursor on an endpoint documented as unpaginated; refusing a partial list", resource)
	}
	if resource != "users" {
		return items, nil
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		var id string
		if json.Unmarshal(item, &id) != nil {
			out = append(out, item)
			continue
		}
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("users returned an empty user id")
		}
		obj, err := json.Marshal(map[string]string{"id": id})
		if err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	return out, nil
}

// acronisHasContinuation reports whether data, outside the top-level "items",
// says anything about a next page, in any location and any spelling the
// shared paginator or a REST/HAL/GraphQL API uses: a key whose normalized
// name contains next, after, cursor, continu, more or pagetoken (but never
// before/prev) carrying a non-empty scalar or list, or a "next"-named key
// carrying a non-empty object (HAL _links.next.href). Every object and array
// is searched; nesting deeper than the walk proves anything counts as a
// continuation (fail closed). An unpaginated list must say nothing about a
// next page; an empty cursor in one place never cancels one in another
// (issue #783 review).
func acronisHasContinuation(data json.RawMessage) bool {
	var root any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep every valid JSON number (1e400) instead of failing the walk
	if dec.Decode(&root) != nil {
		return true // a page this walk cannot read is never certified complete
	}
	if obj, ok := root.(map[string]any); ok {
		delete(obj, "items")
	}
	return acronisContinuationIn(root, 0)
}

func acronisContinuationIn(v any, depth int) bool {
	if depth > 32 {
		return true
	}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if acronisContinuationIn(e, depth+1) {
				return true
			}
		}
	case map[string]any:
		for key, val := range x {
			norm := strings.NewReplacer("_", "", "-", "", ".", "", "@", "", "$", "").Replace(strings.ToLower(key))
			named := false
			for _, part := range []string{"next", "after", "cursor", "continu", "more", "pagetoken"} {
				named = named || strings.Contains(norm, part)
			}
			named = named && !strings.Contains(norm, "before") && !strings.Contains(norm, "prev")
			_, isObject := val.(map[string]any)
			if named && !acronisWalkValueEmpty(val) && (!isObject || strings.Contains(norm, "next")) {
				return true
			}
			if acronisContinuationIn(val, depth+1) {
				return true
			}
		}
	}
	return false
}

// acronisWalkValueEmpty is acronisJSONValueEmpty for a value decoded with
// UseNumber: a number is empty only when its literal is exactly zero, so no
// float rounding (1e-400 underflowing to 0) can hide a continuation.
func acronisWalkValueEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case json.Number:
		mantissa := strings.TrimLeft(strings.SplitN(strings.ToLower(x.String()), "e", 2)[0], "+-")
		return strings.Trim(mantissa, "0.") == ""
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// acronisActivitiesShrink returns a smaller page size to retry an activities
// page that timed out. The ca01 endpoint can take longer than --timeout to
// answer a full page of a large history (issue #783).
func acronisActivitiesShrink(ctx context.Context, resource string, err error, limit int) (int, bool) {
	const floor = 10 // halve, never below 10; stop once 10 has been tried
	if resource != "task-manager-v2-activities" || ctx.Err() != nil || limit <= floor {
		return 0, false
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) || strings.Contains(err.Error(), "Client.Timeout exceeded") {
		return max(floor, limit/2), true
	}
	return 0, false
}

// Acronis documents paging.cursors in its guide and cursors in its OpenAPI.
// An existing empty cursor object is an explicit terminal page, even when full.
func acronisPageCursor(obj map[string]json.RawMessage) (string, bool) {
	for _, key := range []string{"paging", ""} {
		container := obj
		if key != "" {
			if json.Unmarshal(obj[key], &container) != nil {
				continue
			}
		}
		var cursors map[string]json.RawMessage
		if raw, ok := container["cursors"]; ok && json.Unmarshal(raw, &cursors) == nil && cursors != nil {
			var after string
			_ = json.Unmarshal(cursors["after"], &after)
			return after, true
		}
	}
	return "", false
}

func acronisTaskOrder(order string) string {
	fields := strings.Fields(order)
	if len(fields) == 2 && (strings.EqualFold(fields[1], "asc") || strings.EqualFold(fields[1], "desc")) {
		return strings.ToLower(fields[1]) + "(" + fields[0] + ")"
	}
	return order
}

// acronisTaskPartitions maps each task-manager list endpoint to the sync
// partition that mirrors it (sync.go syncResourcePath).
var acronisTaskPartitions = map[string]string{
	"/api/task_manager/v2/tasks":      "task-manager",
	"/api/task_manager/v2/activities": "task-manager-v2-activities",
}

// acronisPartitionEndpoints lists, for each partition sync mirrors, the
// endpoints whose answers are that partition's rows: the list path and the
// detail path ("*" is one path segment). It is the one table that picks the
// partition of every store read and write outside sync: the read resolvers,
// their local fallback, write-through and mutation answers (hand-fix
// handfixes.json read-partition-by-endpoint). The rollups trust each partition
// to hold one endpoint's rows, so an activity, a hardware node or a settings
// object never lands in the tasks or agents partition.
var acronisPartitionEndpoints = map[string][]string{
	"clients":                    {"api/2/clients", "api/2/clients/*"},
	"tenants":                    {"api/2/tenants", "api/2/tenants/*"},
	"users":                      {"api/2/tenants/*/users"},
	"usages":                     {"api/2/tenants/*/usages"},
	"offering_items":             {"api/2/tenants/*/offering_items"},
	"agent-manager":              {"api/agent_manager/v2/agents", "api/agent_manager/v2/agents/*"},
	"task-manager":               {"api/task_manager/v2/tasks", "api/task_manager/v2/tasks/*"},
	"task-manager-v2-activities": {"api/task_manager/v2/activities", "api/task_manager/v2/activities/*"},
}

// acronisPartition returns the local partition for a store read or write of
// path, which the command labelled label. The endpoint decides: a listed path
// maps to its partition. Any other path keeps a label of its own (reports,
// remote_search) but never a mirrored one: it gets "", no partition, so
// nothing is written and no local read answers it.
func acronisPartition(label, path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	for partition, patterns := range acronisPartitionEndpoints {
		for _, pattern := range patterns {
			if acronisPathMatches(strings.Split(pattern, "/"), segs) {
				return partition
			}
		}
	}
	if _, mirrored := acronisPartitionEndpoints[strings.ReplaceAll(label, "-", "_")]; mirrored {
		return ""
	}
	if _, mirrored := acronisPartitionEndpoints[label]; mirrored {
		return ""
	}
	return label
}

// acronisPathMatches: "*" matches one id segment. An id never holds ':', so
// a custom method (agents/update:force) is not a detail path.
func acronisPathMatches(pattern, segs []string) bool {
	if len(pattern) != len(segs) {
		return false
	}
	for i, p := range pattern {
		if p == "*" {
			if segs[i] == "" || strings.Contains(segs[i], ":") {
				return false
			}
		} else if p != segs[i] {
			return false
		}
	}
	return true
}

// resolveAcronisTaskRead serves a task or activity list. The endpoint path,
// never the caller's resource label, selects the local partition, so an
// activities read cannot be answered from the tasks mirror.
func resolveAcronisTaskRead(ctx context.Context, c *client.Client, flags *rootFlags, _ string, path string, params map[string]string, all bool, hints io.Writer) (json.RawMessage, DataProvenance, error) {
	resource, ok := acronisTaskPartitions[path]
	if !ok {
		return nil, DataProvenance{}, fmt.Errorf("unsupported task list path %q", path)
	}
	if flags.dataSource == "local" {
		if params["tenant_id"] != "" {
			return nil, DataProvenance{}, usageErr(fmt.Errorf("--tenant-id requires live enumeration; use --data-source live"))
		}
		data, prov, err := resolveLocal(ctx, flags, hints, resource, true, path, params, "user_requested")
		return data, attachFreshness(prov, flags), err
	}
	tenant := params["tenant_id"]
	clean := map[string]string{}
	names := map[string]string{"result_code": "resultCode", "policy_id": "policyId", "resource_id": "resourceId", "task_id": "taskId"}
	for k, v := range params {
		if k == "tenant_id" || v == "" || v == "0" {
			continue
		}
		if name, ok := names[k]; ok {
			k = name
		}
		if k == "order" {
			v = acronisTaskOrder(v)
		}
		clean[k] = v
	}
	if tenant != "" && clean["after"] != "" {
		return nil, DataProvenance{}, usageErr(fmt.Errorf("--tenant-id scans all pages; omit --after"))
	}
	if n, err := strconv.Atoi(clean["limit"]); err != nil || n < 1 {
		return nil, DataProvenance{}, usageErr(fmt.Errorf("--limit must be positive"))
	}
	data, err := acronisTaskPages(ctx, c, path, clean, all || tenant != "", tenant)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return data, attachFreshness(DataProvenance{Source: "live"}, flags), nil
}

type acronisGetter interface {
	Get(context.Context, string, map[string]string) (json.RawMessage, error)
}

func acronisTaskPages(ctx context.Context, c acronisGetter, path string, params map[string]string, all bool, tenant string) (json.RawMessage, error) {
	items := make([]json.RawMessage, 0)
	seen := map[string]bool{}
	if params["after"] != "" {
		seen[params["after"]] = true
	}
	limit, _ := strconv.Atoi(params["limit"])
	for page := 0; page < paginatedGetMaxPages; page++ {
		data, err := c.Get(ctx, path, params)
		if err != nil {
			return nil, err
		}
		if isDryRunResponseForClient(c, data) {
			return data, nil
		}
		// Every page, the single-page read included, must pass the shared
		// validator: an in-band failure is never returned as data.
		if err := acronisValidatePage(data); err != nil {
			return nil, err
		}
		if !all {
			return data, nil
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal(data, &envelope) != nil {
			return nil, fmt.Errorf("invalid task response")
		}
		var batch []json.RawMessage
		if json.Unmarshal(envelope["items"], &batch) != nil || batch == nil {
			return nil, fmt.Errorf("task response missing items array")
		}
		for _, item := range batch {
			if tenant != "" {
				obj, err := store.DecodeJSONObject(item)
				if err != nil {
					return nil, err
				}
				id := store.LookupFieldValue(obj, "tenant_id")
				if id == nil {
					return nil, fmt.Errorf("cannot filter task with missing tenant identity")
				}
				if fmt.Sprint(id) != tenant {
					continue
				}
			}
			items = append(items, item)
		}
		next, known := acronisPageCursor(envelope)
		if next == "" {
			if !known && len(batch) >= limit {
				return nil, fmt.Errorf("task results incomplete: full page without pagination cursor")
			}
			return json.Marshal(items)
		}
		if seen[next] {
			return nil, fmt.Errorf("task results incomplete: repeated pagination cursor")
		}
		seen[next] = true
		// The cursor carries filters/order. Continuations send only limit and after.
		params = map[string]string{"limit": params["limit"], "after": next}
	}
	return nil, fmt.Errorf("task results incomplete: pagination page limit reached")
}

// acronisMirrorBase is what every rollup reads: tenant names. A rollup that
// reads agents also needs "agent-manager", which turns on the agent-to-tenant
// check below.
var acronisMirrorBase = []string{"tenants"}

// acronisAgents is the agent table every rollup reads, in place of
// agent_manager. The Agent API identifies an agent's tenant by numeric ID and
// name only, never by the UUID that keys tenants. Tasks carry both. A usage
// carries the numeric ID, and its UUID is tenant_uuid or, when that optional
// field is absent, the tenant sync requested it for (tenants_id). A numeric ID
// that maps to two UUIDs, or to none, stays numeric and
// acronisRequireCompleteMirror refuses it; names are never used to guess. The
// API has no version field either: installer_version.current is the installed
// agent version. Resolved on read, so an existing mirror needs no new sync
// (issue #783).
//
// Each task or usage states a true ID pair by itself, so a partial tasks or
// usages sync can leave an agent unmatched (refused) but never mismatched. That
// is why these rollups do not require those two resources to be complete: one
// tenant's failed usages must not block every agent rollup.
const acronisAgents = `(
	SELECT a.id, a.hostname, a.last_seen, a.status, json_extract(a.data, '$.tenant.name') AS vendor_tenant,
		COALESCE(NULLIF(a.version, ''),
			json_extract(a.data, '$.installer_version.current.major') || '.' ||
			json_extract(a.data, '$.installer_version.current.minor') || '.' ||
			json_extract(a.data, '$.installer_version.current.build_number')) AS version,
		COALESCE(m.uuid, a.tenant_id) AS tenant_id
	FROM agent_manager a
	LEFT JOIN (
		SELECT num, MIN(uuid) AS uuid FROM (
			SELECT CAST(json_extract(data, '$.tenant.id') AS TEXT) AS num, json_extract(data, '$.tenant.uuid') AS uuid FROM task_manager
			UNION
			SELECT CAST(json_extract(data, '$.tenant_id') AS TEXT), COALESCE(NULLIF(json_extract(data, '$.tenant_uuid'), ''), tenants_id) FROM usages
		) WHERE num <> '' AND uuid <> '' GROUP BY num HAVING COUNT(*) = 1
	) m ON m.num = a.tenant_id
)`

// acronisOwners pairs every tenant with itself and, for a unit, with each tenant
// above it up to and including its customer. Units are a customer's own
// departments or sites: without this a customer whose machines all sit in units
// reads as having no agents. Use it for counts only, never to decide that a
// customer is protected or fresh: one healthy unit would hide failing machines.
// Partners and folders are never credited with their customers' rows.
const acronisOwners = `(
	WITH RECURSIVE o(tenant, owner) AS (
		SELECT id, id FROM tenants
		UNION
		SELECT o.tenant, t.parent_id FROM o JOIN tenants t ON t.id = o.owner WHERE LOWER(t.kind) = 'unit' AND t.parent_id <> ''
	) SELECT tenant, owner FROM o
)`

// acronisSetMirrorState records which resources the last unfiltered full sync
// enumerated cleanly (issue #783). complete=false clears every record; it runs
// before any sync writes. clean lists the resources that finished with no
// error and no warning; complete=true marks the whole snapshot clean.
func acronisSetMirrorState(db *store.Store, complete bool, clean ...string) error {
	if _, err := db.DB().Exec(`CREATE TABLE IF NOT EXISTS acronis_mirror_state (id INTEGER PRIMARY KEY CHECK(id=1), complete INTEGER NOT NULL)`); err != nil {
		return err
	}
	if _, err := db.DB().Exec(`CREATE TABLE IF NOT EXISTS acronis_mirror_resources (resource TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	if len(clean) == 0 {
		if _, err := db.DB().Exec(`DELETE FROM acronis_mirror_resources`); err != nil {
			return err
		}
	}
	for _, resource := range clean {
		if _, err := db.DB().Exec(`INSERT OR IGNORE INTO acronis_mirror_resources(resource) VALUES(?)`, resource); err != nil {
			return err
		}
	}
	// 1 = whole snapshot clean. 2 = per-resource record in
	// acronis_mirror_resources. 0 = nothing trusted. A binary older than this
	// record resets the state to 0 when its sync starts and reads only 1, so a
	// stale record can never vouch for tables an older sync rewrote.
	state := 0
	if complete {
		state = 1
	} else if len(clean) > 0 {
		state = 2
	}
	_, err := db.DB().Exec(`INSERT INTO acronis_mirror_state(id,complete) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET complete=excluded.complete`, state)
	return err
}

// acronisRequireCompleteMirror refuses a rollup unless the last unfiltered
// full sync finished cleanly on every resource the rollup reads (needs, plus
// acronisMirrorBase). A resource no rollup reads, such as activities, cannot
// block one (issue #783).
func acronisRequireCompleteMirror(db *store.Store, needs ...string) error {
	var complete int
	if err := db.DB().QueryRow(`SELECT complete FROM acronis_mirror_state WHERE id=1`).Scan(&complete); err != nil {
		return fmt.Errorf("local mirror is incomplete or predates completeness tracking; run 'acronis-cli sync --full' successfully before using rollups")
	}
	if complete != 1 && complete != 2 {
		return fmt.Errorf("local mirror is incomplete or predates completeness tracking; run 'acronis-cli sync --full' successfully before using rollups")
	}
	if complete != 1 {
		var missing []string
		for _, resource := range append(append([]string(nil), acronisMirrorBase...), needs...) {
			var n int
			if err := db.DB().QueryRow(`SELECT COUNT(*) FROM acronis_mirror_resources WHERE resource=?`, resource).Scan(&n); err != nil || n == 0 {
				missing = append(missing, resource)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("local mirror is missing complete %s data: the last 'acronis-cli sync --full' did not finish that resource cleanly (or no full sync has run); fix what its sync_error or sync_warning names and run 'acronis-cli sync --full' again", strings.Join(missing, ", "))
		}
	}
	if !slices.Contains(needs, "agent-manager") {
		return nil
	}
	// Refuse a misleading zero-agent rollup when an agent's tenant is unknown.
	var unmatched int
	var agent, host, tenant, name string
	if err := db.DB().QueryRow(`SELECT COUNT(*), COALESCE(MIN(a.id), ''), COALESCE(a.hostname, ''), COALESCE(a.tenant_id, ''), COALESCE(a.vendor_tenant, '')
		FROM `+acronisAgents+` a LEFT JOIN tenants t ON a.tenant_id=t.id WHERE t.id IS NULL`).Scan(&unmatched, &agent, &host, &tenant, &name); err != nil {
		return err
	}
	if unmatched > 0 {
		return fmt.Errorf("%d agent(s) cannot be matched to exactly one synced tenant (for example agent %q on host %q, Acronis tenant %q named %q), so any rollup that counts agents would be wrong. "+
			"Acronis links an agent to its tenant only through that tenant's tasks and usages: run 'acronis-cli sync --full' and check that tasks and usages finish cleanly. "+
			"If they did, the tenant has no task or usage yet, is missing from the synced tenant list, or shares its ID with another tenant", unmatched, agent, host, tenant, name)
	}
	return nil
}

// AcronisTaskRead shares task parameter translation with the direct MCP tools.
func AcronisTaskRead(ctx context.Context, c *client.Client, path string, params map[string]string) (json.RawMessage, error) {
	if _, ok := acronisTaskPartitions[path]; !ok {
		return nil, fmt.Errorf("unsupported task list path")
	}
	if params["limit"] == "" {
		params["limit"] = "100"
	}
	data, _, err := resolveAcronisTaskRead(ctx, c, &rootFlags{dataSource: "live"}, "task-manager", path, params, params["after"] == "", io.Discard)
	return data, err
}

// AcronisSearchRead preserves public MCP names while using the account API contract.
func AcronisSearchRead(ctx context.Context, c *client.Client, params map[string]string) (json.RawMessage, error) {
	text := params["query"]
	tenant := params["tenant_id"]
	limit := params["limit"]
	if limit == "" {
		limit = "10"
	}
	n, err := strconv.Atoi(limit)
	if len([]rune(text)) < 3 || err != nil || n < 1 || n > 300 {
		return nil, fmt.Errorf("search requires at least 3 characters and limit between 1 and 300")
	}
	if tenant == "" {
		tenant, err = acronisRootTenant(ctx, c)
		if err != nil {
			return nil, err
		}
	}
	return c.Get(ctx, "/api/2/search", map[string]string{"text": text, "tenant": tenant, "limit": limit})
}

// acronisPageFailureKeys name in-band failure or partial-data signals. Any of
// them carrying a non-empty value (a message, a list, an object, true, a
// non-zero number) at the top level or inside any top-level object other than
// "items" (paging, meta, pagination, ...) marks the page as not a complete,
// successful enumeration.
var acronisPageFailureKeys = []string{
	"error", "errors", "warning", "warnings", "failure", "failures",
	"partial", "incomplete", "truncated",
}

// acronisJSONValueEmpty reports whether raw is absent, null, false, 0, "",
// [] or {}.
func acronisJSONValueEmpty(raw json.RawMessage) bool {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return len(raw) == 0
	}
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case float64:
		return x == 0
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// acronisPageSignalsFailure reports any in-band failure signal: the generated
// success/ok/status detector (on the page and on every top-level object), or a
// non-empty acronisPageFailureKeys value at the top level or inside any
// top-level object other than "items". Any signal wins.
func acronisPageSignalsFailure(data json.RawMessage, envelope map[string]json.RawMessage) bool {
	if responseDeclaresFailure(data) {
		return true
	}
	containers := []map[string]json.RawMessage{envelope}
	for key, raw := range envelope {
		if key == "items" {
			continue
		}
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) == nil && nested != nil {
			if envelopeReportsFailure(nested) {
				return true
			}
			containers = append(containers, nested)
		}
	}
	for _, container := range containers {
		for _, key := range acronisPageFailureKeys {
			if raw, ok := container[key]; ok && !acronisJSONValueEmpty(raw) {
				return true
			}
		}
	}
	return false
}

func acronisValidatePage(data json.RawMessage) error {
	var items []json.RawMessage
	if json.Unmarshal(data, &items) == nil && items != nil {
		return nil
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(data, &envelope) == nil && json.Unmarshal(envelope["items"], &items) == nil && items != nil {
		if acronisPageSignalsFailure(data, envelope) {
			return fmt.Errorf("incomplete response: the API reported a failure or partial result in-band")
		}
		for _, key := range []string{"paging", ""} {
			container := envelope
			if key != "" {
				raw, exists := envelope[key]
				if !exists {
					continue
				}
				if json.Unmarshal(raw, &container) != nil || container == nil {
					return fmt.Errorf("malformed paging object")
				}
			}
			if raw, exists := container["cursors"]; exists {
				var cursors map[string]json.RawMessage
				if json.Unmarshal(raw, &cursors) != nil || cursors == nil {
					return fmt.Errorf("malformed cursors object")
				}
				if after, exists := cursors["after"]; exists {
					var cursor string
					if len(after) == 0 || after[0] != '"' || json.Unmarshal(after, &cursor) != nil {
						return fmt.Errorf("malformed after cursor")
					}
				}
			}
		}
		if more, known := pageExplicitHasMore(data); known && more {
			next, _ := extractPaginationFromEnvelope(envelope, "after", "")
			if next == "" {
				return fmt.Errorf("incomplete response: more data declared without a cursor")
			}
		}
		return nil
	}
	return fmt.Errorf("incomplete sync: expected an items array in the API response")
}

// acronisLockMirror serializes whole runs, including independent MCP processes.
// O_EXCL is supported on every release platform. A crash leaves a conservative
// stale lock; operators must verify no sync is active before removing it.
func acronisLockMirror(dbPath string) (func(), error) {
	canonical, err := filepath.EvalSymlinks(dbPath)
	if err != nil {
		return nil, err
	}
	canonical, err = filepath.Abs(canonical)
	if err != nil {
		return nil, err
	}
	lockPath := canonical + ".sync.lock"
	directory, err := os.OpenRoot(filepath.Dir(canonical))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(canonical) + ".sync.lock"
	file, err := directory.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		_ = directory.Close()
		return nil, fmt.Errorf("mirror is locked or lock cannot be created: %w; after an interrupted sync, verify no sync is running before removing %s", err, lockPath)
	}
	if err := file.Close(); err != nil {
		_ = directory.Remove(name)
		_ = directory.Close()
		return nil, err
	}
	return func() { _ = directory.Remove(name); _ = directory.Close() }, nil
}
