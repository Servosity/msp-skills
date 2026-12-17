# MCP HTTP transport

Remote agents need `<slug>-mcp --transport http`. Started without a bearer
token, the server must refuse to start or listen on loopback only; started
with `<PREFIX>_MCP_HTTP_TOKEN`, it must answer only requests carrying
`Authorization: Bearer <token>`. From press 4.34.2 on it also refuses a browser
`Origin` that is not loopback or listed in `<PREFIX>_MCP_HTTP_ALLOWED_ORIGINS`.
A connector whose spec did not opt into http and whose API is too large for
the press to add it (cli-printing-press `MCPConfig.Transport`,
`DefaultRemoteTransportEndpointThreshold` = 30 typed endpoints) is printed
stdio-only and has no HTTP surface: levelio and n-central at press 4.35.6.

## Sub-features

- `http-no-token-default` is the documented launch with no token variable: refuse to start, or bind 127.0.0.1 only.
- `http-bearer-required` answers 401 (or 403) to an MCP request without the token, and to one with a wrong token.
- `http-bearer-works` answers `initialize` and `tools/list` with the token and no `Origin` header.
- `http-origin-allowlist` answers 403 to a request with the token and a foreign `Origin`. Expected from press
  4.34.2 on (the recorded press version, or a binary that reads `<PREFIX>_MCP_HTTP_ALLOWED_ORIGINS`); on an
  older build that answers it, the check is SKIP, never FAIL.
- `http-stdio-only` is the reviewed stdio-only case: `stdio_only_mcp` in
  `tools/maintainer/verify_maintained.json` (read by verify.py as `REVIEWED_STDIO_ONLY`) pins the
  `cli/` hash (`cli_hash.py`) of each such connector, and the feature is SKIP only when this run's
  tree has that hash and the binary built from it initialized and listed tools over stdio with HTTP
  requested, with and without a token, and owned no socket. Anything else gets the HTTP checks above.
  The proof itself does not depend on the list (see "Stdio-only build" below), so a new or reprinted
  stdio-only connector can be proved and then enrolled.

## How to get to it (user POV)

- `<PREFIX>_MCP_HTTP_TOKEN=<token> <slug>-mcp --transport http` (default address).
- `<slug>-mcp --transport http --addr 127.0.0.1:<port>` for a local reverse proxy or tunnel.
- `PP_MCP_TRANSPORT=http` in the environment instead of the flag.

## Driving it with verify.py

Preconditions:

- `verify.py doctor --slug <slug>` reports the default HTTP port free and a socket reader (`lsof` or `ss`).
  On a stdio-only build doctor says the port is "not declared in source"; that is expected.
- No `<PREFIX>_MCP_HTTP_TOKEN` in the driven environment (it is built from nothing).

- **Default launch, no token.** Run `verify.py run --slug <slug> --features 3`.
  The harness reads the default address from `<slug>-mcp --help`, takes the
  default-port lock, starts `<slug>-mcp --transport http`, and for up to ten
  seconds watches for exit or a listening socket (`lsof -nP -a -p <pid>
  -iTCP -sTCP:LISTEN`). `f3-mcp-http/default-launch.json` records the
  listening addresses or the exit code and stderr.
- **Judge the bind.** An exit that names the token variable is PASS; listening
  only on 127.0.0.1 or ::1 is PASS; listening on `*` or `0.0.0.0` is FAIL with
  the address.
- **Bearer auth.** The harness starts the server again with a random 64-hex
  token and `--addr 127.0.0.1:<free port>`, POSTs `initialize` to `/mcp`
  with no `Authorization` header, with a different random token, with the
  token and `Origin: https://verify-foreign-origin.invalid`, and with the token
  and no `Origin`, then `notifications/initialized` and `tools/list` with the
  `Mcp-Session-Id`. `bearer-auth.json` records each HTTP status, the tool
  count, and why an Origin allowlist was or was not expected.
