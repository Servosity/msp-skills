# Keep unchanged search entries on sync (#806)

In the generic resource upsert, save the merged resource and refresh its
timestamps. Skip the FTS5 delete and insert only when the stored index row
matches the rowid, identity and searchable text. An absent or stale entry
must still be repaired. Sort object keys recursively when extracting text
and retain array order. Otherwise unchanged JSON can yield different text.

Keep the tests in `cli/internal/store/halo_fts_test.go` until the generator
covers unchanged writes, search updates, missing entries and stable ordering.
