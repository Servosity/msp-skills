# Preserve Halo timesheet event identity and date windows (#803)

An event with id 0 uses ticket and action number, or the agent, timestamp
and event details for non-ticket time. Apply this in the store so sync and
live reads agree. Keep the schema 16 upgrade, including the scope-preserving
checkpoint reset. Roll back duplicate keys in one batch and treat them as
integrity failures even in a mixed sync.

Only /TimesheetEvent accepts the start date. Request the past year on the
first or full sync, overlap the prior watermark by 30 days thereafter, and
respect explicit dates and retry windows. Keep TestTimesheetEventSync,
TestTimesheetEventKeys and TestTimesheetEventUpgrade with the implementation.
