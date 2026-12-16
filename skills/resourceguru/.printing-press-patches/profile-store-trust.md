# Keep run profiles private

Preserve the legacy-loose-profile-store-refused hand-fix and tests.
Check the same open profile store that supplies the flags before reading
or decoding it. A missing store is allowed. An untrusted current store
must never cause a fallback to another store.

On macOS, preserve the pinned purego dependency and checksums. Use the
already loaded libSystem image for fgetattrlist and mbr_uid_to_uuid.
Keep the descriptor replacement and ACL tests. Do not reopen by path or
substitute mode bits for an extended ACL check.

Use the fleet replay tool after a reprint. It migrates to the
loose-profile-store-refused check when the generated loader and
ReadOpenedConfig are both compatible.
