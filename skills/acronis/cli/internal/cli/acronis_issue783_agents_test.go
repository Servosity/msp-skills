// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"acronis-pp-cli/internal/store"
	"github.com/spf13/cobra"
)

// Issue #783 re-test: every rollup refused, because the Agent API identifies a
// tenant by numeric ID while tenants are keyed by UUID. These rows have the
// shape of the published Agent, task and usage schemas: an agent has no tenant
// UUID, no last_seen and no version field.

const (
	acme783 = "11111111-1111-1111-1111-111111111111"
	beta783 = "22222222-2222-2222-2222-222222222222"
)

func agent783(id, tenant string, online string, build string) string {
	return `{"id":"` + id + `","hostname":"host-` + id + `","online":` + online + `,"enabled":true,
		"tenant":{"id":"` + tenant + `","name":"n"},
		"installer_version":{"current":{"major":24,"minor":10,"build_number":` + build + `}}}`
}

func seed783(t *testing.T) *store.Store {
	t.Helper()
	db := newNovelTestStore(t)
	put := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for id, name := range map[string]string{acme783: "Acme", beta783: "Beta"} {
		put(db.UpsertTenants(json.RawMessage(`{"id":"` + id + `","name":"` + name + `","kind":"customer","enabled":true}`)))
	}
	// 101 is known only from a task, 202 only from a usage (numeric there).
	put(db.UpsertTaskManager(json.RawMessage(`{"id":"1","type":"backup","state":"completed","result":{"code":"ok"},"completedAt":"2026-12-17T00:00:00Z","tenant":{"id":"101","uuid":"` + acme783 + `"}}`)))
	put(db.UpsertUsages(json.RawMessage(`{"id":"u1","tenants_id":"` + beta783 + `","tenant_id":202,"tenant_uuid":"` + beta783 + `","name":"storage"}`)))
	for _, id := range []string{acme783, beta783} {
		mustExec(t, db, `INSERT INTO offering_items(id, tenants_id, data) VALUES(?,?,'{"name":"vms","status":1}')`, "o-"+id, id)
	}
	put(db.UpsertAgentManager(json.RawMessage(agent783("a-on", "101", "true", "38844"))))
	put(db.UpsertAgentManager(json.RawMessage(agent783("a-off", "202", "false", "100"))))
	return db
}

func run783(t *testing.T, db *store.Store, build func(*rootFlags) *cobra.Command, out any, args ...string) error {
	t.Helper()
	cmd := build(&rootFlags{asJSON: true})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(append(args, "--db", dbPathOf(t, db)))
	if err := cmd.Execute(); err != nil {
		return err
	}
	if err := json.Unmarshal(buf.Bytes(), out); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, buf.String())
	}
	return nil
}

