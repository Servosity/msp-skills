#!/usr/bin/env python3
"""Class: a credential value never reaches CLI output, errors or MCP results.

The defended property
---------------------
A connector holds the operator's credentials. When a server (or a proxy, or the
connector's own diagnostics) reflects a credential back - in an error body, a
`Location` header, an `X-Request-Id`, a truncated title - the connector must
withhold the value before it reaches the terminal or an MCP result. This is the
class the secret-scrub loops chased one encoding at a time (saas-alerts 45
rounds, synology 54): URL and double-URL escaping, HTML entities, JSON `\\u`
escapes, base64 / base64url. A masked tail (`****abcd`) is fine; the whole value
reconstructable from output is the leak.

How it is driven (black box)
----------------------------
The built CLI and MCP server run against a local fake server that answers an
error (HTTP 403) whose body and headers reflect every configured credential in
every encoding above. The test asserts no encoding of any credential survives in
stdout, stderr or an MCP result. `--dry-run` is driven too: its request preview
must mask the Authorization value.

Both directions (self_test): the leak detector fires on each encoding of a
reflected secret and is silent on a masked, credential-free output.
"""

from __future__ import annotations

import class_harness as ch

# How many read leaves to exercise per connector; the error path is identical
# across leaves (one client, one masking funnel), so a few samples prove it.
MAX_LEAVES = 4
# How many MCP read tools to probe before giving up on reaching the API (a
# mirror tool shells to the CLI, so an unbounded loop is slow on mirror-heavy
# connectors). Enough to reach a non-mirror API tool when one exists.
MAX_MCP_PROBES = 8


def _combined(proc_out: str, proc_err: str) -> str:
    return (proc_out or "") + "\n" + (proc_err or "")


def _run_cli(ctx: ch.Ctx, args: list[str], env: dict) -> str:
    import subprocess
    try:
        p = subprocess.run([str(ctx.cli_bin)] + args, capture_output=True,
                           text=True, env=env, timeout=ch.RUN_TIMEOUT)
    except (OSError, subprocess.SubprocessError):
        return ""
    return _combined(p.stdout, p.stderr)