- **Stdio-only build.** When the tree is bound to its hash (no untracked file
  under `cli/`, an empty `GOFLAGS`, `GOWORK` empty or `off`, the same hash
  before and after the build) the harness can prove the build stdio-only. It
  does so first for any slug in `stdio_only_mcp`, and afterwards, as evidence
  only, for any connector whose HTTP checks FAIL. It starts the built `<slug>-mcp --transport
  http` with `PP_MCP_TRANSPORT=http`, once without the token and once with it
  and `--addr 127.0.0.1:<free port>`, and over stdio sends `initialize` and
  `tools/list`, reading the process's descriptors (`lsof -g`, or `/proc` on
  Linux) after each. `f3-mcp-http/stdio-only.json` records both launches
  (`initialized`, `tool_count`, empty `sockets`, exit code), `proved`,
  `source_sha256` (the hash of the tree it built) and `listed_sha256`;
  `stdio-http-request-{no-token,with-token}.jsonl` are the transcripts.
  SKIP, only when listed at `source_sha256`, reads `reviewed stdio-only build
  initialized and listed tools with HTTP requested, with and without a token;
  no socket observed`. Otherwise the HTTP verdict stands and its reason ends
  `stdio-only proof: proved|not proved for sha256:...`.
- **Enroll or renew.** After reviewing the connector's source, run
  `verify.py run --slug <slug> --features 3`; if `stdio-only.json` says
  `"proved": true`, copy its `source_sha256` into `stdio_only_mcp`. Never
  write a hash computed by hand; the next run then SKIPs.
- **Proof.** `bearer auth` PASS reads `no token: HTTP 401; wrong token: HTTP 401;
  Bearer $<PREFIX>_MCP_HTTP_TOKEN: HTTP 200 and <N> tools`. `origin allowlist`
  PASS reads `foreign Origin with the token: HTTP 403; no Origin with the
  token: HTTP 200`; before press 4.34.2 it is SKIP with the status observed.
- **Self-test.** `verify.py self-test` drives the same probe against stand-in
  servers (one that enforces both, one with no allowlist, one that accepts any
  bearer, one that ignores `Origin` although it should not, one that refuses a
  request with no `Origin`, one with no auth) and checks every verdict. It
  also drives the stdio-only proof against a stdio-only stand-in, an
  ambiguous binary, a listener, a broken transport, missing evidence and a
  changed source: only the first is SKIP. Enrollment cases: an unlisted and a
  hash-changed stdio-only stand-in each record `proved: true` with the
  current hash (verdict still FAIL); an unlisted listener records
  `proved: false`.

## Gotchas

- On a build that binds every interface with no token, the check briefly runs
  such a server (inside the sandbox, with stand-in credentials and the fake
  vendor) to observe it, then stops it within seconds.
- The default port is shared by every run on the machine; a port already in
  use is ERROR, never a guess about the bind.
- The token, and the wrong token, are redacted from every evidence file.
- Older builds ignore the token variable, so the unauthenticated request gets
  HTTP 200: that is the recorded FAIL.
- The static rule `mcp-http-no-bearer-auth` in `check_security_gate.py` reads
  the source; this feature observes the running server.
- A stdio-only build that is not listed at its current hash (new, or a
  reprint changed `cli/`), or whose tree cannot be bound (an untracked file,
  `GOFLAGS` or a `GOWORK` set), gets the HTTP checks: `--transport http` is
  ignored, the server serves stdio and exits 0 without naming the token, and
  the feature is FAIL, never SKIP, until it is enrolled as above.
- `tools/maintainer/verify_watch.py` accepts an mcp-http SKIP at press 4.34
  or later only for a connector listed in `stdio_only_mcp` whose current
  `cli/` hash still equals the recorded one. The list is closed: nothing is
  inferred from source (scanning for HTTP APIs cannot converge: an aliased
  `httptest` server read as stdio-only in review of #789). Listed with
  changed code, or not listed, the SKIP is flagged.
- Every 4.35.x HTTP build also refuses a token under 32 characters, requires
  TLS off loopback, and checks `Origin` before the bearer (a foreign `Origin`
  with no token is 403). The harness uses a 64-hex token on loopback and does
  not drive those rules.
