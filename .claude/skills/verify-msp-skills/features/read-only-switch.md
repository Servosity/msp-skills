# Read-only switch

An operator who wants an agent to look but not change anything sets
`<PREFIX>_MCP_READ_ONLY=1` in the MCP server's environment. With it set,
`tools/list` must contain only tools annotated `readOnlyHint: true`; every
write tool is gone from the listing the agent sees, or, for a command
annotated `mcp:read-only-unless-flags` (dropsuite's `locate`), stays listed
with its write flags removed and is re-annotated read-only.

## Sub-features

- `ro-drops-writes` lists no tool whose `readOnlyHint` is not `true`.
- `ro-keeps-reads` still lists the read-only tools.

## How to get to it (user POV)

- Every config in `skills/<slug>/mcp-install.md` already sets
  `"<PREFIX>_MCP_READ_ONLY": "1"` (since #751); the user's step is setting it
  to `0` to let the agent write. A config that never set it keeps every tool.
- `<PREFIX>_MCP_READ_ONLY=1 <slug>-mcp` in a shell.

## Driving it with verify.py

Preconditions:

- `verify.py doctor --slug <slug>` names the variable and where the name came from (source, manifest or derived).

- **Default listing.** Run `verify.py run --slug <slug> --features 5`. One
  stdio session lists the tools with no switch: `f5-read-only/tools-default.json`.
- **Switched listing.** A second session with `<PREFIX>_MCP_READ_ONLY=1`:
  `tools-<PREFIX>_MCP_READ_ONLY.json`.
- **Judge.** Any listed tool without `readOnlyHint: true` is FAIL, named in
  the reason; an empty listing is FAIL; otherwise PASS with the count dropped
  (write tools absent from the switched listing), the count re-annotated
  (write tools still listed, now read-only) and the count kept.
- **Proof.** PASS reads `<PREFIX>_MCP_READ_ONLY=1 drops <N> write tool(s) (...); <M> read-only tools remain`,
  with `; <K> listed read-only instead (...)` before the remainder when any tool was re-annotated.

## Gotchas

- A tool with no annotation counts as a write, as the server's own drop does.
- The value must be exactly `1`; `true` does not enable the switch.
- Every connector in the tree reads the switch (below 4.34 the fleet hand-fix
  `mcp-read-only-switch` writes it), so the name comes from source. A build without it
  would use the derived name, list the same tools, and FAIL naming the
  variable and that it was derived.
- The write flags removed from a re-annotated tool are not checked here.
- CI's `class_write_safety` checks that a call is refused under the switch;
  this feature checks what the agent is shown.