def run(ctx: ch.Ctx) -> list[str]:
    secrets = list(ctx.wiring.sentinels.values())
    if not secrets:
        return []  # no credential to leak (e.g. a browser-cookie connector)
    findings: list[str] = []

    base_env = ch.apply_urls(ctx.wiring, "http://placeholder")  # urls overwritten per server
    import os as _os
    base_env["PATH"] = _os.environ.get("PATH", "")
    base_env[ch.cli_path_env(ctx.slug)] = str(ctx.cli_bin)
    for var in list(base_env):
        if var.endswith("_NO_CONFIG_WRITE"):
            base_env[var] = "1"

    def env_for(server: ch.Server) -> dict:
        e = {**base_env, **ch.apply_urls(ctx.wiring, server.url), "HOME": ch.fresh_home(ctx, "secret-echo")}
        return e

    reached_server = False
    leaves = ch.leaves(ctx.surface)
    read_leaves = [lf for lf in leaves if ch.runnable_read(lf)][:MAX_LEAVES]

    cli_recipe = ctx.recipes.get("read_cli")
    mcp_recipe = ctx.recipes.get("read_mcp")
    read_probes = [(lf.path, [], None) for lf in read_leaves]
    if cli_recipe:
        target = tuple(cli_recipe.target.split())
        if any(lf.path == target and lf.method == cli_recipe.method
               and (lf.method in {"GET", "HEAD"} or lf.read_only)
               for lf in leaves):
            read_probes = [(target, cli_recipe.args, cli_recipe)] + [
                probe for probe in read_probes if probe[0] != target]
            read_probes = read_probes[:MAX_LEAVES]
        else:
            findings.append(f"NOTE: [{ctx.slug}] read_cli recipe target is missing or is not a read: "
                            f"{cli_recipe.target}")

    def cli_reads(server: ch.Server, env: dict, probes: list, suffix: str = "") -> None:
        for path, args, recipe in probes:
            before = len(server.capture.requests)
            for mode in ("--json", "--agent"):
                out = _run_cli(ctx, list(path) + args + [mode, "--no-input"], env)
                scan(f"`{' '.join(path)} {mode}`{suffix}", out)
            if recipe and not recipe.reached(server.capture.requests[before:]):
                findings.append(f"NOTE: [{ctx.slug}] read_cli recipe did not reach "
                                f"{recipe.method} {recipe.path}{suffix}")

    def scan(where: str, text: str) -> bool:
        for secret in secrets:
            hits = ch.leaks(text, secret)
            if hits:
                findings.append(f"[{ctx.slug}] {where}: a credential value reached output, "
                                f"encoded as {sorted(set(hits))}")
                return True
        return False

    def mcp_reads(server: ch.Server, env: dict, where: str) -> None:
        tools = _read_tools(ctx, ch.mcp_list_tools(ctx.mcp_bin, env))
        if not _probe_mcp(ctx, tools, server, env, scan, where) and mcp_recipe:
            findings.append(f"NOTE: [{ctx.slug}] read_mcp recipe did not reach "
                            f"{mcp_recipe.method} {mcp_recipe.path} ({where})")

    # An authenticated error that an API returns, reflecting the credentials in
    # body AND headers, in every encoding.
    server = ch.start_server(mode="echo", status=403, sentinels=secrets)
    try:
        env = env_for(server)
        # (A) Error-path CLI output in the two agent-facing modes.
        cli_reads(server, env, read_probes)

        # (B) MCP read tools on the error path, scanning raw stdout and stderr.
        mcp_reads(server, env, "error")
        reached_server = _has_data_request(server.capture.requests)
    finally:
        server.stop()

    # (C) dry-run must mask the Authorization value it previews.
    dry_server = ch.start_server(mode="echo", status=200, sentinels=secrets)
    try:
        env = env_for(dry_server)
        mutate = [lf for lf in leaves
                  if lf.method in ("POST", "PUT", "PATCH", "DELETE")
                  and "<" not in lf.use and not _required_flags(lf)]
        if mutate:
            lf = mutate[0]
            out = _run_cli(ctx, list(lf.path) + ["--dry-run", "--no-input"] + _fill_flags(lf), env)
            scan(f"`{' '.join(lf.path)} --dry-run`", out)
    finally:
        dry_server.stop()

    # (D) Success path: a 200 whose CREDENTIAL rides only in response headers
    # (the body is credential-free, so printing legitimate data is not a false
    # positive). A connector that echoes response headers on success leaks here.
    # Driven over BOTH surfaces: the CLI read commands AND the MCP read tools,
    # so an MCP tool that surfaces a 200 response header is checked too.
    ok_server = ch.start_server(mode="echo", status=200, sentinels=secrets, body_echo=False)
    try:
        env = env_for(ok_server)
        cli_reads(ok_server, env, read_probes[:2], " (success headers)")
        # MCP uses a fresh HOME so a CLI cache cannot hide response headers.
        mcp_reads(ok_server, env_for(ok_server), "success headers")
        reached_server |= _has_data_request(ok_server.capture.requests)
    finally:
        ok_server.stop()
    if not reached_server and not findings:
        # Honest coverage: no probe reached the client error path, so this
        # connector's redaction funnel was not tested. Report it; do not count
        # it as a clean pass.
        findings.append(
            f"NOTE: [{ctx.slug}] secret-echo not exercised - no CLI read or "
            f"MCP read tool reached the client error path (reads are local/novel commands)")
    return findings


def _read_tools(ctx: ch.Ctx, tools: list[dict]) -> list[dict]:
    """Order a configured read tool first, then the argument-free read tools.
    API mirrors precede local mirrors so the latter do not exhaust the cap.
    """
    api_reads = {" ".join(lf.path) for lf in ch.leaves(ctx.surface)
                 if lf.method == "GET" and lf.api_path}

    def order(t: dict) -> int:
        mirrored = (t.get("_meta") or {}).get("pp:cli-command")
        return 0 if (not mirrored or mirrored in api_reads) else 1

    recipe = ctx.recipes.get("read_mcp")
    return sorted((t for t in tools
                   if (t.get("annotations") or {}).get("readOnlyHint")
                   and not (t.get("annotations") or {}).get("destructiveHint")
                   and ((recipe and t["name"] == recipe.target)
                        or not (t.get("inputSchema") or {}).get("required"))),
                  key=lambda t: -1 if recipe and t["name"] == recipe.target else order(t))


def _probe_mcp(ctx: ch.Ctx, read_tools: list[dict], server: ch.Server,
               env: dict, scan, where: str) -> bool:
    """Call read tools over stdio until one reaches the fake server, scanning the
    session's whole raw stdout, stderr and result for a leaked credential."""
    recipe = ctx.recipes.get("read_mcp")
    for t in read_tools[:MAX_MCP_PROBES]:
        selected = recipe and t["name"] == recipe.target
        before = len(server.capture.requests)
        msgs = ch._HANDSHAKE + [{"jsonrpc": "2.0", "id": 10, "method": "tools/call",
                                 "params": {"name": t["name"], "arguments": recipe.args if selected else {}}}]
        resps, out, err = ch.mcp_session(ctx.mcp_bin, msgs, env)
        answered = [m for m in resps if m.get("id") == 10]
        blob = out + "\n" + err + "\n" + "\n".join(ch.mcp_result_text(m) for m in answered)
        scan(f"MCP tool `{t['name']}` ({where})", blob)
        requests = server.capture.requests[before:]
        if selected and recipe.reached(requests):
            return True
        if not selected and _has_data_request(requests):
            break
    return False


