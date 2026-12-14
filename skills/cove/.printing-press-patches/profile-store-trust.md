# Check profile permissions before applying flags

Keep the permission check in loadProfileStore for both the current store
and the legacy fallback. Read the bytes and check permissions on the same
open file. Only try the legacy location when the current file is absent.
Reject an untrusted store before decoding it or applying any profile flags.

Preserve TestLooseRunProfileStoreIsRefused and the loose-profile-store-refused
entry in handfixes.json. Replay may switch from ReadConfigTrust to
ReadOpenedConfig when the generated CLI supplies it.
