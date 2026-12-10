# HaloPSA credential and transport behavior

Preserve the runtime and fixture assertions in the credential and transport entries
of handfixes.json when replacing generated code. The source templates at Printing
Press v4.35.6 still produce the previous behavior.

Credential storage must distinguish profile, global, and externally managed
logins. Logout shares the refresh lock and prevents an old renewal from
restoring the cleared login. A persisted refresh login ID survives rotation.
A routing tuple cannot identify an opaque bearer. Select a bearer-specific
store unless the login has a verified refresh identity or a client pair.
Leave an unmarked historic database in place. Only a confirmed owner may
open an existing unscoped database. Compare the login generation in settings
and the destination credential sidecar under the mint save lock. Explicit login
and logout start a new generation. When an explicit profile borrows the global
login, record the source and destination selected at load. Repeat profile
selection while holding both writers' locks in the shared order before saving
a mint. Carry the verified generation into the first profile save. A legacy
source without a generation must still carry the original credentials.
Keep server URLs out of origin refusals. Load and refresh
must judge credentials on the descriptor read, after rejecting special files.
Untrusted settings cannot select host variables for a trusted credential
or supply the login generation. Check Unix mode, owner and Darwin ACL on the
same opened credential. Snapshot trusted global sidecars under the writer lock.
Rollback verifies the published entry and its contents in the pinned directory.
Restore a prior alias only while its verified target and bytes still match.
Profile sidecars reject links and reparse points. Keep their directory pinned
and retain the new file identity and digest once rename succeeds. If the
verification read fails, compensate that write only while the same file and
contents remain. Report the verification and rollback errors if both fail.
Refresh restores earlier completed writes in reverse order.
All credential writers lock the same private, singly linked regular file on
a checked parent. New path components and locks are created relative to that
parent. Preserve the established lock name and byte-range convention for
other processes and older clients.
Select the legacy database only when a regular owner marker and its parent
pass handle-based trust checks and the complete marker fits the read limit.

Preserve a single bounded HTTP operation deadline with the streaming exception,
the endpoint attempt ceiling, and the per-operation replay decision. Keep
credential fields out of previews, redirected requests, and diagnostic URLs.
Publish complete cache entries atomically and validate the body digest on a
platform cache hit. Run maintenance only after the cache policy is available.

The HTTP MCP listener admits only its MCP route, distinguishes exact browser
origins, and returns body and auth refusals promptly. Publish the HTTP envelope
limit in upload discovery. Open local upload files without blocking before
validating their type inside the upload root.

Create authenticated Spacefast pages with explicit private access unless public
access was requested. Save an anonymous creation's exact multipart request,
secret replay principal and idempotency key privately before sending it.
Serialize operations on the same page. Keep the pending request until the
receipt is durably recorded. Consume the claimed-page continuation through the
documented exchange, persist the replacement key, then retry the same space.
