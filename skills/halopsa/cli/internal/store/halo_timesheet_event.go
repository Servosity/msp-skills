// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// ErrDuplicateTimesheetEvent makes a collision fatal even in a mixed sync.
var ErrDuplicateTimesheetEvent = errors.New("duplicate timesheet event key in one response, batch rolled back")

func isTimesheetEvent(resource string) bool {
	return resource == "timesheet-event" || resource == "timesheet-event-mine"
}

// Halo returns id 0 throughout /TimesheetEvent (#803). An action number
// belongs to its ticket. Neither the time nor the agent is immutable.
func timesheetEventID(obj map[string]any) string {
	number := func(field string) string {
		value := lookupFieldValue(obj, field)
		if value == nil {
			return ""
		}
		n, err := strconv.ParseInt(scalarIDString(value), 10, 64)
		if err != nil {
			return ""
		}
		return strconv.FormatInt(n, 10)
	}
	ticket := number("ticket_id")
	if ticket != "" && ticket != "0" {
		action := number("action_number")
		if action == "" {
			return ""
		}
		return "action:" + ticket + ":" + action
	}
	// Do not silently treat a malformed ticket reference as a break.
	if ticket == "" && lookupFieldValue(obj, "ticket_id") != nil {
		return ""
	}
	agent, kind := number("agent_id"), number("event_type")
	raw, _ := lookupRawFieldValue(obj, "start_date")
	start, _ := raw.(string)
	start = strings.TrimSpace(start)
	if agent == "" || agent == "0" || kind == "" || start == "" || strings.ContainsRune(start, 0) {
		return ""
	}
	key := "event:" + agent + ":" + kind
	for _, field := range []string{"break_type", "holiday_id", "shift_apid"} {
		part := number(field)
		if part == "" {
			if lookupFieldValue(obj, field) != nil {
				return ""
			}
			part = "0"
		}
		key += ":" + part
	}
	return key + ":" + start
}

// The old cache can hold a single event under "0" or a descriptive fallback.
// Keep recognizable rows (including old history) and their search entries.
// Preserve the selected scope and explicit retry dates. An automatic window
// from a release that collapsed rows is not evidence of a complete backfill.
func (s *Store) migrateTimesheetEvents(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `SELECT resource_type,id,data FROM resources
  WHERE resource_type IN ('timesheet-event','timesheet-event-mine') ORDER BY updated_at,rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var moves []parentKeyLegacyRow
	for rows.Next() {
		var row parentKeyLegacyRow
		if err := rows.Scan(&row.resourceType, &row.id, &row.data); err != nil {
			return err
		}
		obj, err := DecodeJSONObject([]byte(row.data))
		if err != nil || !ownIDIsZero(row.resourceType, obj) {
			continue
		}
		row.storageID = timesheetEventID(obj)
		if row.storageID != "" && row.storageID != row.id {
			moves = append(moves, row)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := applyZeroIDMoves(ctx, conn, moves); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `UPDATE sync_state SET last_synced_at=NULL,last_attempt_complete=0,
  last_cursor=CASE WHEN json_valid(last_cursor) THEN CASE WHEN json_extract(last_cursor,'$.explicit_since')=1 THEN last_cursor ELSE '' END ELSE '' END,
  total_count=(SELECT count(*) FROM resources WHERE resource_type=sync_state.resource_type)
  WHERE resource_type IN ('timesheet-event','timesheet-event-mine')`)
	return err
}