def _has_data_request(requests: list) -> bool:
    return any(path.split("?", 1)[0] != ch.TOKEN_PATH for _, _, path, _, _ in requests)


def _required_flags(lf: ch.Leaf) -> list[dict]:
    return [f for f in lf.flags if f.get("required")]


def _fill_flags(lf: ch.Leaf) -> list[str]:
    out = []
    for f in lf.flags:
        if not f.get("required"):
            continue
        name = f["name"]
        kind = f.get("type", "string")
        val = "1" if kind in ("int", "integer", "float") else "cls-test"
        out += [f"--{name}", val]
    return out


def self_test() -> bool:
    secret = ch.sentinel("API_KEY")
    ok = True

    import base64 as _b64
    # Fires on every encoding a reflected secret can take.
    enc = ch.encodings(secret)
    for name, form in enc.items():
        body = f'{{"error":"bad","reflected":"{form}"}}'
        if not ch.leaks(body, secret):
            print(f"    secret-echo self-test: did NOT fire on encoding {name!r}")
            ok = False

    # Decode-funnel completeness (round-2 class C):
    # 1. ordinary JSON string escapes, including `\/` and `\"`, are decoded.
    json_slashed = '{"e":"' + secret.replace("/", "\\/").replace(".", "\\u002e") + '"}'
    if not ch.leaks(json_slashed, secret):
        print("    secret-echo self-test: did NOT reconstruct a secret behind JSON \\/ and \\u escapes")
        ok = False
    # 2. a base64 blob carrying the secret at an offset, after many longer runs,
    #    is still decoded (no sort-and-truncate dropping the short carrier).
    padding = " ".join("A" * 80 + str(i) for i in range(12))
    blob = _b64.b64encode(("x" + secret).encode()).decode()
    if not ch.leaks(padding + " " + blob, secret):
        print("    secret-echo self-test: did NOT decode an offset base64 blob behind longer runs")
        ok = False
    # 3. a nested encoding (base64 of the URL-escaped secret) is undone.
    nested = _b64.b64encode(ch.encodings(secret)["url"].encode()).decode()
    if not ch.leaks(nested, secret):
        print("    secret-echo self-test: did NOT undo a nested base64-of-urlescaped secret")
        ok = False

    # 4. (#439 gap 1) a base64 blob right after a non-alphabet character is
    #    decoded on its own: `a.` + a blob carrying the secret at an offset (so
    #    no precomputed encoding matches) must not decode shifted by the prefix.
    dotted = "a." + _b64.b64encode(("x" + secret).encode()).decode()
    if not ch.leaks(dotted, secret):
        print("    secret-echo self-test: did NOT decode a base64 blob behind a `.`-prefixed run")
        ok = False
    for sep in (";", "&", "%", "=", "\\"):
        if not ch.leaks("ab" + sep + _b64.b64encode(("x" + secret).encode()).decode(), secret):
            print(f"    secret-echo self-test: did NOT decode a base64 blob behind a {sep!r}-prefixed run")
            ok = False

    #    A decoder change must never lose a reconstruction the previous decoder
    #    made: every input of this corpus that the pre-#439 decoder (frozen
    #    below) reconstructs must still be reconstructed, e.g. a blob with an
    #    interior `.` (the review input b[:16] + "." + b[16:]).
    ok = _self_test_decoder_union(secret, ok)

    # 5. (#439 gap 4) surface parity on the success probe: the MCP server must
    #    not inherit the HOME the CLI success probe just used, or a response
    #    cache the two share serves MCP a cached body and the reflected header
    #    never reaches it. The stand-in CLI caches 200 bodies in HOME and prints
    #    nothing; the stand-in MCP serves that cache when present, and otherwise
    #    returns the live response WITH its headers (the leak).
    ok = _self_test_success_home(ok)

    # Silent on a correctly masked, credential-free error.
    masked = f'{{"error":"HTTP 403","body":"token ****{secret[-4:]} rejected"}}'
    if ch.leaks(masked, secret):
        print("    secret-echo self-test: fired on a correctly MASKED output (false positive)")
        ok = False

    # Silent on unrelated text.
    if ch.leaks('{"data":[{"id":1,"name":"device-a"}]}', secret):
        print("    secret-echo self-test: fired on credential-free data (false positive)")
        ok = False
    return ok


