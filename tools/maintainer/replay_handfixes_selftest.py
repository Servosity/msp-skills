#!/usr/bin/env python3
"""Self-test for replay_handfixes.py (python3 tools/maintainer/replay_handfixes.py --self-test).

Builds a throwaway git repository: a connector as it stood before a reprint is
committed (HEAD), then a press 4.34.0-shaped print replaces its generated files
in the working tree, the way onboard.py vendors one. Every recipe, the
retirement path, keep_manual, delegated ids, the dependency floors and every
fail-closed path are driven both ways. The ledger proof is the REAL
check_handfixes.py (subprocess, as in a run); go build, go vet, go test and the
gates are recorded by a stand-in, because fixtures cannot be compiled. No
network, no Go toolchain needed.
"""

from __future__ import annotations

import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent

REGISTRY = {
    "handfixes": {
        "fx-retired": {"verdict": "retire", "retire_at": "4.34.0", "reason": "the press generates it",
                       "native_asserts": [{"file": "cli/internal/mcp/cobratree/shellout.go",
                                           "contains": "nativeGate(", "code_only": True}],
                       "gates": [{"kind": "check", "argv": ["check_fixture.py", "--slug", "{slug}"]}]},
        "fx-manual": {"verdict": "retire", "retire_at": "4.34.0", "reason": "r",
                      "native_asserts": [{"file": "cli/internal/mcp/cobratree/shellout.go", "contains": "manualGate("}],
                      "keep_manual": {"acme": "this connector's own part"}},
        "fx-delegated": {"verdict": "delegated", "tool": "tools/maintainer/apply_secret_funnel.py"},
        "token-request-stays-on-origin": {"verdict": "replay", "recipe": "token-host-compare"},
        "dry-run-never-mints": {"verdict": "replay", "recipe": "auth-dry-run",
                                "gates": [{"kind": "class", "class": "write-safety"}]},
        "doctor-verdict-tracks-reality": {"verdict": "replay", "recipe": "doctor-verdict"},
        "no-create-alias-on-destructive-commands": {"verdict": "replay", "recipe": "create-alias-removal"},
        "derive-lock-tests-deterministic": {"verdict": "replay", "recipe": "derive-lock-canonical"},
        "no-config-write-switch": {"verdict": "replay", "recipe": "no-config-write"},
        "install-credentials-declared-on-every-channel": {"verdict": "replay", "recipe": "manifest-env-union"},
    },
    "floors": [
        {"module": "golang.org/x/text", "min": "v0.42.0", "applies_from": "4.34.0", "reason": "r"},
        {"module": "github.com/klauspost/compress", "min": "v1.18.7", "applies_from": "4.34.0", "reason": "r"},
    ],
}


def run(m) -> int:  # m: the replay_handfixes module
    ok = True

    def expect(cond: bool, msg: str) -> None:
        nonlocal ok
        print(f"  {'ok  ' if cond else 'FAIL'} {msg}")
        ok = ok and cond

    # ---- pure helpers ------------------------------------------------------
    src = ('package x\n\nimport (\n\t"fmt"\n\t"net/url"\n\t"strings"\n)\n\n'
           '// Doc for A.\nfunc A() string { return fmt.Sprint("{") }\n\n'
           'var m = map[string]bool{\n\t"a": true,\n}\n\n'
           'const C = "x(y"\n\n'
           'func (c *T) M(s string) {\n\t_ = strings.TrimSpace(s)\n}\n\n'
           'var (\n\tg1 = 1\n)\n')
    decls = {d["name"]: d for d in m.go_decls(src)}
    expect(set(decls) == {"A", "m", "C", "T.M", None}, f"go_decls names funcs, methods, vars and consts ({sorted(map(str, decls))})")
    expect(src[decls["A"]["start"]:].startswith("// Doc for A."), "go_decls includes the doc comment above a declaration")
    pruned = m.prune_unused_imports(src[:decls["A"]["start"]] + src[decls["A"]["end"]:], "x.go")
    expect('"fmt"' not in pruned and '"strings"' in pruned and '"net/url"' not in pruned,
           "prune_unused_imports drops only imports no code uses")
    expect('"net/netip"' in m.add_import(src, "net/netip") and m.add_import(src, "fmt") == src,
           "add_import adds a missing import once")
    expect(m.semver("v0.14.0") < m.semver("v0.42.0") < m.semver("v1.0.0") and m.semver("v1.2.3-rc1") < m.semver("v1.2.3"),
           "semver orders versions, a pre-release below its release")
    order = ["v1.0.0-alpha", "v1.0.0-alpha.1", "v1.0.0-alpha.beta", "v1.0.0-beta", "v1.0.0-beta.2",
             "v1.0.0-beta.11", "v1.0.0-rc.1", "v1.0.0", "v0.43.0-rc.9"]
    expect(sorted(order[:-1], key=m.semver) == order[:-1] and m.semver("v0.43.0-rc.9") < m.semver("v0.43.0-rc.10"),
           "semver orders pre-release identifiers numerically and by SemVer precedence (rc.9 < rc.10)")
    expect(m.effective_version('{"Version": "v0.42.0", "Replace": {"Path": "golang.org/x/text", "Version": "v0.14.0"}}',
                               "golang.org/x/text") == ("v0.14.0", True)
           and m.effective_version('{"Version": "v0.42.0"}', "golang.org/x/text") == ("v0.42.0", False),
           "a replace directive's version is the one a floor is checked against")
    try:
        m.effective_version('{"Version": "v0.42.0", "Replace": {"Path": "../text"}}', "golang.org/x/text")
        expect(False, "a module replaced by a local directory cannot be verified and is refused")
    except m.GoListError:
        expect(True, "a module replaced by a local directory cannot be verified and is refused")

    # The derive-lock pin ignores the copyright line: the press stamps whoever
    # printed the file there (a print carries its printer's owner line, main the
    # project's), so the same generated body must hash the same under any owner.
    dd = getattr(m, "derive_digest", None)
    body = 'package learn\n\nimport "acme-pp-cli/internal/store"\n'
    expect(dd is not None
           and dd("// Copyright 2026 dstevens and contributors. Licensed under Apache-2.0.\n" + body, "acme-pp-cli")
           == dd("// Copyright 2026 Servosity Inc. and msp-skills contributors.\n" + body, "acme-pp-cli")
           == dd(body, "acme-pp-cli") == dd(body.replace("acme-pp-cli", "other-pp-cli"), "other-pp-cli")
           and dd(body + "// drift\n", "acme-pp-cli") != dd(body, "acme-pp-cli"),
           "derive_digest drops the copyright line and the module path, and still sees a body change")

    # Every Go command the tool starts, directly or through a gate script, runs
    # with workspace mode off: in workspace mode even a read-only go list may
    # write go.work.sum at the workspace root, outside the connector.
    expect(m.go_env().get("GOWORK") == "off" and m.go_env(writable=True).get("GOWORK") == "off"
           and m.gate_env().get("GOWORK") == "off",
           "Go runs with GOWORK=off, here and in every gate script, so no workspace file outside the connector is written")

    # ---- fixture repository ------------------------------------------------
    with tempfile.TemporaryDirectory(prefix="replay-handfixes-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(REGISTRY), encoding="utf-8")
        git = lambda *a: subprocess.run(["git", "-C", str(root), *a], capture_output=True, text=True)  # noqa: E731
        git("init", "-q", "-b", "main")
        git("config", "user.email", "t@example.test")
        git("config", "user.name", "t")
        skill = root / "skills" / "acme"
        before(skill, m)
        git("add", "-A")
        git("commit", "-q", "-m", "pre-reprint")
        reprint(skill, m)

        # A stand-in prover: the REAL ledger check, the rest recorded.
        asked: list[dict] = []

        def prove(r, slug, full, p, pkgs):
            asked.append({"full": full, "gates": [h for h, _ in p.gates], "tests": dict(p.tests), "pkgs": pkgs,
                          "floors": list(p.floor_raises)})
            return m.run_proofs(r, slug, False, p, pkgs)

        floors = {"golang.org/x/text": "v0.14.0"}
        raised: list[tuple[str, str]] = []
        real = (m.resolved_version, m.raise_floor)

        def fake_resolved(cli, module):
            return floors.get(module), False

        def fake_raise(cli, module, want):
            raised.append((module, want))
            floors[module] = want
            return want

        m.resolved_version, m.raise_floor = fake_resolved, fake_raise
        sink: list[str] = []
        say = sink.append
        try:
            listed = m.plan_connector(root, "acme", "HEAD", REGISTRY)
            outs = sorted({f"skills/acme/{r}" for r in listed.texts
                           if listed.texts[r] != (listed.orig.get(r) if (skill / r).exists() else None)})
            expect("skills/acme/handfixes.json" in outs and "skills/acme/cli/internal/cli/doctor_verdict.go" in outs,
                   "the plan names the ledger and the restored files (what --list-outputs prints)")

            rc = m.run_slug(root, "acme", check=True, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and any("would change" in s for s in sink)
                   and any("would raise golang.org/x/text v0.14.0 -> v0.42.0" in s for s in sink),
                   "--check on a fresh print reports the replay and the floor, changes nothing, and fails")
            expect(not (skill / "cli/internal/cli/doctor_verdict.go").exists(), "--check wrote nothing")

            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and any("applied and proven" in s for s in sink),
                   "apply on a fresh print re-applies every replay id and passes the real ledger check: "
                   + " | ".join(s for s in sink if "NEEDS" in s or "PROOF" in s or "FAIL" in s)[:600])
            led = json.loads((skill / "handfixes.json").read_text())
            ids = [e["id"] for e in led["handfixes"]]
            expect("fx-retired" not in ids and any(r.get("id") == "fx-retired" for r in led.get("retired", [])),
                   "a retired id leaves the ledger and is kept as a retired record with the registry's reason")
            expect("fx-manual" in ids and "fx-delegated" in ids, "keep_manual and delegated entries are left alone")
            expect(not (skill / "cli/internal/mcp/cobratree/handfix_gate_test.go").exists(),
                   "a retired entry's own hand-written file, carried in by the reprint, is removed")
            last = asked[-1] if asked else {"full": False, "gates": [], "tests": {}}
            expect(bool(last["full"]) and "fx-retired" in last["gates"] and "dry-run-never-mints" in last["gates"],
                   "an apply runs the retired and replayed ids' gates")
            expect("internal/cli" in last["tests"] and "TestAuthLoginDryRunSendsNothing" in last["tests"]["internal/cli"],
                   "an apply runs the tests of every file it restored")
            expect(raised == [("golang.org/x/text", "v0.42.0")], "the x/text floor is raised; compress is not in the graph")
            cli = skill / "cli"
            oauth = (cli / "internal/cliutil/oauth_token.go").read_text()
            expect("if !oauthTokenSameHost(target.Hostname(), origin.Hostname()) {" in oauth
                   and "func oauthTokenSameHost(a, b string) bool {" in oauth and '"net/netip"' in oauth,
                   "token-host-compare: the compare, the helper and its import")
            auth = (cli / "internal/cli/auth.go").read_text()
            expect(all(x in auth for x in ("(dry run - no request sent, nothing saved)", "(dry run - nothing saved)",
                                           "(dry run - nothing changed)", "if config.NoConfigWrite() {")),
                   "auth-dry-run and no-config-write: every command wired")
            t = (cli / "internal/cli/auth_dry_run_test.go").read_text()
            expect('run("stub-dry-run-token\\n", "auth", "set-token", "--dry-run")' in t,
                   "a restored set-token test is moved to stdin when the print reads the token from stdin")
            doc = (cli / "internal/cli/doctor.go").read_text()
            expect('doctorProbeCredentials(cmd.Context(), c, cmd.Root(), "acme-cli", report)' in doc
                   and "+ doctorBaseURLEnv +" in doc and "nothing was probed" in doc,
                   "doctor-verdict: probe, absent credential and base-URL variable wired")
            helper = (cli / "internal/cli/doctor_verdict.go").read_text()
            expect("func doctorIsInfoKey(" not in helper and '"sort"' not in helper and "func doctorProbeCredentials(" in helper,
                   "the restored helper drops a declaration the print now generates, and its now-unused import")
            expect("func doctorBaseURLIsShippedPlaceholder(" in helper and "doctorBaseURLIsShippedPlaceholder(cfg.BaseURL)" in doc,
                   "a hand-fix stronger than the press's copy is kept under its own name and still called")
            de = next(e for e in led["handfixes"] if e["id"] == "doctor-verdict-tracks-reality")
            expect(any(a.get("file") == "cli/internal/cli/doctor.go" and a.get("contains") == "func doctorBaseURLIsPlaceholder("
                       for a in de["asserts"]), "the assert on the dropped declaration now pins the generated file")
            dr = next(e for e in led["handfixes"] if e["id"] == "dry-run-never-mints")
            expect(not any("needsClientCredentialsMint" in (a.get("contains") or "") for a in dr["asserts"]),
                   "an assert the print makes obsolete is dropped with its reason")
            expect(any(a.get("contains") == "(dry run - nothing changed)" and a.get("code_only") is True
                       and a.get("file") == "cli/internal/cli/auth.go" for a in dr["asserts"]),
                   "an edit the replay made that the entry did not pin (logout) is pinned in the ledger")
            th = next(e for e in led["handfixes"] if e["id"] == "token-request-stays-on-origin")
            expect(any(a.get("contains") == "if !oauthTokenSameHost(target.Hostname(), origin.Hostname()) {"
                       for a in th["asserts"]), "the replayed call site is pinned in the ledger")
            expect('[]string{"create"}' not in (cli / "internal/cli/things_item_purge_purge.go").read_text(),
                   "create-alias-removal: the destructive command loses its alias, found by Use and Short after a rename")
            ca = next(e for e in led["handfixes"] if e["id"] == "no-create-alias-on-destructive-commands")
            expect(any(a.get("file") == "cli/internal/cli/things_item_purge_purge.go" and "not_contains" in a
                       for a in ca["asserts"]) and not any(a.get("file") == "cli/internal/cli/purge.go" for a in ca["asserts"]),
                   "its assert moves to the renamed file")
            expect('{"things", "item-purge", "purge"}' in (cli / "internal/cli/create_alias_destructive_test.go").read_text(),
                   "the restored test follows the command to its new path, read from the code (Use and AddCommand)")
            expect((cli / "internal/learn/derive_test.go").read_text() == m.render("derive_test.go.tmpl", MODULE="acme-pp-cli"),
                   "derive-lock-canonical: the known generated test is replaced by the canonical one")
            cfg = (cli / "internal/config/config.go").read_text()
            expect("func NoConfigWrite() bool {" in cfg and "return c.saveCredentialMaterial()" in cfg
                   and "\treturn c.saveCredentialsThenConfig()\n}\n\nfunc (c *Config) ClearTokens" not in cfg,
                   "no-config-write: the switch, and SaveTokens routed through it")
            expect((skill / "guide.md").read_text() == PRESS_GUIDE + NCW_SECTION + GUIDE_TAIL,
                   "no-config-write: guide.md gets its pre-reprint section back, before the heading that followed "
                   "it (a # line inside a code fence is not a heading), and keeps the reprint's own text")
            nc = next(e for e in led["handfixes"] if e["id"] == "no-config-write-switch")
            expect(any(a.get("file") == "guide.md" and a.get("contains") == "### Keeping credentials off disk (optional)"
                       for a in nc["asserts"]), "the restored guide section's heading is pinned in the ledger")
            man = json.loads((skill / "manifest.json").read_text())
            expect(set(man["server"]["mcp_config"]["env"]) == {"ACME_CLIENT_ID", "ACME_CLIENT_SECRET", "ACME_BASE_URL",
                                                               "ACME_NO_CONFIG_WRITE"}
                   and "acme_base_url" in man["user_config"],
                   "manifest-env-union: every pre-reprint env key and its prompt is declared again")

            snap = {p: p.read_bytes() for p in skill.rglob("*") if p.is_file()}
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and snap == {p: p.read_bytes() for p in skill.rglob("*") if p.is_file()}
                   and any("already applied" in s for s in sink), "a re-apply is a no-op that proves again")
            sink.clear()
            expect(m.run_slug(root, "acme", check=True, out=say, prove=prove, registry=REGISTRY) == 0,
                   "--check on the replayed tree passes")

            # The ledger check is real: removing a replayed marker fails the proof.
            (cli / "internal/cliutil/oauth_token.go").write_text(oauth.replace("oauthTokenSameHost(target", "strings.EqualFold(target"))
            sink.clear()
            rc = m.run_slug(root, "acme", check=True, out=say, prove=lambda *a: m.run_proofs(a[0], a[1], False, a[3], a[4]),
                            registry=REGISTRY)
            expect(rc == 1, "a replayed marker removed by hand is found again (would re-apply)")
            (cli / "internal/cliutil/oauth_token.go").write_text(oauth)
            native = cli / "internal/mcp/cobratree/shellout.go"
            native_text = native.read_text()
            native.write_text(native_text.replace("nativeGate(", "otherGate("))
            sink.clear()
            rc = m.run_slug(root, "acme", check=True, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and any("PROOF FAILED" in s and "'fx-retired (retired, native)' REGRESSED" in s for s in sink),
                   "a retirement whose native shape is gone fails the proof (a retirement is never a silent drop)")
            native.write_text(native_text)

            # Fail closed: each site the recipes cannot anchor is named.
            git("stash", "-q", "--include-untracked")
            reprint(skill, m, break_sites=True)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            named = " ".join(s for s in sink if "NEEDS HAND WIRING" in s)
            expect(rc == 1, "a print the recipes cannot anchor fails")
            for site in ("[dry-run:newAuthLoginCmd]", "[token-host]", "[derive-test]", "[doctor-variant]",
                         "[ncw-save]", "[ncw-guide]", "[restore:cli/internal/cli/never_test.go]"):
                expect(site in named, f"fail-closed: {site} is named")
            git("checkout", "-q", "--", ".")
            git("clean", "-fdq")
            git("stash", "pop", "-q")

            # A file the reprint carries is kept as printed, never replaced by its
            # pre-reprint copy, which may lack a fix the reprint carries (servosity
            # doctor_verdict.go, cipp auth_login.go on press 4.34.0). A file the
            # reprint lacks is still restored.
            git("stash", "-q", "--include-untracked")
            verdict, login = cli / "internal/cli/doctor_verdict.go", cli / "internal/cli/auth_login.go"
            ncw_test = "cli/internal/config/config_noconfigwrite_test.go"
            head_ncw = git("show", f"HEAD:skills/acme/{ncw_test}").stdout

            def fresh(helper: str) -> None:
                git("checkout", "-q", "--", ".")
                git("clean", "-fdq")
                reprint(skill, m)
                w(verdict, helper)
                w(login, CARRIED_LOGIN)

            fresh(CARRIED_HELPER)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and verdict.read_text() == CARRIED_HELPER and login.read_text() == CARRIED_LOGIN,
                   "a carried file that holds its asserts is kept byte for byte, its fix intact: "
                   + " | ".join(s for s in sink if "NEEDS" in s or "FAIL" in s)[:400])
            expect((skill / ncw_test).read_text() == head_ncw,
                   "in the same run, a hand-written file the reprint lacks is still restored from the pre-reprint revision")

            fresh(CARRIED_HELPER_RENAMED)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and verdict.read_text() == CARRIED_HELPER_RENAMED
                   and any("[assert:doctor-verdict-tracks-reality]" in s and "doctor_verdict.go" in s for s in sink),
                   "a carried file that lacks an entry's needle is named for a person (exit 1) and left as printed")

            # Every whole-file copy re-checks the vendored tree itself: a presence
            # check that misjudges a carried file still cannot overwrite it.
            fresh(CARRIED_HELPER)
            real_exists = m.Plan.exists
            m.Plan.exists = lambda self, rel: False if rel == "cli/internal/cli/doctor_verdict.go" else real_exists(self, rel)
            sink.clear()
            try:
                rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            finally:
                m.Plan.exists = real_exists
            expect(rc == 1 and verdict.read_text() == CARRIED_HELPER
                   and any("the reprint carries its own copy" in s and "doctor_verdict.go" in s for s in sink),
                   "a restore that misjudges a carried file as missing fails closed, naming it, and never overwrites it")
            git("checkout", "-q", "--", ".")
            git("clean", "-fdq")
            git("stash", "pop", "-q")

            # A reprint whose guide.md carries its own, different copy of the
            # section is named for a person and left as printed.
            git("stash", "-q", "--include-untracked")
            reprint(skill, m)
            own = PRESS_GUIDE + "### Keeping credentials off disk (optional)\n\nThe press's own words.\n\n" + GUIDE_TAIL
            w(skill / "guide.md", own)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and (skill / "guide.md").read_text() == own
                   and any("[ncw-guide]" in s and "carries its own" in s for s in sink),
                   "a reprinted guide.md with its own copy of the section is named, never overwritten")
            git("checkout", "-q", "--", ".")
            git("clean", "-fdq")
            git("stash", "pop", "-q")

            # Doctor on a templated base URL (press 4.34.x, EndpointTemplateVars):
            # the generated check reads the RESOLVED base, so the shipped
            # placeholder is the template with every variable at the default
            # config.Load fills in (no braces left, a real-looking host).
            git("stash", "-q", "--include-untracked")
            reprint(skill, m, templated=True)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and any("applied and proven" in s for s in sink),
                   "doctor-verdict on a templated base URL applies and proves: "
                   + " | ".join(s for s in sink if "NEEDS" in s or "PROOF" in s or "FAIL" in s)[:600])
            doc = (cli / "internal/cli/doctor.go").read_text()
            helper = (cli / "internal/cli/doctor_verdict.go").read_text()
            expect("if doctorBaseURLIsPlaceholder(doctorBase) || doctorBaseURLIsShippedPlaceholder(doctorBase) || "
                   "doctorBaseURLIsShippedTemplate(doctorBase) {" in doc and "+ doctorBaseURLEnv +" in doc,
                   "templated doctor: refuses the shipped template and names the base-URL variable")
            expect('const doctorShippedTemplateBaseURL = "https://{tenant}.acme.test/api"' in helper
                   and '"tenant": "your-tenant",' in helper and "func doctorBaseURLIsShippedTemplate(base string) bool {" in helper
                   and '"acme-pp-cli/internal/client"' in helper and '"strings"' in helper,
                   "templated doctor: the helper carries this print's base URL and template defaults, read from config.go")
            led = json.loads((skill / "handfixes.json").read_text())
            de = next(e for e in led["handfixes"] if e["id"] == "doctor-verdict-tracks-reality")
            expect(not any(a.get("contains") == "doctorBaseURLIsPlaceholder(cfg.BaseURL)" for a in de["asserts"])
                   and any(a.get("contains") == "doctorBaseURLIsShippedTemplate(doctorBase)" for a in de["asserts"])
                   and any(a.get("contains") == "func doctorBaseURLIsShippedTemplate(base string) bool {" for a in de["asserts"]),
                   "templated doctor: the cfg.BaseURL needle is dropped as obsolete and the templated wiring is pinned")
            snap = {p: p.read_bytes() for p in skill.rglob("*") if p.is_file()}
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and snap == {p: p.read_bytes() for p in skill.rglob("*") if p.is_file()},
                   "templated doctor: a re-apply is a no-op that proves again")
            git("checkout", "-q", "--", ".")
            git("clean", "-fdq")
            reprint(skill, m, templated=True, break_template=True)
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and any("[doctor-template]" in s for s in sink),
                   "templated doctor: a config.go whose shipped base URL cannot be read is named, not guessed")

            # Every way config.Load can give a template variable its value must
            # be read positively; a shape the recipe does not know is never
            # taken for "no default" (the URL would be dialled unguarded).
            def templated_run(shape: str) -> tuple[int, str, list]:
                git("checkout", "-q", "--", ".")
                git("clean", "-fdq")
                reprint(skill, m, templated=True, default_shape=shape)
                sink.clear()
                code = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
                led = json.loads((skill / "handfixes.json").read_text())
                de = next(e for e in led["handfixes"] if e["id"] == "doctor-verdict-tracks-reality")
                return code, (cli / "internal/cli/doctor_verdict.go").read_text() if (cli / "internal/cli/doctor_verdict.go").exists() else "", de["asserts"]

            rc, helper, asserts = templated_run("else")
            expect(rc == 0 and '"tenant": "your-tenant",' in helper
                   and "doctorBaseURLIsShippedTemplate(doctorBase)" in (cli / "internal/cli/doctor.go").read_text(),
                   "templated doctor: the older `} else {` fallback default is read and guarded")
            for shape in ("computed", "loop"):
                rc, helper, asserts = templated_run(shape)
                expect(rc == 1 and any("[doctor-template]" in s for s in sink)
                       and "doctorBaseURLIsShippedTemplate" not in (cli / "internal/cli/doctor.go").read_text()
                       and any(a.get("contains") == "doctorBaseURLIsPlaceholder(cfg.BaseURL)" for a in asserts),
                       f"templated doctor: a default config.go writes in a shape the recipe cannot read ({shape}) is named "
                       f"and the cfg.BaseURL needle is kept, never read as no default")
            rc, helper, asserts = templated_run("verify")
            expect(rc == 0 and "doctorBaseURLIsShippedTemplate" not in helper
                   and "doctorBaseURLIsShippedPlaceholder(doctorBase)" in (cli / "internal/cli/doctor.go").read_text(),
                   "templated doctor: a variable only the press verifier fills is read as no default (braces stay, the press refuses them)")
            git("checkout", "-q", "--", ".")
            git("clean", "-fdq")
            git("stash", "pop", "-q")

            # Below the retire version (main today): nothing retires, a replay
            # id whose hand-fix is present is already applied, floors only note.
            git("stash", "-q", "--include-untracked")
            floors.update({"golang.org/x/text": "v0.39.0"})
            raised.clear()
            sink.clear()
            rc = m.run_slug(root, "acme", check=True, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 0 and any("already applied" in s for s in sink) and not raised,
                   "on a pre-4.34.0 connector --check reports already applied: " + " | ".join(sink)[:400])
            expect(any("below the v0.42.0 floor" in s for s in sink), "a pre-4.34.0 connector below a floor gets a note only")
            git("stash", "pop", "-q")

            # Containment: a ledger path that leaves the connector is never read or written.
            other = root / "skills" / "other" / "README.md"
            w(other, '\tAliases: []string{"create"},\n')
            led2 = json.loads((skill / "handfixes.json").read_text())
            for e in led2["handfixes"]:
                if e["id"] == "no-create-alias-on-destructive-commands":
                    e["asserts"].append({"file": "cli/../../other/README.md", "not_contains": '[]string{"create"}'})
            saved_ledger = (skill / "handfixes.json").read_text()
            (skill / "handfixes.json").write_text(json.dumps(led2, indent=1) + "\n")
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and other.read_text() == '\tAliases: []string{"create"},\n'
                   and any("[path]" in s for s in sink), "a ledger path outside the connector is refused and never written")
            (skill / "handfixes.json").write_text(saved_ledger)
            expect(m.run_slug(root, "../acme", check=True, out=say, prove=prove, registry=REGISTRY) == 1,
                   "a slug that is not a plain name is refused")

            # Containment covers subprocess writes too: go get and go mod tidy
            # write cli/go.mod and cli/go.sum, so a symlinked one is refused
            # before any Go command runs, and planning does not crash on it.
            outside = root / "skills" / "other" / "go.sum"
            w(outside, "outside\n")
            gosum = skill / "cli" / "go.sum"
            had = gosum.read_text() if gosum.exists() else None
            if gosum.exists():
                gosum.unlink()
            gosum.symlink_to(Path("..") / ".." / "other" / "go.sum")
            floors["golang.org/x/text"] = "v0.14.0"
            raised.clear()
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and not raised and outside.read_text() == "outside\n" and any("[path]" in s for s in sink),
                   "a symlinked cli/go.sum is refused before go get or go mod tidy could write through it")
            gosum.unlink()
            if had is not None:
                gosum.write_text(had)
            gomod = skill / "cli" / "go.mod"
            real_mod = gomod.read_text()
            gomod.unlink()
            w(root / "skills" / "other" / "go.mod", "module other\n")
            gomod.symlink_to(Path("..") / ".." / "other" / "go.mod")
            sink.clear()
            try:
                rc = m.run_slug(root, "acme", check=True, out=say, prove=prove, registry=REGISTRY)
                expect(rc == 1 and any("[path]" in s for s in sink), "a symlinked cli/go.mod is named, not followed")
            except AttributeError as e:
                expect(False, f"a symlinked cli/go.mod is named, not followed (crashed: {e})")
            gomod.unlink()
            gomod.write_text(real_mod)
            floors["golang.org/x/text"] = "v0.42.0"

            # Floors: a replace directive below the floor is named, never trusted.
            saved = m.resolved_version
            m.resolved_version = lambda cli, module: ("v0.14.0", True) if module == "golang.org/x/text" else (None, False)
            floors["golang.org/x/text"] = "v0.14.0"
            p = m.plan_connector(root, "acme", "HEAD", REGISTRY)
            expect(any(site == "floor:golang.org/x/text" and "replace" in msg for site, msg in p.needs_hand)
                   and not p.floor_raises, "a module a replace directive pins below the floor is named, not raised")
            m.resolved_version = saved

            # Floors: met, retired, pinned higher at base, and a raise that fails.
            floors["golang.org/x/text"] = "v0.42.0"
            p = m.plan_connector(root, "acme", "HEAD", REGISTRY)
            expect(not p.floor_raises, "a floor the print already meets is a no-op")
            reg2 = json.loads(json.dumps(REGISTRY))
            reg2["floors"][0]["retire_at"] = "4.34.0"
            floors["golang.org/x/text"] = "v0.14.0"
            expect(not m.plan_connector(root, "acme", "HEAD", reg2).floor_raises, "a floor past its retire_at is skipped")
            reg3 = json.loads(json.dumps(REGISTRY))
            reg3["floors"][0]["min"] = "v0.20.0"
            p = m.plan_connector(root, "acme", "HEAD", reg3)
            expect(p.floor_raises and p.floor_raises[0][2] == "v0.41.0",
                   "a floor never lowers what the pre-reprint go.mod pinned (want = v0.41.0 from HEAD)")
            m.raise_floor = lambda cli, module, want: None
            sink.clear()
            rc = m.run_slug(root, "acme", check=False, out=say, prove=prove, registry=REGISTRY)
            expect(rc == 1 and any("[floor:golang.org/x/text]" in s for s in sink), "a floor that cannot be raised is named")

            # The apply proof vets every release OS, not only the host's: a name
            # declared twice in a Windows-only file passes the host build.
            p = m.plan_connector(root, "acme", "HEAD", REGISTRY)
            p.gates, p.tests, p.floor_raises = [], {}, []
            calls: list[tuple[list[str], str | None, str | None]] = []
            real_run, real_which = m.subprocess.run, m.shutil.which

            def fake_run(argv, **kw):
                env = kw.get("env") or {}
                calls.append((list(argv[:3]), env.get("GOOS"), env.get("CGO_ENABLED")))
                bad = list(argv[:2]) == ["go", "vet"] and env.get("GOOS") == "windows"
                return subprocess.CompletedProcess(argv, 1 if bad else 0, "", "redeclared in this block" if bad else "")

            m.subprocess.run, m.shutil.which = fake_run, lambda name: "/usr/bin/" + name
            try:
                failed = m.run_proofs(root, "acme", True, p, [])
            finally:
                m.subprocess.run, m.shutil.which = real_run, real_which
            vetted = {g for a, g, c in calls if a[:2] == ["go", "vet"] and g and c == "0"}
            expect(vetted == {t["goos"] for t in m.registry.TARGETS},
                   f"an apply vets every release OS with cgo off ({sorted(vetted)})")
            expect(any("GOOS=windows" in f and "go vet" in f and "redeclared" in f for f in failed),
                   "a vet failure only Windows sees fails the proof and is named")
        finally:
            m.resolved_version, m.raise_floor = real

    skill_md_cases(m, expect)
    sync_writer_cases(m, expect)
    loose_profile_cases(m, expect)
    datagate_module_cases(m, expect)
    legacy_profile_cases(m, expect)
    read_only_preset_cases(m, expect)
    sync_honesty_cases(m, expect)
    search_desc_cases(m, expect)
    write_tools_destructive_cases(m, expect)
    read_only_switch_cases(m, expect)

    print("PASS: replay_handfixes self-test" if ok else "FAIL: replay_handfixes self-test")
    return 0 if ok else 1