func TestIssue783AgentRollupsJoinNumericTenantIDs(t *testing.T) {
	db := seed783(t)

	var card customerCard
	if err := run783(t, db, newNovelCustomerCmd, &card, acme783); err != nil || card.AgentsTotal != 1 || card.AgentsOnline != 1 {
		t.Fatalf("customer = %+v, %v; want 1 agent, 1 online", card, err)
	}
	var audit []tenantAuditRow
	if err := run783(t, db, newNovelTenantsAuditCmd, &audit, "--include-complete"); err != nil || len(audit) != 2 || audit[0].Agents != 1 || audit[1].Agents != 1 {
		t.Fatalf("tenants audit = %+v, %v; want 1 agent on each tenant", audit, err)
	}
	var cov []coverageRow
	if err := run783(t, db, newNovelCoverageCmd, &cov); err != nil || len(cov) != 2 {
		t.Fatalf("coverage = %+v, %v; want both tenants", cov, err)
	}
	for _, r := range cov {
		if want := map[string]int{acme783: 1, beta783: 0}[r.TenantID]; r.OnlineAgents != want {
			t.Fatalf("coverage %s online agents = %d, want %d", r.TenantID, r.OnlineAgents, want)
		}
	}
	var tree any
	if err := run783(t, db, newNovelTreeCmd, &tree); err != nil {
		t.Fatalf("tree: %v", err)
	}
	if b, _ := json.Marshal(tree); strings.Count(string(b), `"agent_count":1`) != 2 {
		t.Fatalf("tree agent counts wrong: %s", b)
	}

	// Only the offline agent is stale: the API sends no last-seen time, and an
	// agent that is online now has not gone quiet.
	var stale []staleAgentRow
	if err := run783(t, db, newNovelAgentsStaleCmd, &stale, "--older-than", "3d"); err != nil {
		t.Fatalf("agents stale: %v", err)
	}
	if len(stale) != 1 || stale[0].AgentID != "a-off" || stale[0].TenantID != beta783 || stale[0].TenantName != "Beta" || stale[0].Version != "24.10.100" {
		t.Fatalf("agents stale = %+v; want only a-off, named Beta, version 24.10.100", stale)
	}

	// The installed version comes from installer_version.current.
	var rep complianceReport
	if err := run783(t, db, newNovelAgentsComplianceCmd, &rep, "--target", "24.10.38844"); err != nil {
		t.Fatalf("agents compliance: %v", err)
	}
	if rep.TotalAgents != 2 || len(rep.NonCompliant) != 1 || rep.NonCompliant[0].Reason != "behind_target" || rep.NonCompliant[0].TenantName != "Beta" {
		t.Fatalf("agents compliance = %+v; want only Beta behind target", rep)
	}
}

