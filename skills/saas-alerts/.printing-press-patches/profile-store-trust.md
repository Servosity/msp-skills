# Keep run profiles private

Preserve the legacy-loose-profile-store-refused hand-fix and tests.
Check the same open profile store that supplies the flags before reading
or decoding it. A missing store is allowed. An untrusted current store
must never cause a fallback to another store.

Keep the standard cliutil Darwin ACL reader and its tests. Use the
opened descriptor for both the permission check and the read. Preserve
the credkit route on connectors that use it.

Use the fleet replay tool after a reprint. It migrates to the
loose-profile-store-refused check when the generated loader and
ReadOpenedConfig are both compatible.