# --------------------------------------------------------------------------- #
# sync-forbidden-not-partial, sync-progress-measured-rate and
# sync-progress-throttled: adoption, the
# generated shape, idempotence, fail-closed.
# --------------------------------------------------------------------------- #

HONEST_SYNC = r"""package cli

import (
	"acme-pp-cli/internal/store"
)

type syncResult struct {
	Resource         string
	Err              error
	Warn             error
	Duration         time.Duration
}

func newSyncCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		RunE: func(cmd *cobra.Command, args []string) error {
			for res := range results {
				_ = res
			}
			elapsed := time.Since(started)
			totalResources := successCount + warnCount + errCount
			fmt.Fprintf(syncEventWriter, `{"event":"sync_summary","total_records":%d,"resources":%d,"success":%d,"warned":%d,"errored":%d,"duration_ms":%d}`+"\n",
					totalSynced, totalResources, successCount, warnCount, errCount, elapsed.Milliseconds())
			if machineFormat {
				summary := map[string]any{
					"duration_ms":   elapsed.Milliseconds(),
				}
				_ = summary
			}
			return nil
		},
	}
	return cmd
}

func syncResource(ctx context.Context, c interface {
	Get(context.Context, string, map[string]string) (json.RawMessage, error)
	RateLimit() float64
}, db *store.Store, resource, sinceTS string, full bool, maxPages int, latestOnly bool, prune bool, userParams *syncUserParams, syncEvents io.Writer) syncResult {
	started := time.Now()
	if err := db.SaveSyncProgressInScope(resource, scopeKey, persistedCursor, existingCount); err != nil {
		return syncResult{Resource: resource, Err: fmt.Errorf("saving sync progress for %s: starting attempt: %w", resource, err), Duration: time.Since(started)}
	}
	var progressCount int64
	pagesFetched := 0
	for {
		if w, ok := isSyncAccessWarning(err); ok {
			return syncResult{Resource: resource, Count: totalCount, Warn: fmt.Errorf("skipped due to insufficient access: %s (%s)", resource, w.Reason), Duration: time.Since(started)}
		}
		currentRate := c.RateLimit()
		if humanFriendly {
			if currentRate > 0 {
				fmt.Fprintf(os.Stderr, "\r  %s: %d synced [%.1f req/s]", resource, atomic.LoadInt64(&progressCount), currentRate)
			} else {
				fmt.Fprintf(os.Stderr, "\r  %s: %d synced", resource, atomic.LoadInt64(&progressCount))
			}
		} else {
			if currentRate > 0 {
				fmt.Fprintf(syncEvents, `{"event":"sync_progress","resource":"%s","fetched":%d,"rate_rps":%.1f}`+"\n", resource, atomic.LoadInt64(&progressCount), currentRate)
			} else {
				fmt.Fprintf(syncEvents, `{"event":"sync_progress","resource":"%s","fetched":%d}`+"\n", resource, atomic.LoadInt64(&progressCount))
			}
		}
		pagesFetched++
	}
}
"""
# The dependent fan-out, as generated: a parent reports its denial and the
# aggregate decides the skip.
HONEST_DEP = r"""
type parentReport struct {
	denied           bool
	firstDenial      *accessWarning
	anomaly          *parentAnomaly // nil unless this parent hit an extraction anomaly
}

func syncOneParent(ctx context.Context, dep dependentResourceDef) parentReport {
	var rep parentReport
	pagesFetched := 0
	for {
		data, err := syncGet(ctx, c, dep.Name, dep.ParentTable, path, params)
		if err != nil {
			if w, ok := isSyncAccessWarning(err); ok {
				rep.denied = true
				rep.firstDenial = w
			}
			break
		}
		pagesFetched++
	}
	return rep
}

func syncDependentResource(ctx context.Context, c interface {
	Get(context.Context, string, map[string]string) (json.RawMessage, error)
	RateLimit() float64
}, db *store.Store, dep dependentResourceDef, sinceTS string, full bool, maxPages int, latestOnly bool, prune bool, userParams *syncUserParams, syncEvents io.Writer, concurrency int) syncResult {
	started := time.Now()
	parentRows, err := dependentParentRows(db, dep.ParentTable, pathParams, parentScopeColumn, tenantUUID)
	var totalCount int
	var deniedParents int
	var firstDenial *accessWarning
	for rep := range reports {
		if rep.denied {
			deniedParents++
			if firstDenial == nil {
				firstDenial = rep.firstDenial
			}
		}
	}
	if deniedParents == len(parentRows) && totalCount == 0 && firstDenial != nil {
		return syncResult{
			Resource: dep.Name,
			Count:    0,
			Warn:     fmt.Errorf("skipped due to insufficient access: %s (%s on all %d parents)", dep.Name, firstDenial.Reason, len(parentRows)),
			Duration: time.Since(started),
		}
	}
	return syncResult{Resource: dep.Name, Count: totalCount, Duration: time.Since(started)}
}
"""
HONEST_TOOLS = """package mcp

func mcpStoreStatus(db *store.Store) (mcpStoreStatusKind, error) {
	if checkpoints > 0 {
		if completed == checkpoints {
			return mcpStoreStatusReady, nil
		}
		return mcpStoreStatusPartial, nil
	}
	return mcpStoreStatusEmpty, nil
}

func handleSearch() {
	return toolResultJSON(mcpSearchEnvelope(results, storeStatus, limitCapped))
}

func handleSQL() {
	return toolResultJSON(mcpSQLEnvelope(scan.Rows, cols, storeStatus, scan.Truncated))
}
"""


def sync_honesty_cases(m, expect) -> None:
    ids = ("sync-forbidden-not-partial", "sync-progress-measured-rate", "sync-progress-throttled")
    reg_all = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"]
    reg = {"handfixes": {h: reg_all[h] for h in ids}}
    with tempfile.TemporaryDirectory(prefix="replay-sync-honesty-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(sync_text: str, tools_text: str = HONEST_TOOLS) -> Path:
            skill = root / "skills" / "acme"
            if skill.exists():
                shutil.rmtree(skill)
            w(skill / m.SYNC_REL, GEN + sync_text)
            w(skill / m.OUT_TOOLS, GEN + tools_text)
            w(skill / "cli/go.mod", "module acme-pp-cli\n\ngo 1.24\n")
            return skill

        def apply(check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, "acme", check=check, out=sink.append, prove=prove, registry=reg)

        def hands(site: str) -> bool:
            return any(f"NEEDS HAND WIRING [{site}]" in x for x in sink)

        skill = connector(HONEST_SYNC)
        expect(apply(check=True) == 1 and all(any("adopt [" + h in x for x in sink) for h in ids)
               and "resourceOutcomes" not in (skill / m.SYNC_REL).read_text(),
               "sync honesty: --check names both adoptions and writes nothing")
        rc = apply()
        text = (skill / m.SYNC_REL).read_text()
        tools_text = (skill / m.OUT_TOOLS).read_text()
        expect(rc == 0 and text.count("db.ClearSyncForbidden(resource)") == 1 and "syncForbiddenKey(w, pagesFetched, resource)" in text
               and "resourceOutcomes.note(db, res, c.DryRun)" in text and "resourceOutcomes.summaryJSON()" in text
               and "resourceOutcomes.addTo(summary)" in text and "resourceOutcomes.printHuman()" in text,
               "sync-forbidden wires the mark, the clear, the results loop and every summary: "
               + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:500])
        expect("syncProgressRateJSON(measuredRate, currentRate)" in text and "syncProgressRateText(measuredRate, currentRate)" in text
               and '"rate_rps":%.1f' not in text and text.count("if measuredRate > 0 || currentRate > 0 {") == 2,
               "sync-measured-rate replaces the ceiling with the measured rate on both lines")
        expect(text.count("if !syncProgressDue(&lastProgressAt) {") == 1 and text.count("var lastProgressAt time.Time") == 1
               and text.index("if !syncProgressDue(&lastProgressAt) {") < text.index("syncProgressRateText(measuredRate, currentRate)")
               and (skill / m.THROTTLE_HELPER).is_file() and (skill / m.THROTTLE_TEST).is_file(),
               "sync-progress-throttled guards the per-page progress block once, ahead of both lines")
        expect("return mcpIncompleteStoreStatus(db, completed)" in tools_text and tools_text.count("mcpWithSyncCoverage(db, storeStatus, ") == 2,
               "store_status settles through the coverage check and both envelopes name it")
        led = json.loads((skill / "handfixes.json").read_text())
        expect({e["id"] for e in led["handfixes"]} == set(ids) and all(e["asserts"] for e in led["handfixes"]),
               "both entries land in the ledger with their asserts")
        before = {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}
        expect(apply() == 0 and {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()} == before,
               "sync honesty: a second run changes nothing")

        connector(HONEST_SYNC.replace("for res := range results {", "for _, res := range collected {"))
        expect(apply() == 1 and hands("sync-forbidden"), "a run with no results loop is named, not half-wired")
        connector(HONEST_SYNC.replace("[%.1f req/s]", "[%.1f rps]"))
        expect(apply() == 1 and hands("sync-measured-rate"), "an unknown human progress line is named")
        connector(HONEST_SYNC.replace("currentRate := c.RateLimit()\n\t\tif humanFriendly {", "currentRate := c.RateLimit()\n\t\tif !quiet && humanFriendly {"))
        expect(apply() == 1 and hands("sync-progress-throttled"), "an unknown progress block is named, not left unthrottled")
        connector(HONEST_SYNC.replace("skipped due to insufficient access", "no access"))
        expect(apply() == 1 and hands("sync-forbidden"), "an unknown access-warning return is named")
        connector(HONEST_SYNC, HONEST_TOOLS.replace("mcpSQLEnvelope(", "mcpQueryEnvelope("))
        expect(apply() == 1 and hands("sync-forbidden"), "an unknown envelope is named")

        # The dependent skip (Codex syncfix r1 P1): only when every parent was
        # refused outright, never from the first denial drained.
        dep_pins = ('rep.refused = syncForbiddenKey(w, pagesFetched, dep.Name) != ""', "refusedParents++",
                    "if refusedParents == len(parentRows) {", "dependentForbiddenKey = syncForbiddenKey(firstDenial, 0, dep.Name)",
                    m.OUT_DEP_MARK)
        skill = connector(HONEST_SYNC + HONEST_DEP)
        rc = apply()
        fresh = (skill / m.SYNC_REL).read_text()
        led = json.loads((skill / "handfixes.json").read_text())
        needles = {a.get("contains") for e in led["handfixes"] for a in e["asserts"]}
        expect(rc == 0 and all(fresh.count(x) == 1 for x in dep_pins) and m.OUT_DEP_OLD_MARK not in fresh
               and "\trefused " in fresh and (skill / m.OUT_DEP_TEST).is_file()
               and "syncDependentResource(context.Background(), fake, db, dep, " in (skill / m.OUT_DEP_TEST).read_text()
               and set(dep_pins) <= needles,
               "the dependent skip needs every parent refused outright, with its test and asserts: "
               + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:500])
        # A print that carries the first-denial gate is upgraded by the shape
        # check to exactly the fresh shape, and its ledger follows.
        head = fresh[:fresh.index("\ntype parentReport struct {")]
        old_dep = HONEST_DEP.replace("\t\t\tDuration: time.Since(started),\n\t\t}\n\t}",
                                     "\t\t\t" + m.OUT_DEP_OLD_MARK + "\n\t\t\tDuration: time.Since(started),\n\t\t}\n\t}")
        (skill / m.SYNC_REL).write_text(head + old_dep)
        (skill / m.OUT_DEP_TEST).unlink()
        for e in led["handfixes"]:
            if e["id"] == "sync-forbidden-not-partial":
                e["asserts"] = [a for a in e["asserts"] if a.get("contains") not in dep_pins and a.get("file") != m.OUT_DEP_TEST]
                e["asserts"].append({"file": m.SYNC_REL, "contains": m.OUT_DEP_OLD_MARK, "min_count": 1, "code_only": True})
        (skill / "handfixes.json").write_text(json.dumps(led, indent=1) + "\n")
        rc = apply()
        needles = {a.get("contains") for e in json.loads((skill / "handfixes.json").read_text())["handfixes"] for a in e["asserts"]}
        expect(rc == 0 and (skill / m.SYNC_REL).read_text() == fresh and (skill / m.OUT_DEP_TEST).is_file()
               and set(dep_pins) <= needles and m.OUT_DEP_OLD_MARK not in needles,
               "a print carrying the first-denial gate is upgraded to the fresh shape and its ledger follows: "
               + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:500])
        before = {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}
        expect(apply() == 0 and {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()} == before,
               "the dependent gate: a second run changes nothing")
        connector(HONEST_SYNC + HONEST_DEP.replace("\t\t\tdeniedParents++\n", "\t\t\tdeniedParents += 1\n"))
        expect(apply() == 1 and hands("sync-forbidden"), "an unknown dependent denial count is named, not left on the first denial")

        termio = HONEST_SYNC.replace('\t"acme-pp-cli/internal/store"\n', '\t"acme-pp-cli/internal/store"\n\t"acme-pp-cli/internal/termio"\n')
        skill = connector(termio)
        rc = apply()
        helper = (skill / m.OUT_HELPER).read_text()
        expect(rc == 0 and "termio.Stderr()" in helper and "os.Stderr" not in helper and '"os"' not in helper
               and '"acme-pp-cli/internal/termio"' in helper,
               "a print that writes through termio gets a helper that does too")