// An agent whose tenant cannot be identified must refuse the rollups that count
// agents, never undercount them, and must not block a rollup that reads none.
func TestIssue783UnidentifiedAgentTenantRefusesOnlyAgentRollups(t *testing.T) {
	for name, extra := range map[string]string{
		"no record carries the ID": `{"id":"9","type":"backup","tenant":{"id":"101","uuid":"` + acme783 + `"}}`,
		"two UUIDs claim the ID":   `{"id":"9","type":"backup","tenant":{"id":"202","uuid":"` + acme783 + `"}}`,
		"its UUID is not synced":   `{"id":"9","type":"backup","tenant":{"id":"303","uuid":"33333333-3333-3333-3333-333333333333"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			db := seed783(t)
			if err := db.UpsertTaskManager(json.RawMessage(extra)); err != nil {
				t.Fatal(err)
			}
			if name != "two UUIDs claim the ID" {
				if err := db.UpsertAgentManager(json.RawMessage(agent783("a-lost", "303", "true", "1"))); err != nil {
					t.Fatal(err)
				}
			}
			for cmd, build := range map[string]func(*rootFlags) *cobra.Command{
				"tenants audit": newNovelTenantsAuditCmd, "coverage": newNovelCoverageCmd, "tree": newNovelTreeCmd,
				"agents stale": newNovelAgentsStaleCmd, "agents compliance": newNovelAgentsComplianceCmd,
			} {
				var out any
				if err := run783(t, db, build, &out); err == nil || !strings.Contains(err.Error(), "1 agent(s) cannot be matched") {
					t.Fatalf("%s: want refusal counting 1 agent, got %v", cmd, err)
				}
			}
			var out any
			if err := run783(t, db, newNovelCustomerCmd, &out, acme783); err == nil {
				t.Fatal("customer must refuse")
			}
			for cmd, build := range map[string]func(*rootFlags) *cobra.Command{
				"health": newNovelHealthCmd, "failures": newNovelFailuresCmd, "freshness": newNovelFreshnessCmd,
			} {
				if err := run783(t, db, build, &out); err != nil {
					t.Fatalf("%s reads no agents and must run: %v", cmd, err)
				}
			}
		})
	}
}

// The refusal names an affected agent, so the operator can act on it.
func TestIssue783RefusalNamesTheAgent(t *testing.T) {
	db := seed783(t)
	if err := db.UpsertAgentManager(json.RawMessage(agent783("a-lost", "303", "true", "1"))); err != nil {
		t.Fatal(err)
	}
	err := acronisRequireCompleteMirror(db, "agent-manager")
	if err == nil || !strings.Contains(err.Error(), `agent "a-lost" on host "host-a-lost", Acronis tenant "303" named "n"`) {
		t.Fatalf("got %v", err)
	}
}

// tenant_uuid is optional on a usage; the tenant it was requested for is not.
func TestIssue783UsageWithoutTenantUUIDStillMaps(t *testing.T) {
	db := seed783(t)
	for _, data := range []string{`{"tenant_id":202,"name":"storage"}`, `{"tenant_id":202,"tenant_uuid":"","name":"storage"}`} {
		mustExec(t, db, `UPDATE usages SET data = ?`, data)
		if err := acronisRequireCompleteMirror(db, "agent-manager"); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
	}
}

// A failed agents sync blocks the rollups that read agents and no others.
func TestIssue783FailedAgentsSyncBlocksOnlyAgentRollups(t *testing.T) {
	db := seed783(t)
	for _, clean := range [][]string{nil, {"tenants", "task-manager"}} {
		if err := acronisSetMirrorState(db, false, clean...); err != nil {
			t.Fatal(err)
		}
	}
	var out any
	if err := run783(t, db, newNovelHealthCmd, &out); err != nil {
		t.Fatalf("health reads no agents and must run: %v", err)
	}
	if err := run783(t, db, newNovelAgentsStaleCmd, &out); err == nil || !strings.Contains(err.Error(), "agent-manager") {
		t.Fatalf("agents stale must refuse naming agent-manager, got %v", err)
	}
}

// A customer whose machines all sit in a unit is credited with them. Its partner
// is not, and a parent loop in the data still ends.
func TestIssue783UnitsCountTowardTheirCustomer(t *testing.T) {
	db := newNovelTestStore(t)
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	seedTenant(t, db, "p", "Partner", "partner", "")
	seedTenant(t, db, "c", "Customer", "customer", "p")
	seedTenant(t, db, "u", "Unit", "unit", "c")
	seedTenant(t, db, "uu", "Sub-unit", "Unit", "u")
	seedTenant(t, db, "x", "Loop", "unit", "y")
	seedTenant(t, db, "y", "Loop", "unit", "x")
	mustExec(t, db, `UPDATE tenants SET enabled = 1`)
	mustExec(t, db, `INSERT INTO agent_manager(id, data, tenant_id, hostname, status) VALUES('a','{}','uu','h','online')`)
	mustExec(t, db, `INSERT INTO users(id, data, tenants_id) VALUES('w','{}','u')`)
	mustExec(t, db, `INSERT INTO clients(id, data, tenant_id) VALUES('k','{}','u')`)
	seedTask(t, db, "1", "uu", "backup", "completed", "ok", "2026-12-16T23:00:00Z")
	audit, err := computeTenantAudit(db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range audit {
		want := 0
		if r.TenantID == "c" || r.TenantID == "u" {
			want = 1
		}
		if r.Users != want || r.OAuthClients != want {
			t.Fatalf("audit %+v; want %d user and client", r, want)
		}
		if (r.Agents == 1) != (r.TenantID == "c" || r.TenantID == "u" || r.TenantID == "uu") {
			t.Fatalf("audit agents wrong: %+v", r)
		}
	}
	card, err := computeCustomerCard(db, "c", now)
	if err != nil || card.AgentsTotal != 1 || card.Users != 1 || card.OAuthClients != 1 || card.TasksOK7d != 1 || card.LastSuccess == "" {
		t.Fatalf("customer = %+v, %v; want its units' agent, user, client and backup", card, err)
	}
	if card, err = computeCustomerCard(db, "p", now); err != nil || card.AgentsTotal != 0 || card.TasksTotal7d != 0 {
		t.Fatalf("partner = %+v, %v; want none of its customer's rows", card, err)
	}
}

// Coverage and freshness judge a customer on its own rows only. Crediting a
// healthy unit to it hid the customer's own failing machines.
func TestIssue783HealthyUnitNeverHidesUnprotectedMachines(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	db := newNovelTestStore(t)
	seedTenant(t, db, "c", "Customer", "customer", "")
	seedTenant(t, db, "u", "Unit", "unit", "c")
	mustExec(t, db, `INSERT INTO agent_manager(id, data, tenant_id, status) VALUES('own','{}','c','offline'), ('a','{}','u','online')`)
	seedTask(t, db, "1", "u", "backup", "completed", "ok", "2026-12-16T23:00:00Z")
	seedTask(t, db, "2", "c", "protect_machine", "completed", "error", "2026-12-16T23:00:00Z")
	for _, id := range []string{"c", "u"} {
		mustExec(t, db, `INSERT INTO offering_items(id, tenants_id, data) VALUES(?,?,'{"name":"vms","status":1}')`, "o-"+id, id)
	}
	cov, err := computeCoverage(db, 7, true, now)
	if err != nil || len(cov) != 1 || cov[0].TenantID != "c" || cov[0].OnlineAgents != 0 || cov[0].RecentSuccess {
		t.Fatalf("coverage --unprotected = %+v, %v; want only the customer, with nothing of its unit's", cov, err)
	}
	fresh, err := computeFreshness(db, 24*time.Hour, true, "", now)
	if err != nil || len(fresh) != 1 || fresh[0].TenantID != "c" {
		t.Fatalf("freshness --breached = %+v, %v; want only the customer", fresh, err)
	}
}

func TestIssue783TreeShowsSelfParentedRoot(t *testing.T) {
	db := newNovelTestStore(t)
	seedTenant(t, db, "p", "Partner", "partner", "p")
	seedTenant(t, db, "c", "Customer", "customer", "p")
	roots, err := buildTenantForest(db)
	if err != nil || len(roots) != 1 || roots[0].ID != "p" || len(roots[0].Children) != 1 {
		t.Fatalf("tree = %+v, %v; want the partner with its customer", roots, err)
	}
	card, err := computeCustomerCard(db, "p", time.Now())
	if err != nil || card.ChildTenants != 1 {
		t.Fatalf("customer = %+v, %v; want 1 child, not itself", card, err)
	}
}

// When Acronis does report a last-seen time, it still decides for an online agent.
func TestIssue783StaleStillReadsLastSeen(t *testing.T) {
	db := newNovelTestStore(t)
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	for id, seen := range map[string]any{"old": "2026-11-01T00:00:00Z", "new": "2026-12-16T23:00:00Z", "none": nil} {
		mustExec(t, db, `INSERT INTO agent_manager(id, data, status, last_seen) VALUES(?,'{}','online',?)`, id, seen)
	}
	rows, err := computeStaleAgents(db, 72*time.Hour, now)
	if err != nil || len(rows) != 1 || rows[0].AgentID != "old" {
		t.Fatalf("stale = %+v, %v; want only old", rows, err)
	}
}

// Report text never sends a vendor string's control characters to the terminal.
func TestIssue783ReportTextIsScrubbed(t *testing.T) {
	const evil = "e\x1b]0;pwn\x07vil"
	if got := truncate(evil, 24); strings.ContainsAny(got, "\x1b\x07") {
		t.Fatalf("truncate = %q", got)
	}
	var b strings.Builder
	renderTree(&b, &treeNode{ID: "t", Name: evil, Kind: "customer"}, 0, 0)
	if strings.ContainsAny(b.String(), "\x1b\x07") {
		t.Fatalf("tree = %q", b.String())
	}
}