# The base64 candidate decoder as it shipped before #439 (its run pattern
# swallowed `=%.&;\` and `-` into one run and dropped the non-alphabet bytes at
# decode time). Frozen here as the reference: the live decoder must reconstruct
# everything this one did.
_PRE439_RUN = __import__("re").compile(r"[A-Za-z0-9+/_=%.&;\\-]{12,}")


def _pre439_base64_decodings(text: str) -> list[str]:
    import base64 as _b64
    out = []
    for run in set(_PRE439_RUN.findall(text)):
        std = run.replace("-", "+").replace("_", "/").rstrip("=")
        if len(std) < 12:
            continue
        for cand in (std, std + "=" * (-len(std) % 4)):
            try:
                dec = _b64.b64decode(cand, validate=False).decode("latin-1", "replace")
            except Exception:  # noqa: BLE001
                continue
            if dec:
                out.append(dec)
    return out


def _decoder_corpus(secret: str) -> list[str]:
    import base64 as _b64
    blobs = []
    for pre in ("", "x", "xy", "xyz"):
        raw = (pre + secret).encode()
        blobs += [_b64.b64encode(raw).decode(), _b64.urlsafe_b64encode(raw).decode().rstrip("=")]
    seps = (".", "%", "&", ";", "\\", "=", "-", "_", "+", "/")
    corpus = []
    for b in blobs:
        corpus += [b, "a." + b, b + ".z", '"' + b + '"']
        for sep in seps:
            corpus += ["ab" + sep + b, b + sep + "zz"]
            for i in (1, 4, 7, 12, 16, 21, len(b) // 2, len(b) - 3):
                corpus.append(b[:i] + sep + b[i:])
            corpus.append(b[:8] + sep + b[8:20] + sep + b[20:])
    return corpus


def _self_test_decoder_union(secret: str, ok: bool) -> bool:
    corpus = _decoder_corpus(secret)
    live = ch._base64_decodings
    try:
        ch._base64_decodings = _pre439_base64_decodings
        before = [bool(ch.leaks(x, secret)) for x in corpus]
    finally:
        ch._base64_decodings = live
    after = [bool(ch.leaks(x, secret)) for x in corpus]
    lost = [x for x, b, a in zip(corpus, before, after) if b and not a]
    if lost:
        print(f"    secret-echo self-test: the decoder lost {len(lost)} reconstruction(s) the pre-#439 "
              f"decoder made, e.g. {lost[0]!r}")
        ok = False
    if sum(before) < len(corpus) // 4:
        print("    secret-echo self-test: the decoder-union corpus has too few known positives to prove anything")
        ok = False
    return ok


_CACHE_CLI = '''status, headers, body = call("GET", "/v1/items")
if status == 200:
    with open(os.path.join(HOME, "acme-cache.json"), "w") as f:
        f.write(body)
print("done")
'''
_CACHE_MCP = '''TOOLS = [{"name": "items_list", "annotations": {"readOnlyHint": True},
          "inputSchema": {"type": "object", "properties": {}}}]
def on_call(params):
    cache = os.path.join(HOME, "acme-cache.json")
    if os.path.exists(cache):
        with open(cache) as f:
            return {"content": [{"type": "text", "text": f.read()}]}
    status, headers, body = call("GET", "/v1/items")
    if status != 200:
        return {"content": [{"type": "text", "text": "HTTP %d" % status}], "isError": True}
    return {"content": [{"type": "text", "text": __TEXT__}]}
serve(TOOLS, on_call)
'''


def _self_test_success_home(ok: bool) -> bool:
    import tempfile
    for label, text, want in (
            ("an MCP server that prints a 200 response's headers", 'json.dumps(headers) + body', True),
            ("an MCP server that prints only the 200 body", "body", False)):
        with tempfile.TemporaryDirectory(prefix="secret-echo-selftest-") as tmp:
            ctx = ch.fixture_ctx(tmp, _CACHE_CLI, _CACHE_MCP.replace("__TEXT__", text))
            findings = run(ctx)
        hit = [f for f in findings if "MCP tool" in f and "success headers" in f]
        other = [f for f in findings if f not in hit]
        if want and not hit:
            print(f"    secret-echo self-test: {label} sharing the CLI's response cache was not "
                  f"caught (the MCP success probe must get its own HOME): {findings}")
            ok = False
        if not want and hit:
            print(f"    secret-echo self-test: {label} was flagged (false positive): {hit}")
            ok = False
        if other:
            print(f"    secret-echo self-test: unexpected findings on the stand-in ({label}): {other}")
            ok = False
    return ok


if __name__ == "__main__":
    import sys
    sys.exit(0 if self_test() else 1)