# --------------------------------------------------------------------------- #
# mcp-search-desc-resources: adoption, the wiring, idempotence, fail-closed.
# --------------------------------------------------------------------------- #

CODE_ORCH = ('package mcp\n\nfunc RegisterCodeOrchestrationTools(s *server.MCPServer) {\n\ts.AddTool(\n'
             '\t\tmcplib.NewTool("acme-psa_search",\n'
             '\t\t\tmcplib.WithDescription("Search the acme-psa API for endpoints matching a natural-language query. '
             'Returns a ranked list of {endpoint_id, method, path, summary} entries. Call this first to find the endpoint '
             'to read or execute."),\n\t\t\tmcplib.WithString("query"),\n\t\t),\n\t\thandleCodeOrchSearch,\n\t)\n'
             '\ts.AddTool(\n\t\tmcplib.NewTool("acme-psa_get",\n\t\t\tmcplib.WithDescription("Get metadata for one GET '
             'endpoint (from acme-psa_search)."),\n\t\t),\n\t\thandleCodeOrchGet,\n\t)\n}\n\n'
             'var codeOrchEndpoints = []codeOrchEndpoint{}\n')


def search_desc_cases(m, expect) -> None:
    hid = "mcp-search-desc-resources"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    call = '+codeOrchSearchResources("acme-psa", codeOrchEndpoints)),\n'
    with tempfile.TemporaryDirectory(prefix="replay-search-desc-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(code_orch: str | None) -> Path:
            skill = root / "skills" / "acme"
            if skill.exists():
                shutil.rmtree(skill)
            if code_orch is not None:
                w(skill / m.CODE_ORCH_REL, GEN + code_orch)
            w(skill / "cli/go.mod", "module acme-pp-cli\n\ngo 1.24\n")
            return skill

        def apply(check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, "acme", check=check, out=sink.append, prove=prove, registry=reg)

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        skill = connector(CODE_ORCH)
        expect(apply(check=True) == 1 and any("adopt [" + hid in x for x in sink)
               and call not in (skill / m.CODE_ORCH_REL).read_text(),
               "search desc: --check names the adoption and writes nothing")
        rc = apply()
        text = (skill / m.CODE_ORCH_REL).read_text()
        expect(rc == 0 and text.count("codeOrchSearchResources(") == 1 and 'or execute."' + call in text
               and (skill / m.SEARCH_DESC_HELPER).read_text() == m.render("search_desc.go.tmpl")
               and (skill / m.SEARCH_DESC_TEST).read_text() == m.render("search_desc_test.go.tmpl"),
               "search desc: the one search description calls the helper, and both templates are written: "
               + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:400])
        led = json.loads((skill / "handfixes.json").read_text())
        entry = next((e for e in led["handfixes"] if e["id"] == hid), None)
        expect(entry is not None and entry["asserts"] == real["adopt"]["entry"]["asserts"],
               "search desc: the ledger gains the registry's entry")
        before = snap(skill)
        expect(apply() == 0 and snap(skill) == before, "search desc: a second run changes nothing")

        # A reprint regenerates code_orch.go: the recorded entry re-wires it.
        w(skill / m.CODE_ORCH_REL, GEN + CODE_ORCH)
        (skill / m.SEARCH_DESC_HELPER).unlink()
        expect(apply() == 0 and call in (skill / m.CODE_ORCH_REL).read_text() and (skill / m.SEARCH_DESC_HELPER).is_file(),
               "search desc: after a reprint the recorded entry re-wires the call and rewrites the helper")

        # Not adopted: no code_orch.go.
        skill = connector(None)
        before = snap(skill)
        expect(apply() == 0 and snap(skill) == before, "search desc: a connector without code orchestration is not touched")

        # Fail closed: an unknown description shape, or a helper that drifted.
        skill = connector(CODE_ORCH.replace("for endpoints matching a natural-language query.", "for endpoints."))
        expect(apply() == 1 and any("NEEDS HAND WIRING [mcp-search-desc-resources]" in x for x in sink)
               and "codeOrchSearchResources" not in (skill / m.CODE_ORCH_REL).read_text(),
               "search desc: a description of another shape is named, not edited")
        skill = connector(CODE_ORCH.replace('to read or execute."),\n\t\t\tmcplib.WithString("query"),',
                                            'to read or execute."), mcplib.WithString("query"),'))
        expect(apply() == 1 and any("NEEDS HAND WIRING [mcp-search-desc-resources]" in x for x in sink)
               and "codeOrchSearchResources" not in (skill / m.CODE_ORCH_REL).read_text(),
               "search desc: a description sharing its line with another option is named, not edited")
        skill = connector(CODE_ORCH)
        w(skill / m.SEARCH_DESC_HELPER, m.render("search_desc.go.tmpl").replace("= 300", "= 900"))
        expect(apply() == 1 and any("differs from tools/maintainer/handfix_replay" in x for x in sink)
               and "codeOrchSearchResources" not in (skill / m.CODE_ORCH_REL).read_text(),
               "search desc: a helper that drifted from its template is named, and code_orch.go is left as it was")


# --------------------------------------------------------------------------- #
# mcp-write-tools-destructive: adoption, both RegisterTools shapes,
# idempotence, a reprint, fail-closed.
# --------------------------------------------------------------------------- #

WTD_REGISTER = ("package mcp\n\nfunc RegisterTools(s *server.MCPServer) {\n\ts.AddTool(tool, handler)\n"
                "\t// The read-only switch covers every tool, so this runs after all\n\t// registrations.\n"
                "\tif cliutil.IsMCPReadOnlyEnv() {\n\t\tdropNonReadOnlyTools(s)\n\t}\n}\n")
WTD_REGISTER_OTHER = ("package mcp\n\nfunc RegisterTools(s *server.MCPServer) {\n\tif cliutil.IsMCPReadOnlyEnv() {\n"
                      "\t\tdropNonReadOnlyTools(s)\n\t}\n\tcobratree.RegisterAll(s)\n}\n")


def write_tools_destructive_cases(m, expect) -> None:
    hid = "mcp-write-tools-destructive"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    call = "\tmarkWriteToolsDestructive(s)\n"
    with tempfile.TemporaryDirectory(prefix="replay-write-tools-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(register: str | None) -> Path:
            skill = root / "skills" / "acme"
            if skill.exists():
                shutil.rmtree(skill)
            if register is not None:
                w(skill / m.WTD_REL, GEN + register)
            w(skill / "cli/go.mod", "module acme-pp-cli\n\ngo 1.24\n")
            return skill

        def apply(check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, "acme", check=check, out=sink.append, prove=prove, registry=reg)

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        skill = connector(WTD_REGISTER)
        expect(apply(check=True) == 1 and any("adopt [" + hid in x for x in sink)
               and "markWriteToolsDestructive" not in (skill / m.WTD_REL).read_text(),
               "write tools: --check names the adoption and writes nothing")
        rc = apply()
        text = (skill / m.WTD_REL).read_text()
        expect(rc == 0 and text.count("markWriteToolsDestructive(s)") == 1
               and (call + "\t// The read-only switch covers every tool") in text
               and text.endswith("\t\tdropNonReadOnlyTools(s)\n\t}\n}\n")
               and (skill / m.WTD_HELPER).read_text() == m.render("write_tools_destructive.go.tmpl")
               and (skill / m.WTD_TEST).read_text() == m.render("write_tools_destructive_test.go.tmpl",
                                                                 MODULE="acme-pp-cli"),
               "write tools: the call sits above the read-only drop and its comment, the drop stays last, and "
               "both templates are written: " + " | ".join(x for x in sink if "NEEDS" in x or "FAIL" in x)[:400])
        led = json.loads((skill / "handfixes.json").read_text())
        entry = next((e for e in led["handfixes"] if e["id"] == hid), None)
        expect(entry is not None and entry["asserts"] == real["adopt"]["entry"]["asserts"],
               "write tools: the ledger gains the registry's entry")
        before = snap(skill)
        expect(apply() == 0 and snap(skill) == before, "write tools: a second run changes nothing")

        # A reprint regenerates tools.go and drops the helper: the recorded entry re-wires both.
        w(skill / m.WTD_REL, GEN + WTD_REGISTER)
        (skill / m.WTD_HELPER).unlink()
        expect(apply() == 0 and call in (skill / m.WTD_REL).read_text() and (skill / m.WTD_HELPER).is_file(),
               "write tools: after a reprint the recorded entry re-wires the call and rewrites the helper")

        # A RegisterTools that does not end with the drop gets the call as its last statement.
        skill = connector(WTD_REGISTER_OTHER)
        text = (skill / m.WTD_REL).read_text() if apply() == 0 else ""
        expect(text.endswith("\tcobratree.RegisterAll(s)\n\t// Hand-fix (handfixes.json " + hid + ").\n" + call + "}\n"),
               "write tools: the call ends a RegisterTools whose last statement is not the drop")

        # Not adopted: no tools.go.
        skill = connector(None)
        before = snap(skill)
        expect(apply() == 0 and snap(skill) == before, "write tools: a connector without MCP tools is not touched")

        # Fail closed: two RegisterTools, or a helper that drifted from its template.
        skill = connector(WTD_REGISTER + WTD_REGISTER[len("package mcp\n\n"):])
        expect(apply() == 1 and any("NEEDS HAND WIRING [mcp-write-tools-destructive]" in x for x in sink)
               and "markWriteToolsDestructive" not in (skill / m.WTD_REL).read_text(),
               "write tools: an ambiguous RegisterTools is named, not edited")
        skill = connector(WTD_REGISTER)
        w(skill / m.WTD_HELPER, m.render("write_tools_destructive.go.tmpl").replace("ToBoolPtr(true)", "ToBoolPtr(false)"))
        expect(apply() == 1 and any("differs from tools/maintainer/handfix_replay" in x for x in sink)
               and "markWriteToolsDestructive(s)" not in (skill / m.WTD_REL).read_text(),
               "write tools: a helper that drifted from its template is named, and tools.go is left as it was")


# --------------------------------------------------------------------------- #
# sync-event-writer-serialized: adoption, both generated shapes, fail-closed.
# --------------------------------------------------------------------------- #

SYNC_HEAD = ("package cli\n\nfunc newSyncCmd(flags *rootFlags) *cobra.Command {\n"
             "\tcmd := &cobra.Command{\n\t\tRunE: func(cmd *cobra.Command, args []string) error {\n")
SYNC_DECL = "\t\t\tsyncEventWriter := cmd.OutOrStdout()\n"
SYNC_MACHINE = (SYNC_DECL + "\t\t\tmachineFormat := wantsMachineOutput(flags)\n\t\t\tif machineFormat {\n"
                "\t\t\t\tsyncEventWriter = cmd.ErrOrStderr()\n\t\t\t}\n")
SYNC_TAIL = ("\t\t\tfor i := 0; i < 4; i++ {\n\t\t\t\tgo func() { _ = syncResource(cmd.Context(), syncEventWriter) }()\n"
             "\t\t\t}\n\t\t\tfmt.Fprintf(syncEventWriter, \"done\\n\")\n\t\t\treturn nil\n\t\t},\n\t}\n\treturn cmd\n}\n")


def sync_source(shape: str) -> str:
    """A generated sync.go in one of the press's shapes, or a variant."""
    return GEN + SYNC_HEAD + {
        "machine": SYNC_MACHINE,          # press 4.34.x
        "plain": SYNC_DECL,               # press 4.24.0
        "own-wrap": SYNC_MACHINE + "\t\t\tsyncEventWriter = &serialWriter{w: syncEventWriter}\n",
        "twice": SYNC_DECL + SYNC_DECL.replace(":=", "="),
        "other-machine": SYNC_DECL + "\t\t\tif wantsMachineOutput(flags) {\n\t\t\t\tsyncEventWriter = cmd.ErrOrStderr()\n\t\t\t}\n",
    }[shape] + SYNC_TAIL


# --------------------------------------------------------------------------- #
# loose-profile-store-refused: the generated shape, re-runs, reprints, fail-closed.
# --------------------------------------------------------------------------- #

LPS_SRC = ("package cli\n\nfunc loadProfileStore() (*profileStore, error) {\n"
           "\tp, err := profileStorePath()\n\tif err != nil {\n\t\treturn nil, err\n\t}\n"
           "\tlegacy := \"\"\n"
           "\tdata, sourcePath, err := cliutil.ReadFileWithLegacyFallback(p, legacy)\n"
           "\tif err != nil {\n\t\tif os.IsNotExist(err) || sourcePath == legacy {\n"
           "\t\t\treturn &profileStore{Profiles: map[string]Profile{}}, nil\n\t\t}\n"
           "\t\treturn nil, fmt.Errorf(\"reading profiles: %w\", err)\n\t}\n"
           "\tvar s profileStore\n\tif err := json.Unmarshal(data, &s); err != nil {\n\t\treturn nil, err\n\t}\n"
           "\treturn &s, nil\n}\n")
LPS_CLIUTIL = "package cliutil\n\nfunc ReadOpenedConfig(path string) (OpenedConfig, error) {\n\treturn OpenedConfig{}, nil\n}\n"


def datagate_module_cases(m, expect) -> None:
    hid = "datagate-fleet-module"
    with tempfile.TemporaryDirectory(prefix="replay-datagate-module-") as td:
        root = Path(td)
        skill = root / "skills/datagate"
        rel = "cli/cmd/datagate-cli/main.go"
        src = ('// DO NOT EDIT\npackage main\n\n// Generated\nimport (\n'
               '\ttools "datagate-cli/internal/mcp"\n)\n\nconst ua = "datagate-cli/feedback"\n')
        w(skill / rel, src)
        w(skill / "cli/go.mod", "module datagate-cli\n\ngo 1.26.12\n")
        p = m.Plan(root, "datagate", "HEAD", {})
        m.r_datagate_module(p, hid, {})
        expect(not p.needs_hand and p.read(rel) == src.replace("datagate-cli/internal/", "datagate-pp-cli/internal/")
               and p.module == "datagate-pp-cli" and not m.failing_asserts(p, p.pins[hid]),
               "DataGate: change only module and internal imports, preserving alias and user agent")
        for path, source in p.texts.items():
            w(skill / path, source)
        again = m.Plan(root, "datagate", "HEAD", {})
        m.r_datagate_module(again, hid, {})
        expect(not again.needs_hand and not again.made, "DataGate: module replay is idempotent")
        w(skill / "cli/go.mod", "module custom-cli\n")
        unknown = m.Plan(root, "datagate", "HEAD", {})
        m.r_datagate_module(unknown, hid, {})
        expect(bool(unknown.needs_hand) and not unknown.made, "DataGate: preserve an unknown module for review")


def legacy_profile_cases(m, expect) -> None:
    legacy_id, modern_id = m.LEGACY_PROFILE_ID, m.MODERN_PROFILE_ID
    fleet = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"]
    reg = {"handfixes": {hid: fleet[hid] for hid in (legacy_id, modern_id)}}
    with tempfile.TemporaryDirectory(prefix="replay-legacy-profile-") as td:
        root = Path(td)
        skill = root / "skills/acme"
        header = 'package cli\n\nimport (\n\t"github.com/spf13/cobra"\n)\n\n'
        w(skill / "cli/go.mod", "module acme-pp-cli\n\ngo 1.26\n\nrequire golang.org/x/sys v0.46.0\n")
        w(skill / "cli/internal/cliutil/paths.go", 'package cliutil\n\nconst envPrefix = "ACME"\n')
        for fallback in (False, True):
            (skill / "handfixes.json").unlink(missing_ok=True)
            (skill / m.LEGACY_PROFILE_TEST).unlink(missing_ok=True)
            baseline, _, marker = m.legacy_profile_shape(fallback)
            w(skill / m.LPS_REL, header + baseline + "\n")
            p = m.plan_connector(root, "acme", "HEAD", reg)
            m.r_legacy_profile_store(p, legacy_id, {})
            expect(not p.needs_hand and p.present(m.LPS_REL, marker, m.LPS_SCOPE),
                   f"legacy profile: wire shape with fallback={fallback}: {p.needs_hand}")
            expect(not m.failing_asserts(p, p.pins[legacy_id]), "legacy profile: ledger matches planned files")
            ledger = {"slug": "acme", "handfixes": [{"id": legacy_id, "asserts": p.pins[legacy_id]}]}
            w(skill / "handfixes.json", json.dumps(ledger, indent=2) + "\n")
            for rel, source in p.texts.items():
                if rel != "handfixes.json":
                    w(skill / rel, source)
            # Apply mode formats the files before the next replay. Keep the
            # rendered loader body stable even on hosts without gofmt.
            expect(f"\n\tdata, err := {marker}\n" in p.read(m.LPS_REL),
                   "legacy profile: retain the indentation of the read")
            m.gofmt([skill / m.LPS_REL])
            again = m.plan_connector(root, "acme", "HEAD", reg)
            expect(not again.needs_hand and not again.made,
                   f"legacy profile: idempotent after gofmt ({again.needs_hand}, {again.made})")

            w(skill / m.LPS_REL, header + baseline.replace("json.Unmarshal", "other.Unmarshal") + "\n")
            unknown = m.plan_connector(root, "acme", "HEAD", reg)
            expect(bool(unknown.needs_hand) and not unknown.made, "legacy profile: reject an unknown loader shape")

            w(skill / m.LPS_REL, header + baseline + "\n")
            (skill / m.LEGACY_PROFILE_TEST).unlink()
            replay = m.plan_connector(root, "acme", "HEAD", reg)
            expect(not replay.needs_hand and replay.present(m.LPS_REL, marker, m.LPS_SCOPE)
                   and replay.present(m.LEGACY_PROFILE_TEST, "func TestLegacyProfileStoreTrust("),
                   "legacy profile: restore an overwritten reader and lost test")
            for rel, (source, _) in m.legacy_profile_layout(p, fallback).items():
                w(skill / rel, source)

        acl = "cli/internal/cliutil/darwin_acl_darwin.go"
        source = (skill / acl).read_text()
        w(skill / acl, source + "// local change\n")
        clash = m.plan_connector(root, "acme", "HEAD", reg)
        expect(bool(clash.needs_hand) and not clash.made, "legacy profile: preserve a modified ACL reader")
        w(skill / acl, source)
        kit = skill / "cli/internal/credkit/exec.go"
        w(kit, "package credkit\n")
        routed = m.legacy_profile_layout(p, True)[acl][0]
        expect("credkit.RunCommand(cmd)" in routed and '"acme-pp-cli/internal/credkit"' in routed,
               "legacy profile: route the membership lookup through the installed kit")
        kit.unlink()
        subprocess.run(["git", "init", "-q", str(root)], check=True)
        subprocess.run(["git", "-C", str(root), "add", "."], check=True)
        subprocess.run(["git", "-C", str(root), "-c", "user.name=Test", "-c", "user.email=test@example.test",
                        "commit", "-qm", "Legacy backport"], check=True)
        w(skill / "cli/internal/cliutil/creds_perms_unix.go", LPS_CLIUTIL)
        migrated = m.plan_connector(root, "acme", "HEAD", reg)
        expect(not migrated.needs_hand, f"legacy profile: migration succeeds ({migrated.needs_hand})")
        migrated_entries = json.loads(migrated.read("handfixes.json"))["handfixes"]
        expect([e["id"] for e in migrated_entries] == [modern_id]
               and not m.failing_asserts(migrated, migrated_entries[0]["asserts"]),
               "legacy profile: replace the ledger entry with modern checks")
        canonical = {f"cli/internal/cliutil/{name}" for name in m.PROFILE_ACL_FILES}
        expect(set(m.legacy_profile_layout(p, True)) - canonical == migrated.deleted,
               "legacy profile: remove only carried backport files")
        w(skill / m.LEGACY_PROFILE_TEST, "// local modification\n")
        clash = m.plan_connector(root, "acme", "HEAD", reg)
        expect(bool(clash.needs_hand) and not clash.deleted and not clash.made,
               "legacy profile: preserve an edited carried file for manual reconciliation")


def loose_profile_cases(m, expect) -> None:
    hid = "loose-profile-store-refused"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    rel, rel_test = m.LPS_REL, m.LPS_TEST
    asserts = [{"file": rel, "contains": m.LPS_OPEN, "min_count": 1, "code_only": True},
               {"file": rel, "contains": m.LPS_GUARD, "min_count": 1, "code_only": True},
               {"file": rel_test, "contains": "func TestLooseRunProfileStoreIsRefused(t *testing.T) {",
                "min_count": 1, "code_only": True}]
    with tempfile.TemporaryDirectory(prefix="replay-loose-profile-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(slug: str, src: str | None = LPS_SRC, cliutil: bool = True) -> Path:
            skill = root / "skills" / slug
            if skill.exists():
                shutil.rmtree(skill)
            if src is not None:
                w(skill / rel, GEN + src)
            if cliutil:
                w(skill / "cli/internal/cliutil/creds_perms_unix.go", GEN + LPS_CLIUTIL)
            w(skill / "cli/go.mod", f"module {slug}-pp-cli\n\ngo 1.24\n")
            w(skill / "handfixes.json", json.dumps({"slug": slug, "handfixes": [
                {"id": hid, "asserts": asserts}]}, indent=1) + "\n")
            return skill

        def apply(slug: str, check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, slug, check=check, out=sink.append, prove=prove, registry=reg)

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        skill = connector("acme")
        rc = apply("acme")
        text = (skill / rel).read_text()
        expect(rc == 0 and m.LPS_OPENED.replace("{tag}", m.tag(hid)) in text
               and m.LPS_REFUSE.replace("{tag}", m.tag(hid)) in text and "ReadFileWithLegacyFallback" not in text
               and text.index(m.LPS_GUARD) < text.index("json.Unmarshal"),
               "the store is read through ReadOpenedConfig and refused before it is parsed: "
               + " | ".join(x for x in sink if "NEEDS" in x or "FAIL" in x)[:400])
        expect((skill / rel_test).read_text() == m.render("loose_profile_store_test.go.tmpl", MODULE="acme-pp-cli"),
               "the regression test is the canonical template")
        before = snap(skill)
        expect(apply("acme") == 0 and snap(skill) == before, "a second run changes nothing")

        # A reprint regenerates profile.go and may drop the test: both come back.
        w(skill / rel, GEN + LPS_SRC)
        (skill / rel_test).unlink()
        expect(apply("acme") == 0 and m.LPS_GUARD in (skill / rel).read_text() and (skill / rel_test).is_file(),
               "after a reprint the recorded entry re-applies the fix and restores the test")

        # The older reader must bind the verdict to the current or fallback bytes.
        skill = connector("older", cliutil=False)
        util = skill / "cli/internal/cliutil"
        trust = "package cliutil\nfunc ReadConfigTrust(path string) ([]byte, bool, error) {\n\treturn nil, true, nil\n}\n"
        w(util / "filelock_unix.go", GEN + trust)
        w(util / "filelock_windows.go", GEN + "/*\n" + trust + "*/\n")
        before = snap(skill)
        expect(apply("older") == 1 and snap(skill) == before, "one platform alone cannot prove ReadConfigTrust")
        w(util / "filelock_windows.go", GEN + trust)
        ledger = skill / "handfixes.json"
        pins = [dict(asserts[0], contains=x) for x in (m.LPS_TRUST_OPEN, m.LPS_TRUST_LEGACY, m.LPS_TRUST_GUARD)]
        doc = json.loads(ledger.read_text())
        doc["handfixes"][0]["asserts"] = pins + [asserts[-1]]
        w(ledger, json.dumps(doc, indent=1) + "\n")
        rc = apply("older")
        text = (skill / rel).read_text()
        expect(rc == 0 and m.LPS_TRUST_OPEN in text and m.LPS_TRUST_LEGACY in text
               and text.index(m.LPS_TRUST_GUARD) < text.index("json.Unmarshal"),
               "ReadConfigTrust protects both reads before parsing")
        before = snap(skill)
        expect(apply("older") == 0 and snap(skill) == before, "the older reader is idempotent")
        w(skill / rel, text.replace(m.LPS_TRUST_LEGACY, "data, _, err = cliutil.ReadConfigTrust(legacy)"))
        before = snap(skill)
        expect(apply("older") == 1 and snap(skill) == before, "a discarded fallback verdict needs hand wiring")
        w(skill / rel, GEN + LPS_SRC)
        w(util / "creds_perms_unix.go", GEN + LPS_CLIUTIL)
        expect(apply("older") == 0 and m.LPS_GUARD in (skill / rel).read_text()
               and "ReadConfigTrust" not in ledger.read_text() and m.LPS_OPEN in ledger.read_text(),
               "a new generation upgrades the reader and its ledger pins together")

        # Fail closed, writing nothing.
        for why, src, cliutil, needle in (
                ("no ReadOpenedConfig in cliutil", LPS_SRC, False, "no ReadOpenedConfig"),
                ("the older os.ReadFile shape", LPS_SRC.replace(
                    "cliutil.ReadFileWithLegacyFallback(p, legacy)", "os.ReadFile(p), p, nil"), True, "the shape this recipe knows"),
                ("the store read twice", LPS_SRC.replace(
                    "\tif err != nil {\n\t\tif os.IsNotExist", m.LPS_READ.replace(":=", "=") + "\tif err != nil {\n\t\tif os.IsNotExist", 1),
                 True, "the shape this recipe knows"),
                ("no loadProfileStore", LPS_SRC.replace("func loadProfileStore(", "func loadStore("), True,
                 "is not one top-level function")):
            skill = connector("odd", src, cliutil)
            before = snap(skill)
            rc = apply("odd")
            expect(rc == 1 and any("NEEDS HAND WIRING [loose-profile-store]" in x and needle in x for x in sink)
                   and snap(skill) == before, f"{why}: named for a person, nothing written")
        # Codex R1 inputs: a ReadOpenedConfig reader the recipe did not write
        # (the guard judges the primary, the bytes come from the legacy file),
        # and a declaration anchor that only appears inside a comment.
        foreign = LPS_SRC.replace(m.LPS_READ,
            "\topened, err := cliutil.ReadOpenedConfig(p)\n\tfallback, fallbackErr := cliutil.ReadOpenedConfig(legacy)\n"
            "\tdata, err, sourcePath := fallback.Data, fallbackErr, legacy\n\t_ = opened\n").replace(
            m.LPS_DECL, "\tif opened.PermErr != nil {\n\t\treturn nil, opened.PermErr\n\t}\n" + m.LPS_DECL)
        commented = LPS_SRC.replace(m.LPS_DECL, "\t/*\n" + m.LPS_DECL + "\t*/\n\tvar s = profileStore{}\n")
        for why, src, needle in (("a ReadOpenedConfig reader of another shape", foreign, "did not write"),
                                 ("the declaration anchor only in a comment", commented, "the shape this recipe knows")):
            skill = connector("odd", src)
            before = snap(skill)
            expect(apply("odd") == 1 and any("NEEDS HAND WIRING [loose-profile-store]" in x and needle in x for x in sink)
                   and snap(skill) == before, f"{why}: named for a person, nothing written")
        skill = connector("odd")
        w(skill / rel_test, "package cli\n")
        before = snap(skill)
        expect(apply("odd") == 1 and any("differs from tools/maintainer/handfix_replay" in x for x in sink)
               and snap(skill) == before, "a test that drifted from its template is named, profile.go left as it was")
        skill = connector("odd")
        w(skill / "cli/internal/cli/x_test.go", "package cli\n\nfunc TestLooseRunProfileStoreIsRefused(t *testing.T) {}\n")
        before = snap(skill)
        expect(apply("odd") == 1 and any("already names TestLooseRunProfileStoreIsRefused" in x for x in sink)
               and snap(skill) == before, "a package that already declares the test's name is named")

        # The real ledger check sees the refusal removed by hand.
        skill = connector("acme")
        apply("acme")
        w(skill / rel, (skill / rel).read_text().replace(m.LPS_GUARD, "if false {"))
        expect(apply("acme", check=True) == 1, "a refusal removed by hand is caught")

        path_only = '\nfunc profileStorePath() (string, error) {\n\treturn filepath.Join(dir, "profiles.json"), nil\n}\n'
        skill = connector("pathonly", LPS_SRC + path_only)
        expect(apply("pathonly") == 0 and "os.MkdirAll(filepath.Dir(p), 0o700)" in (skill / rel_test).read_text()
               and apply("pathonly", check=True) == 0, "the fixture creates the parent for a read-only path resolver")


def sync_writer_cases(m, expect) -> None:
    hid = "sync-event-writer-serialized"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    rel_sync, rel_helper, rel_test = (m.SEW_SYNC, m.SEW_HELPER, m.SEW_TEST)
    wrap = "syncEventWriter = &syncSerialWriter{w: syncEventWriter}"
    with tempfile.TemporaryDirectory(prefix="replay-sync-writer-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(slug: str, shape: str | None, ledger: bool = True) -> Path:
            skill = root / "skills" / slug
            if skill.exists():
                shutil.rmtree(skill)
            if shape:
                w(skill / rel_sync, sync_source(shape))
            w(skill / "cli/internal/cli/root.go", GEN + "package cli\n\nfunc RootCmd() {}\n")
            w(skill / "cli/go.mod", f"module {slug}-pp-cli\n\ngo 1.24\n")
            if ledger:
                w(skill / "handfixes.json", json.dumps({"slug": slug, "handfixes": [
                    {"id": "own-fix", "asserts": [{"file": "cli/internal/cli/root.go", "contains": "func RootCmd("}]}]},
                    indent=1) + "\n")
            return skill

        def apply(slug: str, check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, slug, check=check, out=sink.append, prove=prove, registry=reg)

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        # Both generated shapes: the entry is adopted, the wrap lands right
        # after the code that makes the writer, and a re-run is a no-op.
        for shape, anchor in (("machine", SYNC_MACHINE), ("plain", SYNC_DECL)):
            skill = connector("acme", shape)
            expect(apply("acme", check=True) == 1 and any("adopt [" + hid in x for x in sink)
                   and wrap not in (skill / rel_sync).read_text(),
                   f"{shape}: --check names the adoption and the edit, and writes nothing")
            rc = apply("acme")
            text = (skill / rel_sync).read_text()
            led = json.loads((skill / "handfixes.json").read_text())
            entry = next((e for e in led["handfixes"] if e["id"] == hid), None)
            expect(rc == 0 and anchor + m.SEW_BLOCK.replace("{tag}", m.tag(hid)) in text and text.count(wrap) == 1,
                   f"{shape}: the wrap is added once, directly after the writer is made: "
                   + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:400])
            expect((skill / rel_helper).read_text() == m.render("sync_event_writer.go.tmpl", MODULE="acme-pp-cli")
                   and (skill / rel_test).read_text() == m.render("sync_event_writer_test.go.tmpl", MODULE="acme-pp-cli"),
                   f"{shape}: the serializer and its regression test are the canonical templates")
            expect(entry is not None and entry["asserts"] == real["adopt"]["entry"]["asserts"]
                   and led["handfixes"][0]["id"] == "own-fix" and text.index(wrap) < text.index("go func()"),
                   f"{shape}: the ledger gains the registry's entry (asserts as recorded), keeps its own, "
                   f"and the wrap precedes every worker")
            before = snap(skill)
            expect(apply("acme") == 0 and snap(skill) == before and any("already applied" in x for x in sink),
                   f"{shape}: a second run changes nothing")

        # A reprint regenerates sync.go and may drop the hand-written files:
        # the recorded entry brings all three back.
        skill = connector("acme", "machine")
        apply("acme")
        w(skill / rel_sync, sync_source("machine"))
        (skill / rel_helper).unlink()
        expect(apply("acme") == 0 and wrap in (skill / rel_sync).read_text() and (skill / rel_helper).is_file(),
               "after a reprint the recorded entry re-applies the wrap and restores the serializer")

        # A print with no ledger gets one, holding only this entry.
        skill = connector("fresh", "plain", ledger=False)
        expect(apply("fresh") == 0 and [e["id"] for e in json.loads((skill / "handfixes.json").read_text())["handfixes"]]
               == [hid], "a print with no ledger gets one holding the adopted entry")

        # Not adopted: no sync.go, the shape only in a comment, keep_manual.
        skill = connector("quiet", None)
        before = snap(skill)
        expect(apply("quiet") == 0 and snap(skill) == before, "a connector without the shape is not touched")
        skill = connector("quiet", "machine")
        w(skill / rel_sync, sync_source("machine").replace(SYNC_DECL, "\t\t\t// syncEventWriter := cmd.OutOrStdout()\n"
                                                                     "\t\t\tsyncEventWriter := io.Discard\n", 1))
        before = snap(skill)
        expect(apply("quiet") == 0 and snap(skill) == before, "the shape only in a comment adopts nothing")
        reg["handfixes"][hid] = dict(real, keep_manual={"manual": "its own wiring"})
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        skill = connector("manual", "machine")
        before = snap(skill)
        expect(apply("manual") == 0 and snap(skill) == before, "a keep_manual connector is left to a person")
        reg["handfixes"][hid] = real
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")

        # Fail closed, writing nothing: shapes the recipe does not know.
        for shape, why in (("own-wrap", "already wrapped by another writer"),
                           ("twice", "the writer is declared twice"),
                           ("other-machine", "a machine-format branch of another shape")):
            skill = connector("odd", shape)
            before = snap(skill)
            rc = apply("odd")
            after = snap(skill)
            expect(rc == 1 and any("NEEDS HAND WIRING [sync-event-writer]" in x for x in sink)
                   and after.get(skill / rel_sync) == before[skill / rel_sync]
                   and not (skill / rel_helper).exists() and not (skill / rel_test).exists(),
                   f"{why}: named for a person; sync.go, the serializer and the test are not written")
        skill = connector("odd", "machine")
        w(skill / rel_sync, (skill / rel_sync).read_text().replace("func newSyncCmd(", "func newSyncCommand("))
        expect(apply("odd") == 1 and any("is not one top-level function" in x for x in sink),
               "no newSyncCmd: named for a person")
        skill = connector("odd", "machine")
        w(skill / rel_sync, sync_source("machine").replace(SYNC_MACHINE, SYNC_MACHINE + "\t\t\tx := 1\n\t\t\t_ = x\n"
                              "\t\t\t" + wrap + "\n"))
        expect(apply("odd") == 1 and any("not directly after" in x for x in sink),
               "a wrap placed after other code is named, not trusted")
        skill = connector("odd", "machine")
        w(skill / rel_helper, m.render("sync_event_writer.go.tmpl", MODULE="acme-pp-cli").replace("one call at a time", "in order"))
        before = snap(skill)
        expect(apply("odd") == 1 and any("differs from tools/maintainer/handfix_replay" in x for x in sink)
               and snap(skill)[skill / rel_sync] == before[skill / rel_sync],
               "a serializer that drifted from its template is named, and sync.go is left as it was")
        skill = connector("odd", "machine")
        w(skill / "cli/internal/cli/other.go", "package cli\n\ntype syncSerialWriter struct{}\n")
        expect(apply("odd") == 1 and any("already names syncSerialWriter" in x for x in sink),
               "a package that already declares the serializer's name is named")
        skill = connector("odd", "machine")
        w(skill / "cli/internal/cli/x_test.go", "package cli\n\nfunc TestSyncWorkerPoolSerializesEventWrites(t *testing.T) {}\n")
        expect(apply("odd") == 1 and any("TestSyncWorkerPoolSerializesEventWrites" in x and "NEEDS" in x for x in sink),
               "a package that already declares the test's name is named")

        # A package file whose literals carry characters str.splitlines() reads
        # as line breaks (eset-protect's terminal-scrub test) is scanned, not
        # crashed on.
        skill = connector("acme", "machine")
        w(skill / "cli/internal/cli/scrub_test.go", "package cli\n\nvar scrub = \"a\u2028b\x0cc\x85d\x1ce\"\n\n"
                                                    "func TestScrub(t *testing.T) {\n\t_ = `\u2029`\n}\n")
        expect(apply("acme") == 0 and wrap in (skill / rel_sync).read_text(),
               "a package file with Unicode line separators inside its literals does not stop the recipe")

        # The markers can all hold while the shape around them is wrong: a
        # second assignment after the wrap hands the workers the bare writer
        # again. The recipe's shape checks run even then.
        skill = connector("acme", "machine")
        apply("acme")
        text = (skill / rel_sync).read_text()
        w(skill / rel_sync, text.replace("\t\t\t" + wrap + "\n", "\t\t\t" + wrap + "\n\t\t\tsyncEventWriter = cmd.OutOrStdout()\n"))
        expect(apply("acme", check=True) == 1 and any("NEEDS HAND WIRING [sync-event-writer]" in x for x in sink),
               "a writer reassigned after the wrap is named even though every marker holds")
        w(skill / rel_sync, text)

        # The real ledger check demands what the replay pins: drop the wrap
        # by hand and both tools see it.
        skill = connector("acme", "machine")
        apply("acme")
        w(skill / rel_sync, (skill / rel_sync).read_text().replace("\t\t\t" + wrap + "\n", ""))
        expect(apply("acme", check=True) == 1 and any("would change " + rel_sync in x for x in sink),
               "a wrap removed by hand is found again (would re-apply)")


# --------------------------------------------------------------------------- #
# mcp-read-only-switch: a retire id with a recipe. Replayed below retire_at
# (adoption included), retired at or above it, fail-closed on other shapes.
# --------------------------------------------------------------------------- #

RO_GEN = "// Code generated by CLI Printing Press. DO NOT EDIT.\n\n"
RO_ENV = (RO_GEN + 'package cliutil\n\nimport "os"\n\nconst DogfoodEnvVar = "PRINTING_PRESS_DOGFOOD"\n\n'
          '// IsDogfoodEnv reports the dogfood switch.\nfunc IsDogfoodEnv() bool {\n'
          '\treturn os.Getenv(DogfoodEnvVar) == "1"\n}\n')
RO_TOOLS = (RO_GEN + 'package mcp\n\nimport (\n\t"MODULE/internal/cli"\n\t"MODULE/internal/cliutil"\n'
            '\t"MODULE/internal/mcp/cobratree"\n\n\t"github.com/mark3labs/mcp-go/server"\n)\n\n'
            'var _ = cliutil.IsDogfoodEnv\n\n'
            'func RegisterTools(s *server.MCPServer) {\n\tRegisterCodeOrchestrationTools(s)\n'
            '\t// Runtime Cobra-tree mirror.\n\tcobratree.RegisterAll(s, cli.RootCmd(), cobratree.SiblingCLIPath)\n}\n')
RO_ORCH = (RO_GEN + 'package mcp\n\nimport (\n\t"context"\n\t"fmt"\n\t"strings"\n\n'
           '\tmcplib "github.com/mark3labs/mcp-go/mcp"\n)\n\n'
           'func handleCodeOrchExecute(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {\n'
           '\tvar ep *codeOrchEndpoint\n\tid := "x"\n\tif ep == nil {\n'
           '\t\treturn mcplib.NewToolResultError(fmt.Sprintf("unknown endpoint_id %q - call acme_search to discover valid ids", id)), nil\n'
           '\t}\n\t_ = strings.TrimSpace(id)\n\treturn nil, nil\n}\n')
RO_CONFIG = RO_GEN + 'package config\n\nfunc load() { _ = "ACME_CONFIG"; _ = "ACME_BASE_URL" }\n'


def read_only_switch_cases(m, expect) -> None:
    hid = "mcp-read-only-switch"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    with tempfile.TemporaryDirectory(prefix="replay-read-only-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(slug: str, orch: bool = True, version: str | None = None, tools_src: str = RO_TOOLS,
                      env_src: str = RO_ENV) -> Path:
            skill = root / "skills" / slug
            if skill.exists():
                shutil.rmtree(skill)
            mod = f"{slug}-pp-cli"
            w(skill / "cli/go.mod", f"module {mod}\n\ngo 1.24\n")
            w(skill / m.MRO_ENV, env_src)
            w(skill / m.MRO_TOOLS, tools_src.replace("MODULE", mod))
            w(skill / m.MRO_CONFIG, RO_CONFIG)
            if orch:
                w(skill / m.MRO_ORCH, RO_ORCH)
            if version:
                meta = {"printing_press_version": version}
                w(skill / "manifest.json", json.dumps(dict(meta, press_provenance=meta)))
                w(skill / "press/.printing-press.json", json.dumps(meta))
            return skill

        def apply(slug: str, check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, slug, check=check, out=sink.append, prove=prove, registry=reg)

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        # Below retire_at (4.24.0) and with no recorded version: adopted and wired.
        for version in ("4.24.0", None):
            skill = connector("acme", version=version)
            expect(apply("acme", check=True) == 1 and any("adopt [" + hid in x for x in sink)
                   and "dropNonReadOnlyTools" not in (skill / m.MRO_TOOLS).read_text(),
                   f"press {version or 'unknown'}: --check names the adoption and writes nothing")
            rc = apply("acme")
            tools_go = (skill / m.MRO_TOOLS).read_text()
            env_go = (skill / m.MRO_ENV).read_text()
            orch_go = (skill / m.MRO_ORCH).read_text()
            led = json.loads((skill / "handfixes.json").read_text())
            entry = next((e for e in led["handfixes"] if e["id"] == hid), None)
            body = tools_go[tools_go.index("func RegisterTools("):tools_go.index("func dropNonReadOnlyTools(")]
            expect(rc == 0 and body.index("cobratree.RegisterAll(") < body.index("dropNonReadOnlyTools(s)")
                   and 'const MCPReadOnlyEnvVar = "ACME_MCP_READ_ONLY"' in env_go
                   and orch_go.index("if ep == nil") < orch_go.index("if codeOrchBlockedByMCPReadOnly(ep.Method) {")
                   and '"acme-pp-cli/internal/cliutil"' in orch_go,
                   f"press {version or 'unknown'}: the switch, the drop after the mirror and the execute refusal "
                   f"are wired: " + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:400])
            expect((skill / m.MRO_TEST).read_text() == m.render("mcp_read_only_switch_test.go.tmpl", PREFIX_="ACME_")
                   and (skill / m.MRO_EXEC_TEST).read_text() == m.render("mcp_read_only_execute_test.go.tmpl",
                                                                         PREFIX_="ACME_"),
                   f"press {version or 'unknown'}: both regression tests are the canonical templates")
            pins = {a.get("contains") for a in (entry or {}).get("asserts", [])}
            expect(entry is not None and 'const MCPReadOnlyEnvVar = "ACME_MCP_READ_ONLY"' in pins
                   and "if codeOrchBlockedByMCPReadOnly(ep.Method) {" in pins,
                   f"press {version or 'unknown'}: the ledger entry pins the prefix and the execute refusal")
            before = snap(skill)
            expect(apply("acme") == 0 and snap(skill) == before, f"press {version or 'unknown'}: a re-run changes nothing")

        # No code_orch.go: no execute test, no execute pins.
        skill = connector("plain", orch=False, version="4.24.0")
        expect(apply("plain") == 0 and not (skill / m.MRO_EXEC_TEST).exists() and (skill / m.MRO_TEST).exists(),
               "a connector without code orchestration gets the drop and its test only")

        # At or above retire_at the press generates it: never adopted, entry retired.
        skill = connector("fresh", version="4.34.0")
        before = snap(skill)
        expect(apply("fresh") == 0 and snap(skill) == before, "press 4.34.0: not adopted, nothing written")
        skill = connector("acme", version="4.24.0")
        apply("acme")
        native = (RO_TOOLS.replace("MODULE", "acme-pp-cli").replace(
            "cobratree.SiblingCLIPath)\n}\n",
            "cobratree.SiblingCLIPath)\n\tif cliutil.IsMCPReadOnlyEnv() {\n\t\tdropNonReadOnlyTools(s)\n\t}\n}\n\n"
            "func dropNonReadOnlyTools(s *server.MCPServer) {\n}\n"))
        w(skill / m.MRO_TOOLS, native)
        w(skill / m.MRO_ENV, (skill / m.MRO_ENV).read_text())
        # The press's own refusal call (template v4.34.0), which the native asserts pin.
        w(skill / m.MRO_ORCH, (skill / m.MRO_ORCH).read_text().replace(
            "if codeOrchBlockedByMCPReadOnly(ep.Method) {", "if codeOrchRefuseForReadOnlySwitch(ep, method, executeTool) {"))
        meta = {"printing_press_version": "4.34.2"}
        w(skill / "manifest.json", json.dumps(dict(meta, press_provenance=meta)))
        w(skill / "press/.printing-press.json", json.dumps(meta))
        rc = apply("acme")
        led = json.loads((skill / "handfixes.json").read_text())
        expect(rc == 0 and not any(e["id"] == hid for e in led["handfixes"])
               and any(r.get("id") == hid for r in led.get("retired", []))
               and not (skill / m.MRO_TEST).exists() and not (skill / m.MRO_EXEC_TEST).exists(),
               "a reprint at 4.34.2 retires the entry and removes its own test files: "
               + " | ".join(x for x in sink if "NEEDS" in x or "PROOF" in x or "FAIL" in x)[:400])

        # Fail closed, writing nothing.
        odd_tail = RO_TOOLS.replace("cobratree.SiblingCLIPath)\n}\n", "cobratree.SiblingCLIPath)\n\tregisterLate(s)\n}\n")
        for why, kw in (("a registration after the mirror", {"tools_src": odd_tail}),
                        ("a switch under another name", {"env_src": RO_ENV + '\nconst MCPReadOnlyEnvVar = "OTHER_MCP_READ_ONLY"\n\n'
                                                                    'func IsMCPReadOnlyEnv() bool { return false }\n'})):
            skill = connector("odd", version="4.24.0", **kw)
            w(skill / "handfixes.json", json.dumps({"slug": "odd", "handfixes": [dict({"id": hid}, **real["adopt"]["entry"])]}, indent=1) + "\n")
            before = snap(skill)
            rc = apply("odd")
            expect(rc == 1 and any("NEEDS HAND WIRING [mcp-read-only-switch]" in x for x in sink)
                   and snap(skill) == before, f"{why}: named for a person, nothing written")
        # Codex r1: a registration after the mirror and no ledger entry at all is still
        # adopted (no drop in tools.go), and the recipe names it for a person.
        # Codex r2: the same for a drop helper declared but never called from RegisterTools.
        unused = RO_TOOLS + "\nfunc dropNonReadOnlyTools(s *server.MCPServer) {\n}\n"
        for why, src in (("an unfamiliar RegisterTools tail", odd_tail), ("an uncalled drop helper", unused)):
            skill = connector("odd", version="4.24.0", tools_src=src)
            w(skill / "handfixes.json", json.dumps({"slug": "odd", "handfixes": []}, indent=1) + "\n")
            before = snap(skill)
            rc = apply("odd")
            after = snap(skill)
            led = json.loads((skill / "handfixes.json").read_text())
            expect(rc == 1 and any("NEEDS HAND WIRING [mcp-read-only-switch]" in x for x in sink)
                   and any(e.get("id") == hid for e in led["handfixes"])
                   and {q: b for q, b in after.items() if q.name != "handfixes.json"}
                   == {q: b for q, b in before.items() if q.name != "handfixes.json"},
                   f"{why} with no entry: adopted (the entry is recorded, so the ledger check keeps "
                   "failing), named for a person, no code written")
        skill = connector("odd", version="4.24.0")
        w(skill / "cli/internal/mcp/other_test.go", "package mcp\n\nfunc mcpReadOnlySwitchListing() {}\n")
        expect(apply("odd") == 1 and any("already names mcpReadOnlySwitchListing" in x for x in sink),
               "a package that already declares a test helper's name is named")

# --------------------------------------------------------------------------- #
# Fixture connector.
# --------------------------------------------------------------------------- #

# --------------------------------------------------------------------------- #
# skill-md-untrusted-data: adoption, placement, idempotence, a reprint.
# --------------------------------------------------------------------------- #

SKILL_PRESS = ("---\nname: acme\ndescription: \"x\"\n---\n\n# Acme - Claude Code Skill\n\n"
               "## Prerequisites\n\nInstall it.\n")


def skill_md_cases(m, expect) -> None:
    hid = "skill-md-untrusted-data"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    want = ("---\nname: acme\ndescription: \"x\"\n---\n\n# Acme - Claude Code Skill\n\n" + m.UNTRUSTED_LINE
            + "\n\n## Prerequisites\n\nInstall it.\n")
    with tempfile.TemporaryDirectory(prefix="replay-skill-md-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []
        skill = root / "skills" / "acme"

        def apply(check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, "acme", check=check, out=sink.append,
                              prove=lambda r, slug, full, p, pkgs: m.run_proofs(r, slug, False, p, pkgs), registry=reg)

        w(skill / "cli/go.mod", "module acme-pp-cli\n\ngo 1.24\n")
        w(skill / "SKILL.md", SKILL_PRESS)
        expect(apply(check=True) == 1 and any("adopt [" + hid in x for x in sink)
               and (skill / "SKILL.md").read_text() == SKILL_PRESS,
               "skill md: --check names the adoption and writes nothing")
        expect(apply() == 0 and (skill / "SKILL.md").read_text() == want,
               "skill md: the line is added under the H1, not in the frontmatter")
        led = json.loads((skill / "handfixes.json").read_text())
        expect(any(e["id"] == hid and e["asserts"] == real["adopt"]["entry"]["asserts"] for e in led["handfixes"]),
               "skill md: the ledger gains the registry's entry")
        expect(apply() == 0 and (skill / "SKILL.md").read_text() == want, "skill md: a second run changes nothing")
        w(skill / "SKILL.md", SKILL_PRESS)
        expect(apply() == 0 and (skill / "SKILL.md").read_text() == want,
               "skill md: after a reprint the recorded entry puts the line back")
        w(skill / "SKILL.md", SKILL_PRESS.replace("# Acme - Claude Code Skill\n", "Acme\n"))
        expect(apply() == 1 and any("NEEDS HAND WIRING [skill-md-untrusted-data]" in x for x in sink),
               "skill md: a SKILL.md with no H1 is named, not edited")
        # A `---example` line inside a multi-line YAML value does not close the frontmatter, so an
        # example heading and line in that value do not pass for the body's.
        fake = SKILL_PRESS.replace('description: "x"', 'description: "Example\n---example\n# Example heading\n'
                                   + m.UNTRUSTED_LINE + '\n"')
        expect(not m.csc.untrusted_line_placed(fake), "skill md: a --- prefix inside a YAML value is not the closing delimiter")
        w(skill / "SKILL.md", fake)
        expect(apply() == 0 and m.csc.untrusted_line_placed((skill / "SKILL.md").read_text())
               and "# Acme - Claude Code Skill\n\n" + m.UNTRUSTED_LINE in (skill / "SKILL.md").read_text(),
               "skill md: the replay puts the line under the real H1 when the YAML holds a fake one")
        fk = root / "fk.md"
        w(fk, fake)
        expect({"name", "description"} <= m.csc.frontmatter_keys(fk), "skill md: frontmatter keys read past a --- prefix")
        # Shape-checked: the ledger's substring holds in the frontmatter, the body still gets the line.
        fm_only = SKILL_PRESS.replace('description: "x"', 'description: "' + m.UNTRUSTED_LINE + '"')
        w(skill / "SKILL.md", fm_only)
        expect(apply() == 0 and m.csc.untrusted_line_placed((skill / "SKILL.md").read_text()),
               "skill md: a line only in the frontmatter does not count; the body gets it")
        # A '# ' line inside a fenced example is not the H1.
        fenced = SKILL_PRESS.replace("# Acme - Claude Code Skill\n", "```sh\n# Install the CLI\necho install\n```\n")
        w(skill / "SKILL.md", fenced)
        expect(apply() == 1 and any("NEEDS HAND WIRING [skill-md-untrusted-data]" in x for x in sink)
               and (skill / "SKILL.md").read_text() == fenced,
               "skill md: a fenced example's '# ' line is not taken for the H1")
        nested = SKILL_PRESS.replace("# Acme - Claude Code Skill\n",
                                     "````markdown\n```sh\n# Install the CLI\necho install\n```\n````\n")
        w(skill / "SKILL.md", nested)
        expect(apply() == 1 and (skill / "SKILL.md").read_text() == nested,
               "skill md: a shorter fence inside a longer one does not close it, so its '# ' line is not the H1")
        indented = SKILL_PRESS.replace("# Acme - Claude Code Skill\n",
                                       "```markdown\n    ```\n# Install the CLI\necho install\n```\n")
        w(skill / "SKILL.md", indented)
        expect(apply() == 1 and (skill / "SKILL.md").read_text() == indented,
               "skill md: a '# ' line after any code block is not the H1 (the H1 must open the body)")
        late = SKILL_PRESS.replace("# Acme - Claude Code Skill\n", "Intro.\n\n# Acme - Claude Code Skill\n")
        w(skill / "SKILL.md", late)
        expect(apply() == 1 and (skill / "SKILL.md").read_text() == late,
               "skill md: an H1 after other text is named, not edited")
        w(skill / "SKILL.md", SKILL_PRESS.rstrip("\n").split("\n\n## ")[0])
        expect(apply() == 0 and (skill / "SKILL.md").read_text().endswith("# Acme - Claude Code Skill\n\n"
                                                                          + m.UNTRUSTED_LINE + "\n"),
               "skill md: an H1 at the end of the file without a newline gets the line")
        # The gate's placement rule (check_skill_contract.py): only prose right under the H1 counts.
        placed = m.csc.untrusted_line_placed
        expect(placed(want) and not placed(SKILL_PRESS) and not placed(fm_only)
               and not placed(want.replace(m.UNTRUSTED_LINE, "```\n" + m.UNTRUSTED_LINE + "\n```"))
               and not placed(want.replace(m.UNTRUSTED_LINE, "    " + m.UNTRUSTED_LINE))
               and not placed(want.replace(m.UNTRUSTED_LINE, "<!--\n" + m.UNTRUSTED_LINE + "\n-->"))
               and not placed(want.replace("\n\n## Prerequisites\n\nInstall it.\n", "").replace(
                   m.UNTRUSTED_LINE, "") + "\n## Later\n\n" + m.UNTRUSTED_LINE + "\n")
               and not placed(fenced) and not placed(nested.replace("echo install", "echo install\n\n"
                                                                            + m.UNTRUSTED_LINE)),
               "skill md: the gate counts the line only as the first prose line under a real H1")
        (skill / "cli/go.mod").unlink()
        (skill / "handfixes.json").unlink()
        w(skill / "SKILL.md", SKILL_PRESS)
        expect(apply() == 0 and (skill / "SKILL.md").read_text() == SKILL_PRESS,
               "skill md: a skill with no CLI (no cli/go.mod) is not adopted")


# --------------------------------------------------------------------------- #
# mcp-read-only-preset: every install guide sets <PREFIX>_MCP_READ_ONLY=1 and
# says how to turn writes on; a reprint's onboard-rendered page gets it back.
# --------------------------------------------------------------------------- #

RP_JSON = '```json\n{\n  "mcpServers": {\n    "acme": {\n      "env": {\n        "ACME_TOKEN": "<your-acme_token>",\n        "ACME_MCP_READ_ONLY": "%s"\n      }\n    }\n  }\n}\n```\n'
RP_GUIDE = ("# Acme MCP\n\n## Claude Desktop\n\n" + RP_JSON + "\n%s## Gemini CLI\n\n" + RP_JSON
            + "\n## Remote\n\n```bash\n# ACME_MCP_READ_ONLY=<value> acme-mcp --transport http\n```\n\n"
            "Prose names `ACME_MCP_READ_ONLY=<value> ` and the value \"ACME_MCP_READ_ONLY\": \"0\" and stays as written.\n\n"
            '```python\nenv = {"ACME_MCP_READ_ONLY": "0"}\n```\n')
RP_SKILL = ('---\nname: acme\nvendor: "Acme Cloud"\n---\n\n# Acme\n\n## MCP Server Installation\n\n'
            "1. Install the binary.\n2. Register with Claude Code:\n   ```bash\n   claude mcp add acme-mcp -- acme-mcp\n"
            "   ```\n3. Verify: `claude mcp list`\n\n## Direct Use\n\n`claude mcp add acme-mcp` is named here too.\n")


def read_only_preset_cases(m, expect) -> None:
    hid = "mcp-read-only-preset"
    real = json.loads((HERE / "fleet_handfixes.json").read_text(encoding="utf-8"))["handfixes"][hid]
    reg = {"handfixes": {hid: real}}
    var, opt_in = "ACME_MCP_READ_ONLY", m.MRP_OPT_IN.format(vendor="Acme Cloud", var="ACME_MCP_READ_ONLY")
    para = m.MRP_PARA.format(vendor="Acme Cloud", var=var)
    note = m.MRP_SKILL_NOTE.format(vendor="Acme Cloud", var=var)
    with tempfile.TemporaryDirectory(prefix="replay-preset-") as td:
        root = Path(td)
        tools = root / "tools" / "maintainer"
        tools.mkdir(parents=True)
        shutil.copyfile(HERE / "check_handfixes.py", tools / "check_handfixes.py")
        (tools / "fleet_handfixes.json").write_text(json.dumps(reg), encoding="utf-8")
        sink: list[str] = []

        def prove(r, slug, full, p, pkgs):
            return m.run_proofs(r, slug, False, p, pkgs)  # the REAL ledger check

        def connector(slug: str, guide: str, skill_md: str = RP_SKILL, env_key: bool = True) -> Path:
            skill = root / "skills" / slug
            if skill.exists():
                shutil.rmtree(skill)
            w(skill / "cli/go.mod", f"module {slug}-pp-cli\n\ngo 1.24\n")
            env = {"ACME_TOKEN": "${user_config.acme_token}"}
            if env_key:
                env[var] = "${user_config.acme_mcp_read_only}"
            w(skill / "manifest.json", json.dumps({"server": {"mcp_config": {"command": "${__dirname}/bin/acme-mcp", "env": env}}},
                                                  indent=2) + "\n")
            w(skill / "mcp-install.md", guide)
            w(skill / "SKILL.md", skill_md)
            return skill

        def apply(slug: str, check: bool = False) -> int:
            sink.clear()
            return m.run_slug(root, slug, check=check, out=sink.append, prove=prove, registry=reg)

        def ledger_ok(slug: str) -> bool:
            r = subprocess.run([sys.executable, "-I", str(tools / "check_handfixes.py"), "--slug", slug,
                                "--only-id", hid], cwd=root, capture_output=True, text=True, timeout=600)
            return r.returncode == 0

        def snap(skill: Path) -> dict:
            return {q: q.read_bytes() for q in skill.rglob("*") if q.is_file()}

        # A fresh onboard render: placeholders, no paragraph.
        fresh = RP_GUIDE % ("<your-acme_mcp_read_only>", "", "<your-acme_mcp_read_only>")
        skill = connector("acme", fresh)
        expect(apply("acme", check=True) == 1 and any("adopt [" + hid in x for x in sink)
               and (skill / "mcp-install.md").read_text() == fresh, "fresh render: --check names the adoption, writes nothing")
        expect(apply("acme") == 0, "fresh render: applied and proven: " + " | ".join(sink)[:400])
        g, sk = (skill / "mcp-install.md").read_text(), (skill / "SKILL.md").read_text()
        expect(g.count(f'"{var}": "1"') == 2 and "<your-acme_mcp_read_only>" not in g, "fresh render: both JSON configs set 1")
        expect(f"# {var}=1 acme-mcp --transport http" in g and f"`{var}=<value> `" in g
               and f'the value "{var}": "0" and stays' in g and f'env = {{"{var}": "0"}}' in g,
               "fresh render: the launch line is set to 1; prose and a non-JSON, non-shell block are left alone")
        expect(g.count(para) == 1 and g.index(para) < g.index("## Gemini CLI"),
               "fresh render: the paragraph lands once, after the first JSON config")
        expect(f"claude mcp add acme-mcp -e {var}=1 -- acme-mcp" in sk and f"   {note}\n3. Verify" in sk
               and "`claude mcp add acme-mcp` is named here too." in sk,
               "fresh render: SKILL.md registers read-only and the note follows the fence, indented; other sections untouched")
        applied = snap(skill)
        expect(apply("acme") == 0 and snap(skill) == applied, "a re-run changes nothing")
        expect(ledger_ok("acme"), "the ledger asserts pass on the applied connector")

        # A partial regression fails the ledger: one config flipped to "0", or the
        # registration flag dropped while its note stays.
        for rel, a, b in (("mcp-install.md", f'"{var}": "1"', f'"{var}": "0"'),
                          ("SKILL.md", f" -e {var}=1 --", " --"), ("SKILL.md", f"-e {var}=1 ", f"-e {var}=10 ")):
            text = (skill / rel).read_text()
            w(skill / rel, text.replace(a, b, 1))
            expect(not ledger_ok("acme"), f"{rel}: a partial regression ({b.strip()}) fails check_handfixes")
            expect(apply("acme") == 0 and snap(skill) == applied, f"{rel}: the partial regression is repaired")

        # A registration that already turned writes on is set back to 1 as a whole
        # shell word (a quoted "0" never becomes 1"0"), never doubled.
        for i, (val, flag) in enumerate((v_, f_) for v_ in ("0", '"0"', "'0'", "false", '"0\\""', "0\\ x")
                                        for f_ in ("-e", "--env")):
            reg_md = RP_SKILL.replace("add acme-mcp --", f"add acme-mcp {flag} {var}={val} --")
            rskill = connector(f"reg{i}", fresh, skill_md=reg_md)
            got = (rskill / "SKILL.md").read_text() if apply(f"reg{i}") == 0 else ""
            expect(f"claude mcp add acme-mcp {flag} {var}=1 -- acme-mcp" in got
                   and got.count(f"{var}=") == 3,  # the command and the note's two
                   f"an existing {flag} {var}={val} registration is set to 1")

        # A PowerShell registration gets the flag too, and the note follows the last block.
        ps_md = RP_SKILL.replace("   ```\n3. Verify", '   ```\n   On Windows:\n   ```powershell\n   claude mcp add acme-mcp --env K="$env:K" -- acme-mcp\n   ```\n3. Verify')
        ps = connector("ps", fresh, skill_md=ps_md)
        got = (ps / "SKILL.md").read_text() if apply("ps") == 0 else ""
        expect(f'claude mcp add acme-mcp -e {var}=1 --env K="$env:K" -- acme-mcp\n   ```\n   {note}\n3. Verify' in got
               and f"claude mcp add acme-mcp -e {var}=1 -- acme-mcp" in got,
               "a PowerShell registration is set read-only too; the note follows the last block")

        # A registration without -- is named, never rewritten: -e would take the command.
        bare_md = RP_SKILL.replace("add acme-mcp -- acme-mcp", "add acme-mcp acme-mcp")
        bare = connector("bare", fresh, skill_md=bare_md)
        expect(apply("bare") == 1 and (bare / "SKILL.md").read_text() == bare_md
               and any("has no `--` before the server command" in x for x in sink),
               "a claude mcp add without -- is named for a person and SKILL.md is not written")
        cont_md = RP_SKILL.replace("add acme-mcp -- acme-mcp", "add acme-mcp \\\n     -e K=v \\\n     -- acme-mcp")
        cont = connector("cont", fresh, skill_md=cont_md)
        got = (cont / "SKILL.md").read_text() if apply("cont") == 0 else ""
        expect(f"claude mcp add acme-mcp -e {var}=1 \\\n     -e K=v \\\n     -- acme-mcp" in got,
               "a registration continued over lines, -- on the last one, is set read-only")
        cmt_md = RP_SKILL.replace("add acme-mcp -- acme-mcp", "add acme-mcp -- acme-mcp # the user's server")
        cmt2 = connector("cmt2", fresh, skill_md=cmt_md)
        got = (cmt2 / "SKILL.md").read_text() if apply("cmt2") == 0 else ""
        expect(f"claude mcp add acme-mcp -e {var}=1 -- acme-mcp # the user's server" in got,
               "a registration with a trailing comment (an apostrophe in it) is set read-only")
        alt_md = RP_SKILL.replace("   claude mcp add acme-mcp -- acme-mcp\n", f"   claude mcp add acme-mcp -- acme-mcp\n   {var}=1 acme-mcp # alternatively use claude mcp add\n")
        alt = connector("alt", fresh, skill_md=alt_md)
        expect(alt_md != RP_SKILL and apply("alt") == 0 and f"{var}=1 acme-mcp # alternatively use claude mcp add" in (alt / "SKILL.md").read_text(),
               "a launch line whose comment names claude mcp add is read as a launch")
        # Round 21: quoting cannot hide the binary, and a JSON server runs the binary itself.
        for lang, text in [("bash", 'acme""-mcp\n'), ("bash", "acme\\-mcp --transport stdio\n"), ("bash", "'acme-mcp'\n"),
                           ("powershell", "acme`-mcp\n")]:
            expect(m.mrp_block_problem(lang, text, var, "acme-mcp") is not None, f"a quoted binary is checked ({lang}): {text.strip()}")
        expect(m.mrp_block_problem("bash", f"{var}=1 'acme-mcp'\n", var, "acme-mcp") is None, "a quoted binary behind the preset passes")
        for lang, text in [("bash", "acme-\\\nmcp\n"), ("powershell", "acme-`\nmcp\n")]:
            expect(m.mrp_block_problem(lang, text, var, "acme-mcp") is not None, f"a binary split by a continuation is checked ({lang})")
        expect(m.mrp_block_problem("bash", f"{var}=1 \\\n  acme-mcp \\\n  --transport stdio\n", var, "acme-mcp") is None,
               "a preset launch continued over lines passes")
        # Round 23: a backslash inside a comment continues nothing.
        expect(m.mrp_block_problem("bash", "acme-mcp --help # flags \\\nacme-mcp\n", var, "acme-mcp") is not None,
               "a launch after a comment ending in a backslash is checked")
        expect(m.mrp_block_problem("powershell", "acme-mcp --help # flags `\nacme-mcp\n", var, "acme-mcp") is not None,
               "a PowerShell launch after a comment ending in a backtick is checked")
        expect(m.mrp_logical_lines("bash", "a \\\\\nb\n") == ["a \\\\", "b"], "an escaped backslash at the end continues nothing")
        # Round 24: a # inside PowerShell quotes is not a comment.
        expect(m.mrp_block_problem("powershell", '$env:P="correct # horse"; acme-mcp\n', var, "acme-mcp") is not None,
               "a PowerShell launch after a quoted # is checked")
        expect(m.mrp_block_problem("powershell", f'$env:{var}="1"; `\n$env:P="correct # horse"; `\nacme-mcp\n', var, "acme-mcp") is None,
               "a preset PowerShell launch continued past a quoted # passes")
        expect(m.mrp_block_problem("powershell", "& .\\acme-mcp.EXE\n", var, "acme-mcp") is not None,
               "a PowerShell launch of bin.EXE is checked")
        expect(m.mrp_ps_code("a 'b # c' \"d # e\" `# f # g") == "a 'b # c' \"d # e\" `# f ", "mrp_ps_code cuts only a real comment")
        for text, ok in [('{"mcpServers":{"a":{"comm\\u0061nd":"acme-mcp"}}}', False), ('{"note": "no server", ...}', True),
                         ('{"a": {"command": "acme-mcp", ...}}', False), ('{"x": 1}', True)]:
            expect((m.mrp_json_problem(text, var, "acme-mcp") is None) is ok, f"JSON {text!r} is {'fine' if ok else 'named'}")
        nosec_md = RP_SKILL.replace("## MCP Server Installation", "## Start MCP").replace("claude mcp add acme-mcp -- acme-mcp", "acme-mcp")
        nosec = connector("nosec", fresh, skill_md=nosec_md)
        expect(nosec_md != RP_SKILL and apply("nosec") == 1 and (nosec / "SKILL.md").read_text() == nosec_md,
               "a launch in a SKILL.md with no MCP Server Installation section is named for a person")
        esc = connector("esc", fresh + '\n```json\n{"mcpServers": {"acme": {"comm\\u0061nd": "acme-mcp"}}}\n```\n')
        expect(apply("esc") == 1 and any("without" in x and "in its env" in x for x in sink),
               "a JSON server whose key is escaped (comm\\u0061nd) is still checked")
        envu = connector("envu", fresh + '\n```json\n{"mcpServers": {"acme": {"command": "env", "args": ["-u", "%s", "acme-mcp"], "env": {"%s": "1"}}}}\n```\n' % (var, var))
        expect(apply("envu") == 1 and any("runs a command other than acme-mcp itself" in x for x in sink),
               "a JSON server that wraps the binary (env -u) is named for a person")
        for cmd, ok in [("acme-mcp", True), ("C:\\Program Files\\Acme\\acme-mcp.exe", True), ("/usr/local/bin/acme-mcp-linux-amd64", True),
                        ("env", False), ("npx", False)]:
            expect((m.mrp_json_problem(json.dumps({"s": {"command": cmd, "env": {var: "1"}}}), var, "acme-mcp") is None) is ok,
                   f"JSON command {cmd!r} is {'the binary' if ok else 'not the binary'}")
        sep_md = RP_SKILL.replace("add acme-mcp -- acme-mcp", "add acme-mcp -- acme-mcp; acme-mcp")
        sep = connector("sep", fresh, skill_md=sep_md)
        expect(apply("sep") == 1 and (sep / "SKILL.md").read_text() == sep_md,
               "a registration followed by a second command is named for a person")

        # A writes-on value on a continued line is set to 1, not shadowed by a new flag;
        # "omit the -e flags" keeps the preset.
        cont0_md = RP_SKILL.replace("Register with Claude Code:", "Register with Claude Code (or sign in and omit the `-e` flags):").replace(
            "add acme-mcp -- acme-mcp", f"add acme-mcp \\\n     -e {var}=0 \\\n     -- acme-mcp")
        c0 = connector("cont0", fresh, skill_md=cont0_md)
        got = (c0 / "SKILL.md").read_text() if apply("cont0") == 0 else ""
        expect(f"claude mcp add acme-mcp \\\n     -e {var}=1 \\\n     -- acme-mcp" in got and got.count(f"{var}=0") == 1
               and f"omit the credential `-e` flags, keeping `-e {var}=1`" in got,
               "a -e ...=0 on a continued line is set to 1 (one flag), and 'omit the -e flags' keeps the preset")
        w(c0 / "SKILL.md", got.replace(f"-e {var}=1 \\\n     -- acme", f"-e {var}=10 \\\n     -- acme"))
        expect(not ledger_ok("cont0"), "=10 on a continued registration line fails check_handfixes")

        # A remote launch line that never named the variable gets it, in bash and in
        # PowerShell; the --help line and the prose are left alone.
        launch_g = fresh + ('\n```bash\nacme-mcp --help\nexport T=x\nACME_TOKEN=<value> ACME_HTTP=<a long value> acme-mcp --transport http --addr h:7777\n```\n\n'
                            '```powershell\n$env:ACME_TOKEN="<value>"; acme-mcp --transport http\n```\n\nRun acme-mcp --transport http.\n')
        lg = connector("launch", launch_g)
        got = (lg / "mcp-install.md").read_text() if apply("launch") == 0 else ""
        expect(f"{var}=1 ACME_TOKEN=<value> ACME_HTTP=<a long value> acme-mcp --transport http" in got and "\nacme-mcp --help\n" in got
               and f'$env:{var}="1"; $env:ACME_TOKEN="<value>"; acme-mcp --transport http' in got
               and "Run acme-mcp --transport http." in got, "launch lines without the variable get it (bash and PowerShell)")
        w(lg / "mcp-install.md", got.replace(f'$env:{var}="1"; ', f"$env:{var} = '0'; "))
        expect(apply("launch") == 0 and f'$env:{var}="1"; $env:ACME_TOKEN' in (lg / "mcp-install.md").read_text(),
               "a PowerShell launch line setting the variable to '0' is set to \"1\"")
        w(lg / "mcp-install.md", got)
        before = (lg / "mcp-install.md").read_text()
        expect(apply("launch") == 0 and (lg / "mcp-install.md").read_text() == before, "a re-run leaves launch lines alone")
        w(lg / "mcp-install.md", got.replace(f'$env:{var}="1"; ', ""))
        expect(not ledger_ok("launch"), "a PowerShell launch line that loses the preset fails check_handfixes")

        # A platform-suffixed manifest command (bin/acme-mcp-darwin-arm64) still names acme-mcp;
        # a launch line for a binary the recipe cannot recognise is named for a person.
        sfx = connector("sfx", launch_g)
        mj = json.loads((sfx / "manifest.json").read_text())
        mj["server"]["mcp_config"]["command"] = "${__dirname}/bin/acme-mcp-darwin-arm64"
        w(sfx / "manifest.json", json.dumps(mj, indent=2) + "\n")
        expect(apply("sfx") == 0 and f"{var}=1 ACME_TOKEN=<value>" in (sfx / "mcp-install.md").read_text(),
               "a platform-suffixed manifest command still presets the launch line")
        sfx2 = connector("sfx2", launch_g.replace("ACME_TOKEN=<value> ACME_HTTP=<a long value> acme-mcp --transport",
                                                  "./acme-mcp-darwin-arm64 --transport", 1)
                         .replace('"<value>"; acme-mcp --transport', '"<value>"; & .\\bin\\acme-mcp.exe --transport', 1))
        got = (sfx2 / "mcp-install.md").read_text() if apply("sfx2") == 0 else ""
        expect(f"{var}=1 ./acme-mcp-darwin-arm64 --transport" in got
               and f'$env:{var}="1"; $env:ACME_TOKEN="<value>"; & .\\bin\\acme-mcp.exe --transport' in got,
               "a launch line with a path, a platform suffix or .exe on the binary is preset")
        cmt = connector("cmt", launch_g.replace("ACME_TOKEN=<value> ACME_HTTP=<a long value> acme-mcp --transport http --addr h:7777",
                                                f"./acme-mcp-darwin-arm64 --transport http # {var}", 1))
        expect(apply("cmt") == 1 and f"./acme-mcp-darwin-arm64 --transport http # {var}\n" in (cmt / "mcp-install.md").read_text(),
               "a launch line naming the variable only in a comment is named for a person")
        oth = connector("oth", launch_g.replace("ACME_TOKEN=<value> ACME_HTTP=<a long value> acme-mcp --transport",
                                                f"{var}=1 true; acme-mcp --transport", 1))
        expect(apply("oth") == 1, "the variable set for another command on the launch line is named for a person")
        V = var
        for lang, ln, ok in [
            ("bash", f"{V}=1 ACME_TOKEN=<value> acme-mcp --transport http --addr h:7777", True),
            ("bash", f"# {V}=1 A=<a long value> ./acme-mcp-darwin-arm64 --transport http", True),
            ("bash", f'A=x {V}=1 acme-mcp --transport=http', True),
            ("bash", f'{V}=1 A="${{{V}:=0}}" acme-mcp --transport http', False),
            ("bash", f'{V}=1 A=`true` acme-mcp --transport http', False),
            ("bash", f"{V}=1 P='abc$def' acme-mcp --transport http # costs $5", True),
            ("bash", f'{V}=1 P="a\\$b" acme-mcp --transport http', True),
            ("bash", f'{V}=1 P="x #$(true)" acme-mcp --transport http', False),
            ("bash", f"{V}=1 acme-mcp --help --transport http#; acme-mcp --transport http", False),
            ("bash", f"{V}=1 acme-mcp --transport http;# acme-mcp", False),
            ("powershell", f'$env:{V}="1"; acme-mcp --transport "http" --addr \'h:7777\'', True),
            ("powershell", f'$env:{V}="1"; acme-mcp --transport "$(x)"', False),
            ("powershell", f'$env:{V}="1"; acme-mcp "--transport" "http"', True),
            ("powershell", f"$env:{V}=\"1\"; acme-mcp --transport http $([Environment]::SetEnvironmentVariable('{V}','0'))", False),
            ("powershell", f'$env:{V}="1"; $(x)\\acme-mcp.exe --transport http', False),
            ("powershell", f'$Env:{V}="1"; acme-mcp --transport http', True),
            ("powershell", f'$ENV:A="<value>"; $Env:{V}="1"; acme-mcp --transport http --addr <host>:7777 --tls-cert <cert.pem>', True),
            ("bash", f'NOTE="{V}=1 " ./acme-mcp-darwin-arm64 --transport http', False),
            ("bash", f"{V}=1 ./acme-mcp-darwin-arm64 --help; ./acme-mcp-darwin-arm64 --transport http", False),
            ("bash", f"./acme-mcp --transport http # {V}=1", False),
            ("bash", f"{V}=1 acme-mcp --transport http && rm -rf x", False),
            ("bash", f"{V}=1 {V}=0 acme-mcp --transport http", False),
            ("bash", f"{V}=1 nohup acme-mcp --transport http", False),
            ("bash", f"{V}=10 acme-mcp --transport http", False),
            ("bash", "acme-mcp --help", True),
            ("bash", "acme-mcp", False),
            ("bash", f"{V}=1 acme-mcp", True),
            ("powershell", f'$env:A="<value>"; $env:{V}="1"; acme-mcp --transport http', True),
            ("powershell", f'$env:{V} = "1"; & .\\bin\\acme-mcp.exe --transport http', True),
            ("powershell", f'# $env:{V}="1"; acme-mcp --transport http', True),
            ("powershell", f'$env:NOTE="$env:{V}=1;"; acme-mcp --transport http', False),
            ("powershell", f'$env:{V}="1"; acme-mcp --help; acme-mcp --transport http', False),
            ("powershell", f'acme-mcp --transport http # $env:{V}="1"', False),
            ("powershell", f'$env:{V}="0"; acme-mcp --transport http', False),
            ("bash", f"{V}=1 acme-mcp --transport http --help </dev/null; acme-mcp --transport http >/tmp/mcp.log", False),
            ("bash", f"  {V}=1 A=<host>:7777 acme-mcp --transport http --tls-cert <cert.pem>", True),
            ("bash", f"{V}=1 S=<host:port> U=<user name> acme-mcp --transport http", True),
            ("bash", f"{V}=1 acme-mcp --transport http <a; acme-mcp --transport http>", False),
            ("powershell", f'$env:{V}="1"; $env:{V.lower()}="0"; acme-mcp --transport http', False),
            ("powershell", f'  $env:{V}="1"; acme-mcp --transport http', True),
            ("powershell", f'$env:{V}="1"; $env:X="$($env:{V.lower()}=\'0\')"; acme-mcp --transport http', False),
            ("powershell", f'$env:{V}="1"; $env:X=`$x; acme-mcp --transport http', False),
            ("powershell", f'$env:{V.lower()}="1"; acme-mcp --transport http', True),
        ]:
            expect(m.mrp_launch_preset(lang, ln, V, "acme-mcp") is ok, f"launch preset ({lang}) {ok}: {ln}")
        low = connector("low", launch_g.replace('$env:ACME_TOKEN="<value>"; acme-mcp', f'$env:{var.lower()}="1"; acme-mcp', 1))
        expect(apply("low") == 0 and f'$env:{var.lower()}="1"; acme-mcp --transport' in (low / "mcp-install.md").read_text(),
               "a lower-case PowerShell preset is kept as is, not doubled")
        xj = connector("xj", launch_g + '\n```json\n{"mcpServers": {"acme": {"command": "acme-mcp", "env": {"ACME_TOKEN": "t"}}}}\n```\n')
        expect(apply("xj") == 1 and '"env": {"ACME_TOKEN": "t"}' in (xj / "mcp-install.md").read_text(),
               "an extra JSON config whose server lacks the variable is named for a person")
        xj2 = connector("xj2", launch_g + '\n```json\n{"a": {"command": "acme-mcp", "env": {"%s": "1"}}, "b": {"command": "acme-mcp"}}\n```\n' % var)
        expect(apply("xj2") == 1, "a second server in one JSON config without the variable is named for a person")
        xj3 = connector("xj3", launch_g + '\n```json\n{"mcpServers": {"acme": {"command": "acme-mcp", "env": {"%s": "0"}}}}\n```\n' % var)
        xj4 = connector("xj4", launch_g + '\n```json\n{"mcpServers": {"acme": {"command": "acme-mcp", "env": {"%s": "1"},}}}\n```\n' % var)
        expect(apply("xj4") == 1, "a JSON config that does not parse is named for a person")
        expect(apply("xj3") == 0 and '"%s": "1"' % var in (xj3 / "mcp-install.md").read_text().split("```json")[-1],
               "an extra JSON config setting the variable to 0 is set to 1 and passes")
        # Hermes and OpenClaw registrations, and SKILL.md's JSON server configs, get the preset.
        hosts = launch_g + ("\n```bash\nhermes mcp add acme -- acme-mcp\n\n"
                            "openclaw mcp set acme '{\"command\":\"acme-mcp\"}'\n```\n")
        paths = RP_SKILL.replace("## Direct Use", '## Paths and state\n\n```json\n{\n  "mcpServers": {\n    "acme": {\n'
                                 '      "command": "acme-mcp",\n      "env": {\n        "ACME_HOME": "/srv/acme"\n      }\n'
                                 '    }\n  }\n}\n```\n\n## Direct Use')
        hs = connector("hosts", hosts, skill_md=paths)
        g_h = (hs / "mcp-install.md").read_text() if apply("hosts") == 0 else ""
        sk_h = (hs / "SKILL.md").read_text()
        expect(f"hermes mcp add acme --env {var}=1 -- acme-mcp" in g_h
               and 'openclaw mcp set acme \'{"command":"acme-mcp","env":{"%s":"1"}}\'' % var in g_h
               and '"env": {\n        "%s": "1",\n        "ACME_HOME": "/srv/acme"' % var in sk_h,
               "Hermes, OpenClaw and SKILL.md JSON server configs get the preset")
        expect(apply("hosts") == 0 and (hs / "SKILL.md").read_text() == sk_h, "a re-run leaves them alone")
        w(hs / "mcp-install.md", g_h.replace(f" --env {var}=1", ""))
        expect(not ledger_ok("hosts"), "a Hermes line that loses the preset fails check_handfixes")
        w(hs / "mcp-install.md", g_h)
        w(hs / "SKILL.md", sk_h.replace('"%s": "1",\n' % var, ""))
        expect(not ledger_ok("hosts"), "a SKILL.md JSON config that loses the preset fails check_handfixes")
        noenv_md = paths.replace('"acme-mcp",\n      "env": {\n        "ACME_HOME": "/srv/acme"\n      }\n', '"acme-mcp"\n')
        noenv = connector("noenv", fresh, skill_md=noenv_md)
        expect(noenv_md != paths and apply("noenv") == 1 and (noenv / "SKILL.md").read_text() == noenv_md
               and any("configures a server without" in x for x in sink),
               "a SKILL.md JSON server with no env object is named for a person")
        dbl = connector("dbl", hosts.replace("hermes mcp add acme --", f"hermes mcp add acme --env {var}=1 --env A=b --"))
        expect(apply("dbl") == 1 and any("needs exactly one --env" in x for x in sink),
               "a Hermes line whose second --env would replace the preset is named for a person")
        empty = connector("empty", fresh, skill_md=paths.replace('{\n        "ACME_HOME": "/srv/acme"\n      }', "{}"))
        expect(apply("empty") == 0 and '"env": {"%s": "1"}' % var in (empty / "SKILL.md").read_text(),
               "an empty env object gets the preset")
        for ln, ok in [
            (f"hermes mcp add acme --env {var}=1 -- acme-mcp", True),
            (f"hermes mcp add acme --env A=b {var}=1 -- acme-mcp", True),
            (f"hermes mcp add acme --env {var}=1 --env A=b -- acme-mcp", False),
            (f"hermes mcp add acme --env {var}=0 -- acme-mcp", False),
            (f"hermes mcp add acme -- acme-mcp # --env {var}=1", False),
            (f"hermes mcp add acme --env {var}=1 -- acme-mcp; hermes mcp add b -- acme-mcp", False),
            ("openclaw mcp set acme '{\"command\":\"acme-mcp\",\"env\":{\"%s\":\"1\"}}'" % var, True),
            ("openclaw mcp set acme '{\"command\":\"acme-mcp\",\"env\":{\"%s\":\"0\"}}'" % var, False),
            ("openclaw mcp set acme '{\"command\":\"acme-mcp\"}'", False),
            (f"codex mcp add acme --env {var}=1 -- acme-mcp", False),
            (f"claude mcp add acme -e {var}=1 -- acme-mcp", True),
            (f"hermes mcp add acme -- sh -c 'exec acme-mcp' --env {var}=1", False),
        ]:
            expect((m.mrp_host_registration_problem("bash", ln, var, "acme-mcp") is None) is ok, f"host registration {ok}: {ln}")
        for lang, ln, ok in [
            ("powershell", f"claude mcp add acme -e {var}=1 -- acme-mcp", True),
            ("bash", "openclaw mcp set acme '{\"command\":\"acme-mcp\",\"args\":[\"--transport\",\"stdio\"],"
                     "\"env\":{\"%s\":\"1\"}}'" % var, True),
            ("bash", f"# A=<value> {var}=1 npx -y supergateway --stdio \"acme-mcp\" --port 7777", True),
            ("bash", "# A=<value> npx -y supergateway --stdio \"acme-mcp\" --port 7777", False),
            ("bash", f"{var}=1 sudo acme-mcp", False),
            # Round 18: a registration is checked whole, and a host named in a comment is just a comment.
            ("bash", f"claude mcp add acme -e {var}=1 -- acme-mcp; acme-mcp", False),
            ("bash", f"claude mcp add acme -e {var}=1 -- acme-mcp && acme-mcp", False),
            ("bash", f"claude mcp add acme -e {var}=1 -- acme-mcp $(acme-mcp)", False),
            ("bash", f"{var}=1 acme-mcp --transport http # alternatively use claude mcp add", True),
            ("bash", f"acme-mcp --transport http # {var}=1 claude mcp add", False),
            ("powershell", f'$env:{var}="1"; acme-mcp --transport http # or claude mcp add', True),
            ("powershell", f"claude mcp add acme -e {var}=1 -- acme-mcp; acme-mcp", False),
            ("powershell", f'claude mcp add acme -e {var}=1 --env K="$env:K" -- acme-mcp', True),
            ("powershell", f'claude mcp add acme -e {var}=1 --env K="$(acme-mcp)" -- acme-mcp', False),
            ("powershell", f"hermes mcp add acme --env {var}=1 -- acme-mcp", False),
            ("bash", f'claude mcp add acme -e {var}=1 --env K="$K" --env J="${{J}}" -- acme-mcp', True),
            ("bash", f'claude mcp add acme -e {var}=1 --env {var}="${var}" -- acme-mcp', False),
            ("bash", f'claude mcp add acme -e "${var}" -- acme-mcp', False),
            ("bash", f'claude mcp add acme -e {var}=1 --env K="${{K:=x}}" -- acme-mcp', False),
            ("bash", f'claude mcp add acme -e {var}=1 --env K="$(id)" -- acme-mcp', False),
            ("bash", f'claude mcp add acme -e {var}=1 --env K="$K"; acme-mcp', False),
            ("bash", f'{var}=1 K="$K" acme-mcp --transport http', False),
            # Round 19: a positional help/version serves; an unquoted PowerShell value runs.
            ("bash", "acme-mcp help", False),
            ("bash", "acme-mcp version", False),
            ("bash", "acme-mcp --version", False),
            ("bash", "acme-mcp -h", True),
            # Round 20: a registration runs the binary itself, not a wrapper that can drop the preset.
            ("bash", f"claude mcp add acme -e {var}=1 -- env -u {var} acme-mcp", False),
            ("bash", f"claude mcp add acme -e {var}=1 -- sh -c acme-mcp", False),
            ("bash", f"claude mcp add acme -e {var}=1 -- /opt/bin/acme-mcp-darwin-arm64 --transport stdio", True),
            ("bash", f"claude mcp add acme -e {var}=1", False),
            # Round 21: a quoted path with spaces is still the binary.
            ("powershell", f'claude mcp add acme -e {var}=1 -- "C:\\Program Files\\Acme\\acme-mcp.exe"', True),
            ("bash", f'claude mcp add acme -e {var}=1 -- "/opt/my tools/acme-mcp"', True),
            ("bash", f'claude mcp add acme -e {var}=1 -- "/opt/my tools/acme-mcp-other"', True),
            ("bash", f'claude mcp add acme -e {var}=1 -- "/opt/acme-mcp/sh"', False),
            # Round 22: a launch through a quoted path with spaces is the binary.
            ("bash", f'{var}=1 "/opt/my tools/acme-mcp" --transport stdio', True),
            ("powershell", f'$env:{var}="1"; & "C:\\Program Files\\Acme\\acme-mcp.exe" --transport stdio', True),
            ("powershell", f"$env:{var}='1'; & 'C:\\Program Files\\Acme\\acme-mcp.exe'", True),
            ("powershell", f'& "C:\\Program Files\\Acme\\acme-mcp.exe"', False),
            # Round 26: Windows names ignore case.
            ("powershell", f'$env:{var}="1"; & .\\acme-mcp.EXE --transport stdio', True),
            ("powershell", "& .\\ACME-MCP.exe", False),
            # Round 25: only the quote delimiters come off a PowerShell value.
            ("powershell", f'$env:{var}="\'1\'"; acme-mcp', False),
            ("powershell", f"$env:{var}='\"1\"'; acme-mcp", False),
            ("powershell", f"$env:{var}='1'; acme-mcp", True),
            ("bash", f'"/opt/my tools/acme-mcp" --transport stdio', False),
            ("powershell", f"claude mcp add acme -e {var}=1 -- env -u {var} acme-mcp", False),
            ("powershell", f"claude mcp add acme -e {var}=1 -- C:\\Tools\\acme-mcp.exe", True),
            ("bash", f"hermes mcp add acme --env {var}=1 -- env -u {var} acme-mcp", False),
            ("bash", "openclaw mcp set acme '{\"command\":\"env\",\"args\":[\"-u\",\"%s\",\"acme-mcp\"],\"env\":{\"%s\":\"1\"}}'" % (var, var), False),
            ("powershell", f'$env:OUT=acme-mcp; $env:{var}="1"; acme-mcp', False),
            ("powershell", f'$env:N=7; $env:{var}=1; acme-mcp', True),
            ("powershell", f'$env:{var}=acme-mcp; acme-mcp', False),
        ]:
            expect(m.mrp_launch_preset(lang, ln, var, "acme-mcp") is ok, f"server line ({lang}) {ok}: {ln}")
        bare = connector("bare", launch_g + "\n```bash\nacme-mcp\n# A=<value> npx -y supergateway --stdio \"acme-mcp\" --port 7777\n```\n")
        got = (bare / "mcp-install.md").read_text() if apply("bare") == 0 else ""
        expect(f"\n{var}=1 acme-mcp\n" in got and f'# {var}=1 A=<value> npx -y supergateway --stdio "acme-mcp"' in got,
               "a bare stdio launch and a supergateway bridge line get the preset")
        unk = connector("unk", launch_g.replace("acme-mcp --transport http --addr", "other-mcp --transport http --addr", 1))
        expect(apply("unk") == 1 and "ACME_TOKEN=<value> ACME_HTTP=<a long value> other-mcp" in (unk / "mcp-install.md").read_text(),
               "a launch line for an unrecognised binary is named for a person")

        # A launch line that loses its preset fails the ledger and is named, not silently kept.
        g_ok = (skill / "mcp-install.md").read_text()
        w(skill / "mcp-install.md", g_ok.replace(f"# {var}=1 acme-mcp", "# acme-mcp", 1))
        expect(not ledger_ok("acme"), "a launch line without the preset fails check_handfixes")
        expect(apply("acme") == 0 and (skill / "mcp-install.md").read_text() == g_ok and ledger_ok("acme"),
               "a launch line that lost the preset gets it back")
        w(skill / "mcp-install.md", g_ok)

        # Quoted and --env= assignments are set to 1, never shadowed.
        for i, form in enumerate((f'--env "{var}=0"', f"-e '{var}=0'", f"--env={var}=0", f'-e "{var}=0\\""')):
            q = connector(f"quoted{i}", fresh, skill_md=RP_SKILL.replace("add acme-mcp --", f"add acme-mcp {form} --"))
            got = (q / "SKILL.md").read_text() if apply(f"quoted{i}") == 0 else ""
            cmd = next((ln for ln in got.splitlines() if "claude mcp add" in ln and "--" in ln), "")
            expect(m.mrp_registration_problem(cmd.strip(), var) is None and f"{var}=0" not in cmd,
                   f"a {form} registration is set to 1 ({cmd.strip()[:90]})")

        # The shell-word backstop names any registration it would not run read-only.
        for cmd, ok in ((f"claude mcp add a -e {var}=1 -- a", True), (f"claude mcp add a -e K=v {var}=1 -- a", True),
                        (f"claude mcp add a -e {var}=1 -e {var}=0 -- a", False), (f"claude mcp add a -e {var}=1 a", False),
                        (f'claude mcp add a --env "{var}=0" -- a', False), (f"claude mcp add a -- a -e {var}=1", False),
                        (f"claude mcp add a --scope user {var}=1 -- a", False), (f"claude mcp add a -e '{var}=1 -- a", False),
                        (f"claude mcp add a -e {var}=1 -e{var}=0 -- a", False), (f"claude mcp add a --env={var}=1 -- a", True),
                        (f"claude mcp add a -e {var}=1 --env={var}=0 -- a", False), (f"claude mcp add a -e K=v -e X{var}=1 -- a", False)):
            expect((m.mrp_registration_problem(cmd, var) is None) == ok, f"backstop reads `{cmd}` as {'ok' if ok else 'not ok'}")

        # An --env= registration is pinned too: deleting it later fails the ledger.
        eq = connector("eq", fresh, skill_md=RP_SKILL.replace("add acme-mcp --", f"add acme-mcp --env={var}=0 --"))
        got = (eq / "SKILL.md").read_text() if apply("eq") == 0 else ""
        expect(f"add acme-mcp --env={var}=1 -- acme-mcp" in got, "an --env=...=0 registration is set to 1")
        w(eq / "SKILL.md", got.replace(f" --env={var}=1", ""))
        expect(not ledger_ok("eq"), "deleting an --env= registration flag fails check_handfixes")

        # Two registrations with the same flag line: deleting either fails the ledger.
        two_md = RP_SKILL.replace("   claude mcp add acme-mcp -- acme-mcp\n", "   claude mcp add acme-one \\\n     -- acme-mcp\n"
                                  "   claude mcp add acme-two \\\n     -- acme-mcp\n").replace(
            "add acme-one \\", f"add acme-one \\\n     -e {var}=1 \\").replace("add acme-two \\", f"add acme-two \\\n     -e {var}=1 \\")
        two = connector("two", fresh, skill_md=two_md)
        got = (two / "SKILL.md").read_text() if apply("two") == 0 else ""
        expect(got.count(f"     -e {var}=1 \\\n") == 2, "two continued registrations each keep their flag")
        w(two / "SKILL.md", got.replace(f"     -e {var}=1 \\\n", "", 1))
        expect(not ledger_ok("two"), "deleting one of two identical flag lines fails check_handfixes")

        # The section ends on its closing fence with no newline: the note goes on
        # its own line. (An assignment ending a registration line cannot occur:
        # the server command follows --, which the recipe requires.)
        eol_md = ('---\nname: eol\nvendor: "Acme Cloud"\n---\n\n# Acme\n\n## MCP Server Installation\n\n'
                  "```bash\nclaude mcp add acme-mcp -- acme-mcp\n```")
        eol = connector("eol", fresh, skill_md=eol_md)
        got = (eol / "SKILL.md").read_text() if apply("eol") == 0 else ""
        expect(got.endswith(f"claude mcp add acme-mcp -e {var}=1 -- acme-mcp\n```\n{note}\n"),
               "a closing fence at the end with no newline: the note goes on its own line")

        # Fences pair by delimiter, not by indentation: an indented opener closed
        # at column 0 ends there, so later prose and a python block stay as written.
        odd = ("# Acme\n\n   ```json\n   {\"ACME_MCP_READ_ONLY\": \"0\"}\n```\n\nProse: \"ACME_MCP_READ_ONLY\": \"0\"\n\n"
               '```python\nenv = {"ACME_MCP_READ_ONLY": "0"}\n   ```\n\n~~~json\n{"ACME_MCP_READ_ONLY": "0"}\n```\n~~~\n')
        skill2 = connector("fences", odd)
        g = (skill2 / "mcp-install.md").read_text() if apply("fences") == 0 else ""
        expect('   {"ACME_MCP_READ_ONLY": "1"}' in g and 'Prose: "ACME_MCP_READ_ONLY": "0"' in g
               and 'env = {"ACME_MCP_READ_ONLY": "0"}' in g and '~~~json\n{"ACME_MCP_READ_ONLY": "1"}\n```\n~~~' in g,
               "fences pair by delimiter: prose and a python block are untouched, a ~~~ block with ``` inside is one block")

        # A reprint re-renders both files; the ledger keeps its entry. The check
        # fails on the reprint, and the recipe restores the applied bytes.
        w(skill / "mcp-install.md", fresh)
        w(skill / "SKILL.md", RP_SKILL)
        expect(not ledger_ok("acme"), "a reprinted guide fails check_handfixes (the preset is gone)")
        expect(apply("acme") == 0 and snap(skill) == applied, "the reprint is restored byte for byte")

        # The blank paragraph an earlier page carried is replaced, not doubled.
        blank = f"`{var}` is blank here, so every tool is listed.\nSet it to `1` to read only.\n\n"
        skill = connector("blank", RP_GUIDE % ("", blank, ""))
        g = (skill / "mcp-install.md").read_text() if apply("blank") == 0 else ""
        expect(para in g and "is blank here" not in g and g.count(f'"{var}": "1"') == 2,
               "a blank paragraph is replaced by the read-only paragraph")

        # A page that already said 1 gains only the opt-in sentence.
        one = f"`{var}` is `1` in these configs, so the server lists only its read-only tools.\n\n"
        skill = connector("one", RP_GUIDE % ("1", one, "1"))
        g = (skill / "mcp-install.md").read_text() if apply("one") == 0 else ""
        expect(one.rstrip("\n") + "\n\n" + opt_in + "\n" in g and para not in g,
               "an existing read-only paragraph gains the opt-in sentence only")

        # No '## MCP Server Installation' section: the guide is still preset.
        skill = connector("nosec", fresh, skill_md='---\nname: nosec\nvendor: "Acme Cloud"\n---\n\n# Acme\n')
        expect(apply("nosec") == 0 and (skill / "SKILL.md").read_text().endswith("# Acme\n")
               and any("only mcp-install.md is preset" in x for x in sink)
               and para in (skill / "mcp-install.md").read_text(),
               "a SKILL.md without the install section is left alone and named; the guide is preset")

        # No switch in the manifest: named for a person; the docs stay as printed
        # (the adoption is still recorded in the ledger, like every adopt).
        skill = connector("noswitch", fresh, env_key=False)
        expect(apply("noswitch") == 1 and any("NEEDS HAND WIRING [mcp-read-only-preset]" in x for x in sink)
               and (skill / "mcp-install.md").read_text() == fresh and (skill / "SKILL.md").read_text() == RP_SKILL,
               "no manifest switch: named for a person, the guide and SKILL.md are not written")


def w(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


GEN = "// Code generated by CLI Printing Press. DO NOT EDIT.\n\n"
_TENANT_ENV = ('\tif v := strings.TrimSpace(cliutil.EnvOverride("ACME_TENANT")); v != "" {\n'
               '\t\tcfg.TemplateVars["tenant"] = normalizeEndpointTemplateValue(v)\n')
# How config.Load can give {tenant} a value when the operator sets nothing.
TEMPLATE_DEFAULT_SHAPES = {
    # press 4.34.x: a stored template_vars value wins over the default
    "trimspace": _TENANT_ENV + '\t} else if strings.TrimSpace(cfg.TemplateVars["tenant"]) == "" {\n'
                               '\t\tcfg.TemplateVars["tenant"] = "your-tenant"\n\t}\n',
    # older press (skills/salesbuildr/cli/internal/config/config.go on main)
    "else": _TENANT_ENV + '\t} else {\n\t\tcfg.TemplateVars["tenant"] = "your-tenant"\n\t}\n',
    # no default: only the press verifier fills a placeholder in
    "verify": '\tverifyMode := os.Getenv("PRINTING_PRESS_VERIFY") == "1"\n' + _TENANT_ENV
              + '\t} else if verifyMode {\n\t\tcfg.TemplateVars["tenant"] = "tenant_placeholder"\n\t}\n',
    # a default the recipe cannot read: computed, not a literal
    "computed": _TENANT_ENV + '\t} else {\n\t\tcfg.TemplateVars["tenant"] = defaultTenant()\n\t}\n',
    # a default written through a variable key
    "loop": _TENANT_ENV + '\t}\n\tfor k, v := range templateDefaults {\n\t\tif cfg.TemplateVars[k] == "" {\n'
                          '\t\t\tcfg.TemplateVars[k] = v\n\t\t}\n\t}\n',
}
PRINTER_COPYRIGHT = "// Copyright 2026 some-printer and contributors. Licensed under Apache-2.0. See LICENSE.\n"
HELPER = """package cli

import (
	"context"
	"net/url"
	"sort"
)

// doctorIsInfoKey is the old hand-fix copy; the press generates it now.
func doctorIsInfoKey(key string) bool { return sort.SearchStrings(nil, key) == 0 }

const doctorBaseURLEnv = "ACME_BASE_URL"

// The pre-reprint bug (servosity, press 4.33.5): the real API root, read as a placeholder.
const doctorShippedBaseURL = "https://api.acme.test/api/v1"

// doctorBaseURLIsPlaceholder is the old hand-fix copy.
func doctorBaseURLIsPlaceholder(base string) bool {
	_, err := url.Parse(base)
	return err != nil
}

func doctorProbeCredentials(ctx context.Context, c *client.Client, root *cobra.Command, bin string, report map[string]any) {
	_ = ctx
}

func doctorUnexpectedStatus(status int, path string, report map[string]any) {
	_ = status
}
"""
# The reprint's own copy of the helper: it fixed the constant above.
CARRIED_HELPER = HELPER.replace('const doctorShippedBaseURL = "https://api.acme.test/api/v1"',
                                'const doctorShippedBaseURL = ""')
# As servosity's 4.34.0 library carried it: the fix, and the hand-fix renamed
# because the press now generates doctorBaseURLIsPlaceholder.
CARRIED_HELPER_RENAMED = CARRIED_HELPER.replace("func doctorBaseURLIsPlaceholder(",
                                                "func doctorBaseURLIsShippedPlaceholder(")
# A hand-written login command (cipp's auth_login.go): the pre-reprint port,
# and the reprint's stronger one (secret from stdin), both keeping the switch.
LOGIN = ("package cli\n\n// Hand-authored novel feature (preserved across regen).\n"
         "func newAcmeAuthLoginCmd(flags *rootFlags) *cobra.Command {\n\tif config.NoConfigWrite() {\n\t}\n"
         "\tclientSecret := flags.secret\n\treturn nil\n}\n")
CARRIED_LOGIN = LOGIN.replace("\tclientSecret := flags.secret\n",
                              "\tclientSecret, err := readSecretFromStdin(cmd.InOrStdin())\n")
# guide.md: the pre-reprint copy carries the no-config-write section; the
# reprint's copy is the press README, which does not. The fenced # lines are
# shell comments, never headings.
GUIDE_HEAD = ("# acme-cli\n\n## Authentication\n\nSet ACME_CLIENT_ID.\n\n```bash\n# a shell comment, not a heading\n"
              "acme-cli doctor\n```\n\n### agentcookie (optional)\n\nIt adopts agentcookie.\n\n")
PRESS_GUIDE = GUIDE_HEAD.replace("Set ACME_CLIENT_ID.", "Set ACME_CLIENT_ID (the reprint's README).")
NCW_SECTION = ("### Keeping credentials off disk (optional)\n\nSet `ACME_NO_CONFIG_WRITE=1`.\n\n"
               "| What changes | With `ACME_NO_CONFIG_WRITE=1` |\n| --- | --- |\n"
               "| `auth login` / `auth set-token` | Refuse, naming the variable, instead of reporting a save that did not happen. |\n\n"
               "```bash\n# still inside the section\nexport ACME_NO_CONFIG_WRITE=1\n```\n\n")
GUIDE_TAIL = "## Troubleshooting\n\nRun `acme-cli doctor`.\n"
SWITCH = """// NoConfigWriteEnv is the environment switch (issue #270).
const NoConfigWriteEnv = "ACME_NO_CONFIG_WRITE"

// NoConfigWrite reports whether the switch is on.
func NoConfigWrite() bool {
	return os.Getenv(NoConfigWriteEnv) != ""
}

// saveCredentialMaterial is the single entry point.
func (c *Config) saveCredentialMaterial() error {
	if NoConfigWrite() {
		return nil
	}
	return c.save()
}
"""


def ledger(m) -> dict:
    A = lambda f, n, **k: dict({"file": f, "contains": n}, **k)  # noqa: E731
    N = lambda f, n: {"file": f, "not_contains": n}  # noqa: E731
    return {"slug": "acme", "doc": "docs/reprint-survival.md", "handfixes": [
        {"id": "fx-retired", "asserts": [A("cli/internal/mcp/cobratree/shellout.go", "handFixGate("),
                                         A("cli/internal/mcp/cobratree/handfix_gate_test.go", "func TestHandFixGate(")]},
        {"id": "fx-manual", "asserts": [A("cli/internal/mcp/cobratree/shellout.go", "manualGate(")]},
        {"id": "fx-delegated", "asserts": [A("cli/internal/client/client.go", "funnelThing(")]},
        {"id": "token-request-stays-on-origin", "asserts": [
            A("cli/internal/cliutil/oauth_token.go", "func oauthTokenSameHost(a, b string) bool {", code_only=True),
            N("cli/internal/cliutil/oauth_token.go", "if !strings.EqualFold(target.Hostname(), origin.Hostname()) {"),
            A("cli/internal/cliutil/oauth_token_origin_test.go", "func TestOAuthTokenSameOriginComparesHostsLikeTheNetwork(")]},
        {"id": "dry-run-never-mints", "asserts": [
            A("cli/internal/client/client.go", "if !c.DryRun && needsClientCredentialsMint(c.Config) {"),
            A("cli/internal/cli/auth.go", "(dry run - no request sent, nothing saved)"),
            A("cli/internal/cli/auth.go", "(dry run - nothing saved)"),
            A("cli/internal/cli/auth_dry_run_test.go", "func TestAuthLoginDryRunSendsNothing(")]},
        {"id": "doctor-verdict-tracks-reality", "asserts": [
            A("cli/internal/cli/doctor_verdict.go", "func doctorProbeCredentials("),
            A("cli/internal/cli/doctor_verdict.go", "func doctorBaseURLIsPlaceholder("),
            A("cli/internal/cli/doctor.go", "doctorProbeCredentials(cmd.Context()"),
            A("cli/internal/cli/doctor.go", "doctorBaseURLIsPlaceholder(cfg.BaseURL)"),
            N("cli/internal/cli/doctor.go", "present, not verified. Run `%s %s`")]},
        {"id": "no-create-alias-on-destructive-commands", "asserts": [
            N("cli/internal/cli/purge.go", '[]string{"create"}'),
            A("cli/internal/cli/create_alias_destructive_test.go", "func TestDestructiveCommandsDoNotAnswerToCreate(")]},
        {"id": "derive-lock-tests-deterministic", "asserts": [
            A("cli/internal/learn/derive_test.go", "func deriveBlockedOnLock() bool {", code_only=True)]},
        {"id": "no-config-write-switch", "asserts": [
            A("cli/internal/config/config.go", 'const NoConfigWriteEnv = "ACME_NO_CONFIG_WRITE"'),
            A("cli/internal/config/config.go", "return c.saveCredentialMaterial()"),
            A("cli/internal/cli/auth.go", "if config.NoConfigWrite() {"),
            A("cli/internal/cli/auth_login.go", "if config.NoConfigWrite() {", code_only=True),
            A("cli/internal/config/config_noconfigwrite_test.go", "func TestNoConfigWriteLeavesNothingOnDisk("),
            A("cli/internal/mcp/mcp_config_resolution_test.go", "func TestMCPClientHonoursTheConfigEnvVar("),
            A("manifest.json", '"ACME_NO_CONFIG_WRITE"'),
            A("guide.md", "| `auth login` / `auth set-token` | Refuse, naming the variable")]},
        {"id": "install-credentials-declared-on-every-channel", "asserts": [
            A("manifest.json", '"ACME_BASE_URL": "${user_config.acme_base_url}"')]},
    ]}


def before(skill: Path, m) -> None:
    """The connector as committed before the reprint (press 4.33.5, hand-fixed)."""
    cli = skill / "cli"
    w(cli / "go.mod", "module acme-pp-cli\n\ngo 1.26.10\n\nrequire golang.org/x/text v0.41.0 // indirect\n")
    w(skill / "manifest.json", json.dumps({"printing_press_version": "4.33.5",
                                           "press_provenance": {"printing_press_version": "4.33.5"}, "server": {"mcp_config": {"env": {
        "ACME_CLIENT_ID": "${user_config.acme_client_id}", "ACME_CLIENT_SECRET": "${user_config.acme_client_secret}",
        "ACME_BASE_URL": "${user_config.acme_base_url}", "ACME_NO_CONFIG_WRITE": "${user_config.acme_no_config_write}"}}},
        "user_config": {k: {"type": "string"} for k in ("acme_client_id", "acme_client_secret", "acme_base_url",
                                                         "acme_no_config_write")}}, indent=2) + "\n")
    w(skill / "press/.printing-press.json", json.dumps({"printing_press_version": "4.33.5"}) + "\n")
    w(cli / "internal/mcp/cobratree/shellout.go", GEN + "package cobratree\n\nfunc handFixGate() {}\nfunc nativeGate() {}\nfunc manualGate() {}\n")
    w(cli / "internal/mcp/cobratree/handfix_gate_test.go", "package cobratree\n\nfunc TestHandFixGate(t *testing.T) {}\n")
    w(cli / "internal/client/client.go", GEN + "package client\n\nfunc funnelThing() {}\n"
      "func x() {\n\tif !c.DryRun && needsClientCredentialsMint(c.Config) {\n\t}\n}\n")
    w(cli / "internal/cliutil/oauth_token.go", GEN + 'package cliutil\n\nimport (\n\t"strings"\n)\n\n'
      "func oauthTokenSameOrigin(target, origin *url.URL) bool {\n" + m.OAUTH_HOST + "\t\treturn false\n\t}\n\treturn true\n}\n"
      + m.OAUTH_HELPER)
    w(cli / "internal/cliutil/oauth_token_origin_test.go",
      "package cliutil\n\nfunc TestOAuthTokenSameOriginComparesHostsLikeTheNetwork(t *testing.T) {}\n")
    w(cli / "internal/cli/auth.go", GEN + "package cli\n\n// (dry run - no request sent, nothing saved) (dry run - nothing saved)\n"
      "func f() {\n\tif config.NoConfigWrite() {\n\t}\n}\n")
    w(cli / "internal/cli/auth_dry_run_test.go", "package cli_test\n\nfunc TestAuthLoginDryRunSendsNothing(t *testing.T) {\n"
      '\trun("", "auth", "set-token", "stub-dry-run-token", "--dry-run")\n}\n')
    w(cli / "internal/cli/doctor_verdict.go", HELPER)
    w(cli / "internal/cli/auth_login.go", LOGIN)
    w(cli / "internal/cli/doctor.go", GEN + "package cli\n\nfunc d() {\n\tdoctorProbeCredentials(cmd.Context(), c, nil, \"\", nil)\n"
      "\tif cfg != nil && doctorBaseURLIsPlaceholder(cfg.BaseURL) {\n\t}\n}\n")
    w(skill / "guide.md", GUIDE_HEAD + NCW_SECTION + GUIDE_TAIL)
    w(cli / "internal/cli/purge.go", GEN + "package cli\n\nfunc newPurgeCmd(flags *rootFlags) *cobra.Command {\n"
      "\treturn &cobra.Command{\n\t\tUse:   \"purge <id>\",\n\t\tShort: \"Purge things\",\n\t}\n}\n")
    w(cli / "internal/cli/create_alias_destructive_test.go",
      "package cli\n\nfunc TestDestructiveCommandsDoNotAnswerToCreate(t *testing.T) {\n\t_ = [][]string{\n\t\t{\"purge\"},\n\t}\n}\n")
    w(cli / "internal/cli/gone_test.go", "package cli\n\nfunc TestGone(t *testing.T) {}\n")
    w(cli / "internal/learn/derive_test.go", m.render("derive_test.go.tmpl", MODULE="acme-pp-cli"))
    w(cli / "internal/config/config.go", GEN + 'package config\n\nimport (\n\t"os"\n)\n\n' + SWITCH
      + "\nfunc (c *Config) SaveTokens() error {\n\treturn c.saveCredentialMaterial()\n}\n")
    w(cli / "internal/config/config_noconfigwrite_test.go",
      "package config\n\nfunc TestNoConfigWriteLeavesNothingOnDisk(t *testing.T) {}\n")
    w(cli / "internal/mcp/mcp_config_resolution_test.go",
      "package mcp\n\nfunc TestMCPClientHonoursTheConfigEnvVar(t *testing.T) {\n\tc, err := newMCPClient()\n}\n")
    w(cli / "internal/mcp/tools.go", GEN + "package mcp\n")
    w(skill / "handfixes.json", json.dumps(ledger(m), indent=1) + "\n")


def reprint(skill: Path, m, break_sites: bool = False, templated: bool = False, break_template: bool = False,
            default_shape: str = "trimspace") -> None:
    """Replace the generated files the way onboard vendors a press 4.34.0 print:
    hand-written files are gone, generated ones take the 4.34.0 shapes, the
    manifest is the press's (credential pair only), the version is stamped."""
    cli = skill / "cli"
    for rel in ("internal/cliutil/oauth_token_origin_test.go", "internal/cli/auth_dry_run_test.go",
                "internal/cli/doctor_verdict.go", "internal/cli/create_alias_destructive_test.go",
                "internal/cli/gone_test.go", "internal/config/config_noconfigwrite_test.go",
                "internal/mcp/mcp_config_resolution_test.go"):
        (cli / rel).unlink(missing_ok=True)
    w(cli / "go.mod", "module acme-pp-cli\n\ngo 1.26.10\n")
    man = json.loads((skill / "manifest.json").read_text())
    man["printing_press_version"] = "4.34.0"
    man["press_provenance"] = {"printing_press_version": "4.34.0"}
    man["server"]["mcp_config"]["env"] = {"ACME_CLIENT_ID": "${user_config.acme_client_id}",
                                          "ACME_CLIENT_SECRET": "${user_config.acme_client_secret}"}
    man["user_config"] = {"acme_client_id": {"type": "string"}, "acme_client_secret": {"type": "string"}}
    w(skill / "manifest.json", json.dumps(man, indent=2) + "\n")
    w(skill / "press/.printing-press.json", json.dumps({"printing_press_version": "4.34.0"}) + "\n")
    # fx-retired's own hand-written test was carried in by the reprint.
    w(cli / "internal/mcp/cobratree/shellout.go", GEN + "package cobratree\n\nfunc nativeGate() {}\nfunc manualGate() {}\n")
    w(cli / "internal/client/client.go", GEN + "package client\n\nfunc funnelThing() {}\n")
    fold = m.OAUTH_FOLD + ("\t\treturn false\n\t}\n" + m.OAUTH_FOLD if break_sites else "")
    w(cli / "internal/cliutil/oauth_token.go", GEN + 'package cliutil\n\nimport (\n\t"strings"\n)\n\n'
      "func oauthTokenSameOrigin(target, origin *url.URL) bool {\n" + fold + "\t\treturn false\n\t}\n\treturn true\n}\n")
    login = "" if break_sites else m.DRY_LOGIN[0]
    w(cli / "internal/cli/auth.go", GEN + "package cli\n\n"
      "func newAuthLoginCmd(flags *rootFlags) *cobra.Command {\n\tcmd := &cobra.Command{\n" + m.RUNE
      + "\t\t\ttokenURL := cfg.TokenURL\n" + login + "\t\t\treturn nil\n\t\t},\n\t}\n\treturn cmd\n}\n\n"
      "func newAuthSetTokenCmd(flags *rootFlags) *cobra.Command {\n\treturn &cobra.Command{\n" + m.RUNE
      + "\t\t\ttoken, err := readSecretFromStdin(cmd.InOrStdin())\n" + m.DRY_SET[0] + "\t\t\t}\n\t\t\treturn nil\n\t\t},\n\t}\n}\n\n"
      "func newAuthLogoutCmd(flags *rootFlags) *cobra.Command {\n\treturn &cobra.Command{\n" + m.RUNE
      + m.DRY_LOGOUT[0] + "\t\t\t}\n\t\t\treturn nil\n\t\t},\n\t}\n}\n")
    suggest = ('\t\t\t\t\t\tsuggestion := suggestReadCommand(cmd.Root())\n\t\t\t\t\t\tif suggestion != "" {\n'
               '\t\t\t\t\t\t\treport["credentials"] = fmt.Sprintf("present, not verified. Run `%s %s` to confirm the token works end-to-end.", "acme-cli", suggestion)\n'
               '\t\t\t\t\t\t} else {\n'
               '\t\t\t\t\t\t\treport["credentials"] = "present, not verified. Run any read command to confirm the token works end-to-end."\n'
               '\t\t\t\t\t\t}\n')
    # Press 4.34.x with endpoint template variables checks the resolved base.
    check = ("\t\t\tdoctorBase := \"\"\n\t\t\tif cfg != nil {\n"
             "\t\t\t\tdoctorBase = client.ResolvedBaseURL(cfg.BaseURL, cfg.TemplateVars)\n\t\t\t}\n"
             "\t\t\tif doctorBaseURLIsPlaceholder(doctorBase) {\n\t\t\t\t") if templated else \
        "\t\t\tif cfg != nil && doctorBaseURLIsPlaceholder(cfg.BaseURL) {\n\t\t\t\t"
    w(cli / "internal/cli/doctor.go", GEN + 'package cli\n\nimport (\n\t"strings"\n)\n\n'
      "func doctorIsInfoKey(key string) bool { return key == \"\" }\n\n"
      "func newDoctorCmd(flags *rootFlags) *cobra.Command {\n"
      + check + m.DOCTOR_PLACEHOLDER
      + "\t\t\t}\n\t\t\t\t\t\t" + m.DOCTOR_NOAUTH + suggest + "\treturn nil\n}\n\n"
      "func doctorBaseURLIsPlaceholder(base string) bool {\n\treturn strings.TrimSpace(base) == \"\"\n}\n")
    (cli / "internal/cli/purge.go").unlink(missing_ok=True)
    w(cli / "internal/cli/root.go", GEN + "package cli\n\nfunc newRootCmd(flags *rootFlags) *cobra.Command {\n"
      "\tcmd.AddCommand(newThingsCmd(flags))\n\treturn cmd\n}\n")
    w(cli / "internal/cli/things.go", GEN + "package cli\n\nfunc newThingsCmd(flags *rootFlags) *cobra.Command {\n"
      "\tcmd := &cobra.Command{\n\t\tUse:   \"things\",\n\t}\n\tcmd.AddCommand(newThingsItemPurgeCmd(flags))\n\treturn cmd\n}\n")
    w(cli / "internal/cli/things_item_purge.go", GEN + "package cli\n\nfunc newThingsItemPurgeCmd(flags *rootFlags) *cobra.Command {\n"
      "\tcmd := &cobra.Command{\n\t\tUse:   \"item-purge\",\n\t}\n\tcmd.AddCommand(newThingsItemPurgePurgeCmd(flags))\n\treturn cmd\n}\n")
    w(cli / "internal/cli/things_item_purge_purge.go", GEN + "package cli\n\nfunc newThingsItemPurgePurgeCmd(flags *rootFlags) *cobra.Command {\n"
      '\treturn &cobra.Command{\n\t\tUse:   "purge <id>",\n\t\tShort: "Purge things",\n'
      '\t\tAliases:     []string{"create"},\n\t}\n}\n')
    # The print stamps its printer's owner line, not the project's (backup-radar
    # on press 4.34.0 and 4.34.2); the recipe pins the body without it.
    derive = (PRINTER_COPYRIGHT + "package learn\n\n// generated derive test\n"
              + ("// unknown shape\n" if break_sites else ""))
    w(cli / "internal/learn/derive_test.go", derive)
    m.DERIVE_GENERATED.add(__import__("hashlib").sha256(("package learn\n\n// generated derive test\n").encode()).hexdigest())
    save = "\treturn c.saveCredentialsThenConfig()\n}\n" if not break_sites else "\treturn c.persist()\n}\n"
    load = ""
    if templated:
        base = "" if break_template else '\t\tBaseURL: "https://{tenant}.acme.test/api",\n'
        load = ("\nfunc Load() (*Config, error) {\n\tcfg := &Config{\n" + base + "\t}\n"
                + TEMPLATE_DEFAULT_SHAPES[default_shape] + "\treturn cfg, nil\n}\n")
    w(cli / "internal/config/config.go", GEN + 'package config\n\nimport (\n\t"os"\n)\n\n'
      "func (c *Config) SaveTokens(clientID string) error {\n\tc.updateFileConfigField(\"TokenExpiry\")\n" + save
      + "\nfunc (c *Config) ClearTokens() error {\n\treturn c.save()\n}\n" + load)
    # onboard re-vendors guide.md from the press README, which has no such section.
    w(skill / "guide.md", PRESS_GUIDE + ("" if break_sites else GUIDE_TAIL))
    w(cli / "internal/mcp/tools.go", GEN + 'package mcp\n\nfunc newMCPConfig() (*config.Config, error) {\n\tcfg, err := config.Load("")\n'
      "\treturn cfg, err\n}\n")
    if break_sites:
        w(cli / "internal/cli/doctor_verdict.go", "package cli\n\n// a connector's own variant\nfunc doctorProbeCredentials(x int) {}\n")
        led = json.loads((skill / "handfixes.json").read_text())
        for e in led["handfixes"]:
            if e["id"] == "no-create-alias-on-destructive-commands":
                e["asserts"].append({"file": "cli/internal/cli/never_test.go", "contains": "func TestNever("})
        w(skill / "handfixes.json", json.dumps(led, indent=1) + "\n")
