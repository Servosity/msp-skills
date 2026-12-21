#!/usr/bin/env python3
"""Scope, attribution and verdict for tools/maintainer/verify_all.sh.

verify_all.sh is the local "would CI pass?" check. Before 2026-10-21 it ignored
every argument, so a one-connector change rebuilt all 84 connectors (22-28
minutes) and a shared /tmp/va.out let two sessions overwrite each other. This
helper does the three parts that need more than shell:

  scope      Which connectors to check. --changed reuses CI's own change-set
             classifier (release_matrix.classify_change), so a change to shared
             machinery checks the whole fleet exactly as CI does, a bot-only
             derived-file change checks nothing, and a Windows-ledger edit
             checks the skills whose exclusions moved. The security gate gets
             its own scope, mirroring security-gate.yml: every slug with any
             changed path under skills/.
  attribute  Whether a failed FLEET-wide check failed for a connector in
             scope. Each output line is attributed by its first location token
             (`[slug]`, `slug:`, `skills/<dir>/...`, `docs/skills/<slug>.md`,
             or any other repo path). A failure that names an in-scope
             connector or a repo-level file blocks. A failure that names only
             connectors outside the scope is listed under out_of_scope_failures
             in the verdict, never dropped. A failure that names nothing
             cannot be attributed and blocks (fail closed).
  verdict    The machine-readable result: checks, verdict, seconds, head and
             base SHAs, scope, out_of_scope_failures.
  cgo-context  Whether turning cgo on changes what Go compiles for the target
             in GOOS/GOARCH: every file list `go list -deps -test` reports, for
             the module's packages and every non-standard dependency. A check
             that ran with cgo off speaks for a cgo-on CI job only when nothing
             differs.
  path-collisions  Committed or working-tree paths that a case-insensitive or
             normalization-insensitive disk (macOS, Windows) folds into one.

    python3 tools/maintainer/verify_scope.py scope [--slug S]... [--changed] [--base REF]
    python3 tools/maintainer/verify_scope.py attribute --scope FILE --log FILE
    python3 tools/maintainer/verify_scope.py verdict --scope FILE --records FILE --out FILE
    python3 tools/maintainer/verify_scope.py cgo-context --dir skills/<dir>/cli
    python3 tools/maintainer/verify_scope.py path-collisions
    python3 tools/maintainer/verify_scope.py --self-test
"""

from __future__ import annotations

import argparse
import datetime as _dt
import json
import os
import re
import subprocess
import sys
import unicodedata
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import registry  # noqa: E402  (local tools/ module)
import release_matrix  # noqa: E402  (local tools/ module: CI's change-set classifier)

ROOT = registry.ROOT
DIR_RE = re.compile(r"\A[a-z0-9][a-z0-9-]*\Z")  # security-gate.yml's slug charset
# security-gate.yml's Scope step FAILS a PR that edits the gate's own logic,
# before it scans anything (it cannot approve itself). Read from the workflow
# so the two never drift; the list is the fallback, and --self-test asserts
# the workflow still declares it.
GATE_LOGIC_FALLBACK = (
    "tools/maintainer/check_security_gate.py", ".semgrep.yml", ".github/workflows/security-gate.yml",
    ".github/workflows/release.yml", ".github/CODEOWNERS", ".github/zizmor.yml", ".gitleaks.toml",
)


def gate_logic_re() -> re.Pattern:
    try:
        text = (ROOT / ".github/workflows/security-gate.yml").read_text(encoding="utf-8")
        # The scope step's Python: logic = re.compile(r"..." r"...", re.S)
        m = re.search(r'logic = re\.compile\(((?:\s*r"[^"\n]*")+)', text)
        if m:
            return re.compile("".join(re.findall(r'r"([^"\n]*)"', m.group(1))), re.S)
        m = re.search(r"grep -qE '(\^\(tools/maintainer/check_security_gate[^']*\)\$)'", text)  # before #421
        if m:
            return re.compile(m.group(1))
    except (OSError, re.error):
        pass
    return re.compile("^(" + "|".join(re.escape(p) for p in GATE_LOGIC_FALLBACK) + ")$")


def _git(*args: str) -> tuple[int, str]:
    p = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, text=True)
    return p.returncode, p.stdout.strip()


def _rev(ref: str) -> str | None:
    rc, out = _git("rev-parse", "--verify", "--quiet", f"{ref}^{{commit}}")
    return out if rc == 0 and out else None


def skill_dirs() -> list[str]:
    return sorted(p.name for p in (ROOT / "skills").iterdir() if p.is_dir() and not p.name.startswith("."))


def connectors() -> dict[str, str]:
    """CI's build matrix, read from the function ci.yml's prepare job uses
    (release_matrix.skill_entries): slug -> the folder under skills/ its row
    builds. Never filtered by what is on disk: a row whose module is missing
    fails in CI, and fails here."""
    return {e["name"]: e["dir"].split("/")[1] for e in release_matrix.skill_entries(with_assets=False)}


def _aliases(names: set[str]) -> set[str]:
    """A skill is named by its registry slug in some outputs and by its
    directory in others; carry both."""
    out = set(names)
    for slug in registry.skills():
        d = registry.source_dir(slug)
        if slug in names or d in names:
            out |= {slug, d}
    return out


def _touched_dirs(files: list[str]) -> set[str]:
    return {f.split("/")[1] for f in files if f.startswith("skills/") and f.count("/") >= 2}


def resolve_scope(slugs: list[str], changed: bool, base: str) -> dict:
    conn = connectors()
    reg = registry.skills()
    dirs = set(skill_dirs())
    for s in slugs:
        if s not in reg and s not in dirs:
            raise SystemExit(f"verify_scope: unknown skill {s!r} (not in tools/maintainer/skills.json "
                             "and no skills/<dir> of that name)")
    head = _rev("HEAD")
    base_sha = _rev(base)
    mb = None
    if base_sha:
        rc, out = _git("merge-base", base_sha, "HEAD")
        mb = out if rc == 0 and out else None
    rc, porcelain = _git("status", "--porcelain", "--untracked-files=normal")
    dirty = rc != 0 or bool(porcelain)
    snapshot = None
    if os.environ.get("VERIFY_ALL_REAL_HEAD"):
        # verify_all.sh runs on a clean checkout of the commit `git add -A`
        # would make; report the developer's own HEAD, and whether that
        # commit carries uncommitted changes.
        snapshot, head = head, os.environ["VERIFY_ALL_REAL_HEAD"]
        dirty = dirty or os.environ.get("VERIFY_ALL_DIRTY") == "1"
    notes: list[str] = []
    if not base_sha:
        notes.append(f"base {base!r} does not resolve; base-relative checks report it")

    mode = "full" if not slugs and not changed else ("changed" if changed and not slugs else
                                                     "slug" if slugs and not changed else "slug+changed")
    full_fleet = mode == "full"
    reason = "no arguments: the full fleet (today's behavior)" if full_fleet else ""
    picked: set[str] = set()      # connector slugs for the per-connector checks
    touched: set[str] = set()     # skill dirs the change or the caller named
    files: list[str] = []

    for s in slugs:
        d = registry.source_dir(s) if s in reg else s
        touched.add(d)
        for cs, cd in conn.items():
            if cs == s or cd == s:
                picked.add(cs)
    cs = release_matrix.change_set(base, worktree=True) if base_sha else None
    if cs is not None:
        rx = gate_logic_re()
        gate_logic = sorted(f for f in cs[1] if rx.match(f))
    else:
        gate_logic = []
    if changed or full_fleet:
        if cs is None:
            if changed:
                full_fleet = True
                reason = (f"--changed: no change set against {base!r} could be computed; "
                          "FULL fleet (fail open, as CI does)")
        else:
            mb, files = cs
            touched |= _touched_dirs(files)
            if changed:
                why: list[str] = []
                rows = release_matrix.classify_change(mb, files, new_rev=None, reasons=why)
                if rows is None:
                    full_fleet = True
                    reason = "--changed: " + (why[0] if why else "CI's classifier chose the FULL matrix")
                else:
                    picked |= {s for s in conn if s in rows or conn[s] in rows}
                    reason = (reason + "; " if reason else "") + (
                        f"--changed: CI's classifier selected {len(rows & set(conn))} connector row(s) "
                        f"from {len(files)} changed file(s)")
    branch_dirs = _touched_dirs(cs[1]) if cs is not None else set()
    if full_fleet:
        picked = set(conn)
    if slugs and not reason:
        reason = f"--slug: {', '.join(sorted(slugs))}"
    # The security gate's scope is the BRANCH diff, whatever build scope was
    # asked for: security-gate.yml scans every slug the PR touches.
    security = sorted(d for d in (touched | branch_dirs) if DIR_RE.match(d) and d in dirs)
    affected = set(dirs) if full_fleet else _aliases(touched | {conn[s] for s in picked} | picked)
    return {
        "schema": 1,
        "mode": mode,
        "base_ref": base,
        "base_sha": base_sha,
        "merge_base": mb,
        "head_sha": head,
        "dirty": dirty,
        "snapshot_sha": snapshot,
        # Without a change set, which files the branch changes (and so what
        # security-gate.yml would scan or refuse) is unknown: verify_all fails.
        "change_set_known": cs is not None,
        "full_fleet": full_fleet,
        "reason": reason,
        "notes": notes,
        "connectors": sorted(picked),
        "connector_dirs": {s: conn[s] for s in sorted(picked)},
        "touched": sorted(touched),
        "security_gate_slugs": security,
        "affected": sorted(affected),
        "changed_files": len(files),
        # The branch's changed paths (None when unknown): what the scoped
        # profile's self-test and per-slug choices are made from.
        "changed_paths": cs[1] if cs is not None else None,
        "gate_logic_changed": gate_logic,
    }


# --------------------------------------------------------------------------- #
# Attribution of a failed fleet-wide check
# --------------------------------------------------------------------------- #

# A location: a repo path (top-level folder prefix, or a file name with a known
# extension, or an extensionless file the checks name: NOTICE, LICENSE,
# Makefile, a git hook).
_EXT = r"md|json|ya?ml|sh|ps1|py|txt|toml|go|mod|sum|html|png|jpe?g|gif|webp|mp4|svg|xml|csv|mcpb"
_PATH = re.compile(r"(?<![\w/.-])((?:skills|tools|docs|assets|scripts|\.github|\.claude-plugin)/[\w./@+-]*[\w@+-]"
                   rf"|(?:[\w.-]+/)*[\w-][\w.-]*\.(?:{_EXT})|(?:[\w.-]+/)*(?:NOTICE|LICENSE|Makefile))"
                   r"(?::\d+)?(?![\w])")
# A diagnostic that STARTS with its source: grep-style `path:line:` (any path,
# dotfiles included: `.gitignore:197:`), or a dotfile path.
_GREP_LOC = re.compile(r"^([^:\n]+?):\d+(?::|\s|$)")   # spaces allowed: `Release Notes.md:1:`
_DOT_LOC = re.compile(r"^(\.[A-Za-z][\w.-]*(?:/[\w.@+-]+)*)(?::|\s|$)")
# `Release Notes.md: ...` or `README (/abs/README.md): ...` - a leading source
# that carries spaces, recognised by ending in a file extension right before
# the first ": " (so `Expected in NOTICE/LICENSE:` is not one).
_COLON_LOC = re.compile(rf"^([^:\n]*\.(?:{_EXT})\)?)(?::\s|:$)")
_BRACKET = re.compile(r"\[([a-z0-9_][a-z0-9-]*)\]")
_MARKERS = re.compile(r"^\s*(?:(?:[-*]|FAIL:?|WARN:?|ERROR:?|\[BLOCK\]|R\d+)\s+)*")  # R1: install-docs rule id
_LEAD = re.compile(r"([a-z0-9_][a-z0-9-]*):\s")
# Complete lines that carry no finding: the headers and verdict lines the
# fleet checks print (each taken from a real failing run). Anything else with
# no location is UNKNOWN, and an unknown line blocks.
_BOILERPLATE = re.compile("|".join((
    r"^\s*$",
    r"^==> \d+\. .+$",                                         # ci_guards section headers
    r"^\s*hint: .+$",                                          # ci_guards explanations
    r"^(?:All CI guards passed\.|CI guards FAILED\. Fix the items above\.)$",
    r"^[A-Z][A-Za-z -]* check FAILED:$",                       # Skill contract / Markdown local-link / ...
    r"^check_[a-z_]+ FAILED:$",
    r"^check_[a-z_]+: FAIL$",
    r"^FAIL: manifest env schema does not match .*\(\d+ finding\(s\) across \d+ skill\(s\)\):$",
    r"^FAIL: hand-fix ledger regressions \(.*\):$",
    r"^FAIL: \d+ finding\(s\) - a copyright line is not the project's\.$",
    r"^\s*Expected in (?:Go|NOTICE/LICENSE): .+$",               # copyright's expected-line header
    r"^\d+ finding\(s\)\. .+$",                                # check_install_docs summary
    r"^check_cli_claims FAILED: \d+ finding\(s\)\.$",
    r"^\s*NOTE: .+$",
)))
# Remediation text the checks print AFTER their findings. From the first such
# line on, a line with no location is part of the trailer, not a finding.
_TRAILER = re.compile(r"^\s*(?:Fix:|See |Remove the marker|Banned terms:|Generate them|"
                      r"The MCP Registry answers|Contributor credit belongs|An UNREADABLE finding)")
_TRUNCATED = re.compile(r"\.\.\.\s*(?:and\s+)?\d+\s+more|\band \d+ more\b")
_ASSET_KINDS = ("social", "video")


def _skill_of(path: str) -> str | None:
    parts = path.split("/")
    if len(parts) >= 3 and parts[0] == "skills":
        return parts[1]
    if len(parts) == 3 and parts[0] == "docs" and parts[1] == "skills":
        return parts[2].rsplit(".", 1)[0].split(":", 1)[0]
    if len(parts) >= 5 and parts[:2] == ["docs", "assets"] and parts[2] in _ASSET_KINDS:
        return parts[3]   # docs/assets/social/<slug>/..., docs/assets/video/<slug>/...
    return None


def _location(path: str) -> tuple[str, str | None]:
    who = _skill_of(path.split(":", 1)[0])
    return ("skill", who) if who else ("repo", None)


def classify_line(line: str, known: set[str], affected: set[str]) -> tuple[str, str | None]:
    """("skill", name), ("repo", None), ("blank", None) or ("unknown", None).

    The SOURCE location wins: a line that starts with a path is about that
    path, whatever its message mentions (`skills/zammad/README.md:3: [avanan]
    ...` is zammad's; `README.md: broken link -> skills/avanan/x.md` and
    `.gitignore:197: ... skills/zammad ...` are repo-level). Then a leading
    `[slug]` tag or `slug:`. Then, for a line that starts with prose, the first
    skill path it names ("missing skills/zeta/social.png"). A line that also
    mentions an IN-SCOPE skill anywhere is that skill's, so a mixed line
    always blocks. A truncation marker ("... and 12 more") is unknown: the
    findings it hides cannot be attributed."""
    line = re.sub(r"(?<![\w.])\./", "", line)
    if _TRUNCATED.search(line):
        return ("unknown", None)
    mentioned = {p for p in (_skill_of(m.group(1)) for m in _PATH.finditer(line)) if p}
    mentioned |= {m.group(1) for m in _BRACKET.finditer(line) if m.group(1) in known}
    hit = sorted(mentioned & affected)
    if hit:
        return ("skill", hit[0])
    body = line[_MARKERS.match(line).end():]
    for rx in (_GREP_LOC, _DOT_LOC, _PATH):
        m = rx.match(body)
        if m:
            return _location(m.group(1))
    m = _BRACKET.match(body)
    if m and m.group(1) in known:
        return ("skill", m.group(1))
    m = _LEAD.match(body)
    if m and m.group(1) in known:
        return ("skill", m.group(1))
    m = _COLON_LOC.match(body)
    if m:
        return _location(m.group(1).strip())
    for pm in _PATH.finditer(body):
        who = _skill_of(pm.group(1))
        if who:
            return ("skill", who)
    if not line.strip():
        return ("blank", None)
    return ("unknown", None)


def attribute_lines(text: str, known: set[str], affected: set[str]) -> list[tuple[str, str | None, str]]:
    """Every line as (kind, who, line), kind one of skill / repo / info /
    unknown. A line with no location is info only when it is recognised
    boilerplate or sits in a remediation trailer."""
    out = []
    trailer = False
    for line in log_lines(text):
        kind, who = classify_line(line, known, affected)
        if kind == "blank":
            kind = "info"
        elif kind == "unknown":
            if _TRAILER.match(line):
                trailer = True
            if not _TRUNCATED.search(line) and (trailer or _BOILERPLATE.match(line)):
                kind = "info"
        out.append((kind, who, line))
    return out


def attribute_line(line: str, known: set[str], affected: set[str] | None = None) -> str | None:
    """One line on its own: the skill it is about, "<repo>", "<unknown>", or
    None for recognised boilerplate (no trailer context)."""
    kind, who, _ = attribute_lines(line, known, affected or set())[0] if line else ("info", None, "")
    return {"skill": who, "repo": "<repo>", "unknown": "<unknown>"}.get(kind)


def attribute(text: str, affected: set[str], known: set[str]) -> dict:
    blocking, other = [], []
    for kind, who, line in attribute_lines(text, known, affected):
        if kind == "info":
            continue
        if kind == "skill" and who not in affected and who in known:
            other.append((who, line))
        else:
            blocking.append(line)
    if blocking or not other:
        why = ("names an in-scope skill, a repo-level file, or a failure it cannot attribute"
               if blocking else "names no file or connector, so it cannot be attributed (fail closed)")
        return {"classification": "blocking", "why": why, "slugs": [], "lines": blocking[:40]}
    return {"classification": "out_of_scope", "why": "every failure names a connector outside the scope",
            "slugs": sorted({w for w, _ in other}), "lines": [ln for _, ln in other][:40]}


def read_log(path: str | Path) -> str:
    """A check's output exactly as written: no newline translation, so a
    carriage return the check printed survives into the comparison."""
    try:
        # surrogateescape: lossless, so two different invalid bytes never
        # compare equal (errors="replace" mapped both to U+FFFD).
        with open(path, encoding="utf-8", errors="surrogateescape", newline="") as fh:
            return fh.read()
    except OSError:
        return ""


def log_lines(text: str) -> list[str]:
    """Split on \\n only (str.splitlines also splits on \\r and friends)."""
    lines = text.split("\n")
    return lines[:-1] if lines and lines[-1] == "" else lines


def _norm(line: str) -> str:
    """Identity, on purpose. The comparison is EXACT: every normalisation
    tried (line numbers, columns, whitespace) erased finding content in some
    format and let a changed failure pass as pre-existing. Exactness costs
    nothing real: a finding's line number moves only when its own file
    changed, and then the failure is plausibly this change's, so it blocks."""
    return line


def lines_pre_existing(head_text: str, base_text: str) -> bool:
    """Every non-blank line of head_text, as a multiset, already in base_text
    (location line numbers ignored). For per-skill checks with no
    attribution of their own."""
    from collections import Counter
    head = Counter(_norm(ln) for ln in log_lines(head_text))
    base = Counter(_norm(ln) for ln in log_lines(base_text))
    return all(base[k] >= n for k, n in head.items())


def pre_existing(head_text: str, base_text: str, affected: set[str], known: set[str]) -> dict:
    """Is a failure that names only out-of-scope connectors ALREADY on the
    base? Attribution alone cannot prove a failure is someone else's: deleting
    a connector's social image from docs/assets/, tightening vocab.json or a
    checker, or removing a file another skill links to all make OTHER
    connectors fail. So the exemption needs proof that does not depend on
    attribution at all: EVERY line the check printed at HEAD (headers,
    findings, continuations, summaries) must already be in the base's output,
    byte for byte, counted as a multiset. Anything new, anywhere, blocks."""
    from collections import Counter

    base = Counter(log_lines(base_text))
    new = []
    for ln in log_lines(head_text):
        if base[ln] > 0:
            base[ln] -= 1
        else:
            new.append(ln)   # blank and whitespace-only lines are lines too
    return {"pre_existing": not new, "new_lines": new[:40]}


def known_names() -> set[str]:
    return set(skill_dirs()) | set(registry.skills())


# --------------------------------------------------------------------------- #
# Verdict
# --------------------------------------------------------------------------- #


def _tail(path: str, n: int = 40) -> list[str]:
    try:
        lines = Path(path).read_text(encoding="utf-8", errors="replace").splitlines()
    except OSError:
        return []
    return lines[-n:]


def build_profile(kind: str, scope: dict, records: list[dict], plan_: dict | None,
                  linux_row: str, windows: str) -> dict:
    """What the run covered, so a SCOPED verdict is never read as a FULL one."""
    st = [r for r in records if r["name"].startswith("self-test ")]
    fleet = {}
    for e, why in ((plan_ or {}).get("fleet") or {}).items():
        name = e.rsplit("/", 1)[-1]
        fleet[name] = ("whole repo (FULL profile)" if kind == "full" else
                       f"whole repo: {why}" if why else
                       "per connector: " + (", ".join(plan_.get("slugs") or []) or "none in scope, skipped"))
    return {
        "kind": kind,
        "equivalent_to_full": kind == "full",
        "ci_is_authority_for": [] if kind == "full" else [
            "the linux/amd64 build row (CI's native runner is the Linux receipt)",
            "every maintainer self-test (CI's guards job runs all of them on every PR)",
            "the fleet-wide checks, whole (CI's guards job)"],
        "self_tests_ran": [r["name"][len("self-test "):] for r in st if r["status"] != "skip"],
        "self_tests_skipped": [r["name"][len("self-test "):] for r in st if r["status"] == "skip"],
        "self_test_reasons": {e.rsplit("/", 1)[-1]: why for e, why in ((plan_ or {}).get("selftests") or {}).items()
                              if why} if kind != "full" else "every self-test (FULL profile)",
        "fleet_checks": fleet,
        # Each skill's own folder only; SCOPED validates the skills in scope.
        "plugin_validate_skills": sorted({r["slug"] for r in records if r["name"] == "plugin validate" and r["slug"]}),
        "connectors": scope.get("connectors") or [],
        "linux_build_row": linux_row,
        "windows_predictors": windows,
    }


def build_verdict(scope: dict, records: list[dict], seconds: float, started: str,
                  known: set[str] | None = None, profile: dict | None = None) -> dict:
    affected = set(scope["affected"])
    known = known_names() if known is None else known
    checks, blocking, out_of_scope = [], [], []
    for r in records:
        c = {"name": r["name"], "kind": r["kind"], "slug": r.get("slug") or None,
             "status": r["status"], "seconds": r["seconds"], "blocking": False}
        if r["status"] == "pass":
            # Reported, not blocking: ledgered Windows failures the lint still
            # sees, and -pp- leaks the ratchet grandfathers. Kept visible.
            known_lines = [ln for ln in _tail(r["log"], 400) if _KNOWN.search(ln)]
            if known_lines:
                c["known_findings"] = known_lines[:40]
        if r["status"] == "out_of_scope":
            # verify_all.sh decided this: the failure names only connectors
            # outside the scope AND the merge base already fails the same way.
            try:
                text = Path(r["log"]).read_text(encoding="utf-8", errors="replace")
            except OSError:
                text = ""
            if scope["full_fleet"]:
                c["status"], c["blocking"] = "fail", True
                c["detail"] = _tail(r["log"])
                blocking.append(r["name"])
            else:
                a = attribute(text, affected, known)
                slugs = a["slugs"] or ([c["slug"]] if c["slug"] else [])
                out_of_scope.append({"check": r["name"], "slugs": slugs,
                                     "lines": a["lines"] if a["slugs"] else _tail(r["log"]),
                                     "pre_existing_on_base": True})
        elif r["status"] == "fail":
            c["blocking"] = True
            if c["blocking"]:
                c["detail"] = _tail(r["log"])
                blocking.append(r["name"] + (f" ({c['slug']})" if c["slug"] and c["slug"] not in r["name"] else ""))
        checks.append(c)
    return {
        "schema": 1,
        "tool": "tools/maintainer/verify_all.sh",
        "verdict": "fail" if blocking else "pass",
        # scoped | full (D1): a scoped pass is not a full one; "profile" says what it left to CI.
        "profile_kind": (profile or {}).get("kind", "full"),
        "profile": profile,
        "started_at": started,
        "finished_at": _dt.datetime.now(_dt.timezone.utc).replace(microsecond=0).isoformat(),
        "seconds": round(seconds, 1),
        "head_sha": scope["head_sha"],
        "dirty": scope["dirty"],
        "snapshot_sha": scope.get("snapshot_sha"),
        "base_ref": scope["base_ref"],
        "base_sha": scope["base_sha"],
        "merge_base": scope["merge_base"],
        "scope": {k: scope.get(k) for k in ("mode", "full_fleet", "reason", "notes", "connectors", "touched",
                                            "security_gate_slugs", "changed_files", "gate_logic_changed")},
        "counts": {s: sum(1 for c in checks if c["status"] == s)
                   for s in ("pass", "fail", "warn", "skip", "out_of_scope")},
        "blocking_failures": blocking,
        "out_of_scope_failures": out_of_scope,
        "checks": checks,
    }


_KNOWN = re.compile(r"\(known Windows failure, ledgered\)|\(pre-existing at base, not blocking\)")


def read_records(path: Path) -> list[dict]:
    out = []
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line.strip():
            continue
        name, kind, slug, status, seconds, log = (line.split("\t") + [""] * 6)[:6]
        try:
            secs = float(seconds)
        except ValueError:
            secs = 0.0
        out.append({"name": name, "kind": kind, "slug": slug, "status": status, "seconds": secs, "log": log})
    return out


# --------------------------------------------------------------------------- #
# The Go the CI security gate runs on
# --------------------------------------------------------------------------- #

_GO_SPEC = re.compile(r"^\s*go-version:\s*[\"']?([0-9]+\.[0-9]+(?:\.[0-9]+)?)[\"']?\s*$", re.M)
_GO_SPEC_ENV = re.compile(r"^\s*go-version:\s*\$\{\{\s*env\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}\s*$", re.M)


def gate_go_spec(text: str | None = None) -> str | None:
    """security-gate.yml's `go-version:` spec: a literal ("1.26", "1.26.10") or
    `${{ env.NAME }}` resolved from the workflow's top-level `env:` block. The
    first go-version line decides; anything else is unknown (None)."""
    if text is None:
        try:
            text = (ROOT / ".github/workflows/security-gate.yml").read_text(encoding="utf-8")
        except OSError:
            return None
    lit, ref = _GO_SPEC.search(text), _GO_SPEC_ENV.search(text)
    if lit and (not ref or lit.start() < ref.start()):
        return lit.group(1)
    if not ref:
        return None
    env = re.search(r"^env:\n((?:[ \t]+.*\n|[ \t]*\n)*)", text, re.M)
    val = env and re.search(rf"^[ \t]+{re.escape(ref.group(1))}:\s*[\"']?([0-9]+\.[0-9]+(?:\.[0-9]+)?)[\"']?\s*(?:#.*)?$",
                            env.group(1), re.M)
    return val.group(1) if val else None


def newest_patch(spec: str, releases: list[dict]) -> str | None:
    """The newest stable goX.Y.Z for spec "X.Y", the way setup-go resolves a
    bare minor: the latest patch release."""
    best: tuple[int, ...] | None = None
    for r in releases:
        v = r.get("version", "") if isinstance(r, dict) else ""
        if not r.get("stable", False) or not v.startswith(f"go{spec}."):
            continue
        try:
            key = tuple(int(x) for x in v[2:].split("."))
        except ValueError:
            continue
        best = key if best is None or key > best else best
    return "go" + ".".join(str(x) for x in best) if best else None


_SETUP_GO_MANIFEST = "https://raw.githubusercontent.com/actions/go-versions/main/versions-manifest.json"
_GO_DEV_INDEX = "https://go.dev/dl/?mode=json&include=all"


_PIN_KEYS = ("SCANNER_GO", "GOSEC_VERSION", "GOVULNCHECK_VERSION", "OSV_SCANNER_VERSION", "SEMGREP_VERSION",
             "GOSEC_SHA256", "GOVULNCHECK_SHA256", "OSV_SCANNER_SHA256")


def scanner_pins(text: str | None = None) -> dict[str, str]:
    """security-gate.yml's scanner pins (its top-level env block), the single
    source both CI and verify_all.sh build the scanners from. Every key must be
    present with a well-formed value, else {} (the caller fails closed)."""
    if text is None:
        try:
            text = (ROOT / ".github/workflows/security-gate.yml").read_text(encoding="utf-8")
        except OSError:
            return {}
    out = {}
    for k in _PIN_KEYS:
        m = re.search(rf'^  {k}:\s*"([^"\n]+)"\s*$', text, re.M)
        ok = m and (re.fullmatch(r"[0-9a-f]{64}", m.group(1)) if k.endswith("SHA256")
                    else re.fullmatch(r"v?[0-9]+(?:\.[0-9]+)*", m.group(1)))
        if not ok:
            return {}
        out[k] = m.group(1)
    return out


def go_releases(path: str | None = None) -> list[dict]:
    """The release index setup-go resolves a version spec against: its own
    manifest (actions/go-versions), else go.dev's, as [{"version": "goX.Y.Z",
    "stable": bool}]; from a file a previous call saved, or fetched. [] when
    neither is reachable."""
    def norm(data: object) -> list[dict]:
        out = []
        for r in data if isinstance(data, list) else []:
            v = r.get("version", "") if isinstance(r, dict) else ""
            if isinstance(v, str) and v:
                out.append({"version": v if v.startswith("go") else "go" + v, "stable": bool(r.get("stable"))})
        return out
    if path:
        try:
            return norm(json.loads(Path(path).read_text(encoding="utf-8")))
        except (OSError, ValueError):
            return []
    import urllib.request
    for url in (_SETUP_GO_MANIFEST, _GO_DEV_INDEX):
        try:
            with urllib.request.urlopen(url, timeout=20) as resp:
                rel = norm(json.load(resp))
        except (OSError, ValueError):
            continue
        if rel:
            return rel
    return []


def setup_go_installs(spec: str, releases: list[dict]) -> str | None:
    """The Go actions/setup-go@v5 installs for a version spec: an exact X.Y.Z
    as written, a bare X.Y as its newest stable patch. The go command then
    selects the toolchain itself (GOTOOLCHAIN=auto: a newer `toolchain` line
    in go.mod or go.work upgrades it), so callers run go with
    GOTOOLCHAIN=<this>+auto, which is that same selection."""
    if re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", spec):
        return "go" + spec
    if re.fullmatch(r"[0-9]+\.[0-9]+", spec):
        return newest_patch(spec, releases)
    return None


_GOMOD_GO = re.compile(r"^go ([0-9]+(?:\.[0-9]+)*)", re.M)  # setup-go's own parse of go-version-file


def ci_go(gomod: str, releases: list[dict]) -> str | None:
    """What CI's build and windows rows install for a connector
    (setup-go `go-version-file: <its go.mod>`, which reads the `go` line only)."""
    try:
        m = _GOMOD_GO.search(Path(gomod).read_text(encoding="utf-8"))
    except OSError:
        return None
    return setup_go_installs(m.group(1), releases) if m else None


def gate_go(releases: list[dict] | None = None) -> str | None:
    """What security-gate.yml's setup-go installs (`go-version: "1.26"`): its
    newest patch. None when the release index is unreachable; the caller then
    fails closed, since which Go CI scans with is unknown."""
    spec = gate_go_spec()
    if not spec:
        return None
    return setup_go_installs(spec, go_releases() if releases is None else releases)


# --------------------------------------------------------------------------- #
# Build contexts and disks
# --------------------------------------------------------------------------- #


def go_list(d: str, cgo: str) -> tuple[dict[str, dict], str]:
    """`go list -e -json -deps -test ./...` in d with CGO_ENABLED=cgo (the rest
    of the environment, GOOS/GOARCH and the toolchain, is the caller's). Every
    package by import path, or an error when go listed nothing."""
    p = subprocess.run(["go", "list", "-e", "-json", "-deps", "-test", "./..."], cwd=d,
                       env=dict(os.environ, CGO_ENABLED=cgo), capture_output=True, text=True)
    pkgs: dict[str, dict] = {}
    dec, s, i = json.JSONDecoder(), p.stdout, 0
    try:
        while True:
            while i < len(s) and s[i].isspace():
                i += 1
            if i >= len(s):
                break
            obj, i = dec.raw_decode(s, i)
            pkgs[obj.get("ImportPath", "")] = obj
    except ValueError:
        return {}, "go list printed unparseable output"
    if not pkgs:
        return {}, (p.stderr.strip() or f"go list exited {p.returncode} and listed no package")
    return pkgs, ""


def build_inputs(pkgs: dict[str, dict]) -> dict[str, dict]:
    """What the compiler is handed per package: every file list go reports
    (each key ending in "Files": Go, cgo, assembly, C, syso, embed, test and
    ignored files, including kinds added later) and any load error. The
    standard library is left out: the same Go release builds it either way and
    its API does not change with cgo."""
    out: dict[str, dict] = {}
    for path, p in pkgs.items():
        if p.get("Standard"):
            continue
        rec = {k: sorted(v) for k, v in p.items() if k.endswith("Files") and isinstance(v, list)}
        rec["Error"] = json.dumps([p.get("Error"), p.get("DepsErrors")], sort_keys=True)
        out[path] = rec
    return out


def context_diff(off: dict[str, dict], on: dict[str, dict]) -> list[str]:
    """Every difference between the two contexts' build inputs, both ways."""
    lines: list[str] = []
    for path in sorted(set(off) | set(on)):
        if path not in on or path not in off:
            lines.append(f"  {path}: built only with cgo {'off' if path not in on else 'on'}")
            continue
        a, b = off[path], on[path]
        for k in sorted(set(a) | set(b)):
            if a.get(k) == b.get(k):
                continue
            if k == "Error":
                lines.append(f"  {path}: loads differently with cgo on and off")
                continue
            for f in sorted(set(b.get(k) or []) - set(a.get(k) or [])):
                lines.append(f"  {path}: {k} {f} only with cgo on")
            for f in sorted(set(a.get(k) or []) - set(b.get(k) or [])):
                lines.append(f"  {path}: {k} {f} only with cgo off")
    return lines


def listing_errors(pkgs: dict[str, dict]) -> list[str]:
    """Packages go could not load completely: a comparison over them proves nothing."""
    out = []
    for path, p in sorted(pkgs.items()):
        for e in [p.get("Error")] + list(p.get("DepsErrors") or []):
            if e:
                out.append(f"  {path}: {e.get('Err', e) if isinstance(e, dict) else e}")
    return out


def cgo_context(d: str) -> int:
    off, err_off = go_list(d, "0")
    on, err_on = go_list(d, "1")
    if err_off or err_on:
        print(err_off or err_on)
        return 2
    errs = listing_errors(off) + listing_errors(on)
    if errs:
        print("go could not load every package, so the two contexts cannot be compared:")
        print("\n".join(sorted(set(errs))))
        return 2
    diff = context_diff(build_inputs(off), build_inputs(on))
    if diff:
        print("turning cgo on changes what Go compiles here:")
        print("\n".join(diff))
        return 1
    print(f"cgo on and cgo off compile the same files ({len(build_inputs(on))} packages)")
    return 0


def ci_gowork(d: str, root: Path = ROOT) -> str:
    """The workspace file Go would use for module folder d in CI's checkout:
    the nearest go.work at or above d inside the repository that is in that
    checkout (committed, or new and not ignored; .gitignore lists go.work), as
    a path relative to the repository root, else "off". A go.work above the repository, or an
    ignored one, is never in CI's checkout, so GOWORK must not discover it."""
    root = root.resolve()
    cur = (root / d).resolve()
    if cur != root and root not in cur.parents:
        return "off"
    while True:
        cand = cur / "go.work"
        if cand.is_file():
            rel = cand.relative_to(root).as_posix()
            p = subprocess.run(["git", "ls-files", "-c", "-o", "--exclude-standard", "--", rel],
                               cwd=root, capture_output=True, text=True)
            if p.returncode != 0:
                raise OSError(f"git ls-files failed: {p.stderr.strip()}")
            if p.stdout.strip():
                return rel
        if cur == root:
            return "off"
        cur = cur.parent



def _fold(p: str) -> str:
    return unicodedata.normalize("NFD", p).casefold()


def path_collisions(paths: list[str]) -> list[list[str]]:
    """Groups of distinct paths (or parent folders) that one folded name
    covers on a case- or normalization-insensitive disk."""
    groups: dict[str, set[str]] = {}
    for p in paths:
        parts = p.split("/")
        for n in range(1, len(parts) + 1):
            pre = "/".join(parts[:n])
            groups.setdefault(_fold(pre), set()).add(pre)
    return sorted(sorted(g) for g in groups.values() if len(g) > 1)


_WIN_RESERVED = ({"AUX", "CON", "CONIN$", "CONOUT$", "NUL", "PRN"}
                 | {f"{d}{n}" for d in ("COM", "LPT") for n in list("123456789") + ["\u00b9", "\u00b2", "\u00b3"]})


def windows_invalid(paths: list[str]) -> list[str]:
    """Paths Git for Windows refuses to check out (its is_valid_win32_path):
    a reserved device name in any component, with or without an extension
    (aux.go, CON, com1.txt), an NTFS alias of .git (git~1), a component
    ending in a space or a dot, or one of
    < > : " | ? * \\ or a control character. CI's Windows job could not
    materialize them, so no copy of its checkout here can either."""
    bad = []
    for p in paths:
        for c in p.split("/"):
            if c in (".", ".."):
                continue
            stem, low = c.split(".", 1)[0].rstrip(" "), c.lower()
            # core.protectNTFS (on by default for Git for Windows): the NTFS
            # aliases of .git are refused too (git~1, .git. , .git::$INDEX_ALLOCATION).
            ntfs_dotgit = low.rstrip(". ") == ".git" or low == "git~1" or low.startswith(".git::$index_allocation")
            if (stem.upper() in _WIN_RESERVED or c.endswith((" ", ".")) or ntfs_dotgit
                    or any(ch in '<>:"|?*\\' or ord(ch) < 32 for ch in c)):
                bad.append(p)
                break
    return bad


# CI's Windows workspace is D:\\a\\msp-skills\\msp-skills\\ (27 characters) and
# Git for Windows keeps core.longpaths off, so a checked-out path stays under
# MAX_PATH (260, its terminator included).
WIN_MAX_REL = 259 - len("D:\\a\\msp-skills\\msp-skills\\")


# Git for Windows creates a folder only below MAX_PATH - 12 (248).
WIN_MAX_REL_DIR = 247 - len("D:\\a\\msp-skills\\msp-skills\\")


def too_long_for_windows(paths: list[str]) -> list[str]:
    def n(x: str) -> int:
        return len(x.encode("utf-16-le")) // 2
    out = []
    for p in paths:
        parts = p.split("/")
        if n(p) > WIN_MAX_REL or any(n("/".join(parts[:k])) > WIN_MAX_REL_DIR for k in range(1, len(parts))):
            out.append(p)
    return out


def _outside(root: Path, base_dir: str, target: str) -> bool:
    """Whether target, read from a file in base_dir, names something outside
    the repository: absolute (POSIX or a Windows drive), or resolving, every
    symlink on the way followed, to a place above the root."""
    if not target or target.startswith(("/", "\\")) or re.match(r"[A-Za-z]:", target):
        return bool(target)
    real_root = os.path.realpath(root)
    real = os.path.realpath(os.path.join(root, base_dir, target))
    return real != real_root and not real.startswith(real_root + os.sep)


def _go_edit_json(path: Path) -> dict | None:
    """go.mod or go.work as Go itself parses it (`go mod|work edit -json`)."""
    sub = "work" if path.name == "go.work" else "mod"
    p = subprocess.run(["go", sub, "edit", "-json", str(path)], capture_output=True, text=True,
                       env=dict(os.environ, GOTOOLCHAIN="local", GOFLAGS=""))
    try:
        return json.loads(p.stdout) if p.returncode == 0 else None
    except ValueError:
        return None


def external_refs(root: Path = ROOT) -> list[str]:
    """Committed content that reaches outside the repository, which a host
    has and CI's fresh checkout does not, so a check here could pass on it.
    Decided on real paths, every symlink followed: a symlink that resolves
    outside; a go.work `use` or a go.mod/go.work directory `replace` (read
    with Go's own parser, through a symlink too), which the host-side
    security gate resolves. What the compilers read (C sources, #cgo flags,
    assembly includes) is checked by isolation instead: in Docker mode every
    compile runs in a container that holds nothing outside the repository.
    It reads the checkout of the commit under test."""
    p = subprocess.run(["git", "ls-tree", "-r", "-z", "HEAD"], cwd=root, capture_output=True)
    if p.returncode != 0:
        raise OSError(f"git ls-tree failed: {p.stderr.decode(errors='replace').strip()}")
    out = []
    for ent in p.stdout.split(b"\0"):
        if not ent:
            continue
        meta, path = ent.split(b"\t", 1)
        mode, _typ, oid = meta.decode().split()
        rel = os.fsdecode(path)
        name = rel.rsplit("/", 1)[-1]
        here = os.path.dirname(rel)
        if mode == "120000" and _outside(root, here, name):
            out.append(f"{rel}: a symlink that resolves outside the repository ({os.path.realpath(root / rel)})")
        elif name in ("go.mod", "go.work"):
            j = _go_edit_json(root / rel)
            if j is None:
                out.append(f"{rel}: Go cannot parse it, so what it points at is unknown")
                continue
            targets = [u.get("DiskPath", "") for u in j.get("Use") or []]
            targets += [r["New"]["Path"] for r in j.get("Replace") or [] if not r.get("New", {}).get("Version")]
            out += [f"{rel}: names {t!r}, outside the repository" for t in targets if _outside(root, here, t)]
    return out


def repo_paths() -> list[str]:
    out: set[str] = set()
    for args in (["ls-tree", "-r", "-z", "--name-only", "HEAD"], ["ls-files", "-z", "-c", "-o", "--exclude-standard"]):
        p = subprocess.run(["git", *args], cwd=ROOT, capture_output=True)
        if p.returncode != 0:
            raise OSError(f"git {' '.join(args)} failed: {p.stderr.decode(errors='replace').strip()}")
        out |= {x.decode("utf-8", "surrogateescape") for x in p.stdout.split(b"\0") if x}
    return sorted(out)


# --------------------------------------------------------------------------- #
# What a change can reach: the scoped profile's self-test and per-slug picks
# --------------------------------------------------------------------------- #
#
# A tool's dependency set is read from the code, never kept by hand, so a new
# tool or a new import is covered without anyone editing a list. From an entry
# (a tool, or a directory such as a Go module) it follows, transitively:
#   - Python imports (ast), resolved next to the importing file and in
#     tools/maintainer (the sys.path every tool sets up);
#   - every path a code file names (Python string constants other than
#     docstrings, the non-comment text of shell, Go and PowerShell): a repo
#     path, or a path relative to the file's own folder, tools/maintainer or
#     .github/workflows. A named directory inside tools/maintainer (a fixture
#     folder, a vendored kit, a Go helper) or .github/workflows brings in every
#     file under it.
# Code (Python, shell, Go, PowerShell, go.mod/go.sum, a shebang script, a
# workflow) is a dependency and is itself followed; a workflow and a
# PowerShell script are read, never run, so they are leaves. Data (JSON, YAML
# outside the workflows, Markdown) is a dependency only with data=True: the
# self-tests prove the code with their own fixtures, and CI runs every one of
# them on every PR, so a data-only change is CI's to catch. Over-reaching is
# safe (a self-test runs that did not need to); only a missed edge is not.

MAINT = "tools/maintainer"
_CODE_SUFFIXES = {".py", ".sh", ".bash", ".go", ".ps1"}
_CODE_NAMES = {"go.mod", "go.sum"}
_LEAF_SUFFIXES = {".ps1", ".yml", ".yaml"}  # read as code, never run by a self-test here
_TOKEN = re.compile(r"[A-Za-z0-9_.@+/-]+")
# A string that is only a path: a folder or a file name with a suffix.
_PATHISH = re.compile(r"[\w.@+-]*(?:/[\w.@+-]*)+|[\w@+-][\w.@+-]*\.[A-Za-z0-9]+")
# A string that runs something: an interpreter or shell builtin at a word start.
_SHELL_CMD = re.compile(r"(?:^|[\s;&|(`])(?:python3?|bash|sh|source|\.|exec|go)\s+[-\w./]")


class _Repo:
    """The repository's files, once: what a reference can resolve to."""

    def __init__(self, paths: list[str] | None = None):
        self.files = set(repo_paths() if paths is None else paths)
        self.dirs: set[str] = set()
        for f in self.files:
            parts = f.split("/")
            for i in range(1, len(parts)):
                self.dirs.add("/".join(parts[:i]))

    def under(self, d: str) -> list[str]:
        return [f for f in self.files if f.startswith(d + "/")]


def _is_code(rel: str) -> bool:
    name = rel.rsplit("/", 1)[-1]
    suffix = Path(name).suffix
    if suffix in _CODE_SUFFIXES or name in _CODE_NAMES:
        return True
    if rel.startswith(".github/workflows/") and suffix in (".yml", ".yaml"):
        return True
    if suffix == "":
        try:
            with open(ROOT / rel, "rb") as fh:
                return fh.read(2) == b"#!"
        except OSError:
            return False
    return False


def _norm_rel(p: str) -> str | None:
    """A repo-relative path for `p` (relative to ROOT), or None outside it."""
    parts: list[str] = []
    for seg in p.split("/"):
        if seg in ("", "."):
            continue
        if seg == "..":
            if not parts:
                return None
            parts.pop()
        else:
            parts.append(seg)
    return "/".join(parts) or None


def _docstrings(tree) -> set[int]:
    import ast
    ids = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
            body = getattr(node, "body", [])
            if body and isinstance(body[0], ast.Expr) and isinstance(body[0].value, ast.Constant) \
                    and isinstance(body[0].value.value, str):
                ids.add(id(body[0].value))
    return ids


def _py_refs(rel: str, text: str) -> tuple[list[str], list[str], list[str]]:
    """(module names imported, string tokens, tokens of literal data tables)
    of a Python file. A file that does not parse yields every token of its
    text (fail toward reaching)."""
    import ast
    try:
        tree = ast.parse(text)
    except (SyntaxError, ValueError):
        return [], _TOKEN.findall(text), []
    mods: list[str] = []
    toks: list[str] = []
    skip = _docstrings(tree)
    # A literal-only collection (a list, tuple, set or dict whose leaves are
    # all constants, every string among them a path) that is NOT handed
    # straight to a call is a data table the code matches against or a
    # self-test's case table (release_matrix's MACHINERY names every tool; a
    # case says which path is machinery), not a file the code runs or reads.
    # An argv carries a word that is not a path ("bash", "--self-test") and is
    # never one. ponytail: a literal list of scripts that a loop then RUNS reads
    # as a table too; none exists today (every such name is also imported or
    # named elsewhere), and the fleet checks' data reads keep tables (data=True).
    def literal(n) -> bool:
        if isinstance(n, ast.Constant):
            # Every string in a table is a path: an argv's "bash" or "--flag" is not.
            return not isinstance(n.value, str) or bool(_PATHISH.fullmatch(n.value))
        if isinstance(n, (ast.List, ast.Tuple, ast.Set)):
            return all(literal(e) for e in n.elts)
        if isinstance(n, ast.Dict):
            return all(k is not None and literal(k) for k in n.keys) and all(literal(v) for v in n.values)
        return False

    argv = {id(a) for n in ast.walk(tree) if isinstance(n, ast.Call) for a in list(n.args) + [k.value for k in n.keywords]}
    tables: set[int] = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.List, ast.Tuple, ast.Set, ast.Dict)) and id(node) not in argv \
                and id(node) not in tables and literal(node):
            n_leaves = 0
            for sub in ast.walk(node):
                tables.add(id(sub))
                n_leaves += isinstance(sub, ast.Constant)
            if n_leaves < 2:
                tables -= {id(sub) for sub in ast.walk(node)}
    table_toks = [n.value.strip() for n in ast.walk(tree) if id(n) in tables and isinstance(n, ast.Constant)
                  and isinstance(n.value, str) and _TOKEN.fullmatch(n.value.strip())]
    skip |= tables
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for a in node.names:
                mods.append(a.name)
        elif isinstance(node, ast.ImportFrom):
            base = ("." * node.level) + (node.module or "")
            mods.append(base)
            for a in node.names:
                mods.append((base + "." if node.module else base) + a.name)
        elif isinstance(node, ast.Constant) and isinstance(node.value, str) and id(node) not in skip:
            # A path the code uses is a whole constant ("x.py", "tools/maintainer/x.py",
            # a Path part, an argv item); a file named inside prose (a message
            # saying "run x.py") is not a dependency.
            v = node.value.strip()
            if v and _TOKEN.fullmatch(v):
                toks.append(v)
            else:
                # A shell command line run through a shell: every token that
                # names a file with a code suffix.
                toks.extend(t for t in _TOKEN.findall(v) if Path(t).suffix in _CODE_SUFFIXES
                            and _SHELL_CMD.search(v))
    return mods, toks, table_toks


def _text_refs(rel: str, text: str) -> list[str]:
    """Tokens of a shell, Go or PowerShell file, full-line comments removed."""
    out = []
    for line in text.splitlines():
        s = line.lstrip()
        if s.startswith("#") and not s.startswith("#!") or s.startswith("//"):
            continue
        out.extend(_TOKEN.findall(line))
    return out


def _resolve_module(name: str, src_dir: str, repo: _Repo) -> list[str]:
    level = len(name) - len(name.lstrip("."))
    parts = [p for p in name.lstrip(".").split(".") if p]
    roots = [src_dir] if level else [src_dir, MAINT]
    out = []
    for r in roots:
        d = r
        for _ in range(max(level - 1, 0)):
            d = d.rsplit("/", 1)[0] if "/" in d else ""
        stem = "/".join([d] + parts) if parts else d
        for cand in (stem + ".py", stem + "/__init__.py"):
            if cand in repo.files:
                out.append(cand)
    return out


def _resolve_token(tok: str, src_dir: str, repo: _Repo) -> list[tuple[str, bool]]:
    """Repo files a token in a code file under src_dir can name, each with
    whether it came in through a named directory (a fixture folder)."""
    tok = tok.strip(".,:;")
    if not tok:
        return []
    cands: dict[str, bool] = {}
    for base in ("", src_dir, MAINT):
        rel = _norm_rel(f"{base}/{tok}" if base else tok)
        if rel is None:
            continue
        if rel in repo.files:
            cands.setdefault(rel, False)
        elif rel in repo.dirs and (rel.startswith(MAINT + "/") or rel == ".github/workflows"
                                   or rel.startswith(".github/workflows/")):
            for g in repo.under(rel):
                cands[g] = True
    if "/" not in tok and (rel := f".github/workflows/{tok}") in repo.files:
        cands.setdefault(rel, False)
    return sorted(cands.items())


def _edges(f: str, repo: _Repo) -> list[tuple[str, bool, bool]]:
    """What one file names: (file, came through a named directory, named only
    in a literal data table). Cached."""
    cache = repo.__dict__.setdefault("_edges", {})
    if f in cache:
        return cache[f]
    out: list[tuple[str, bool, bool]] = []
    if Path(f).suffix not in _LEAF_SUFFIXES and _is_code(f):
        try:
            text = (ROOT / f).read_text(encoding="utf-8", errors="replace")
        except OSError:
            text = ""
        src_dir = f.rsplit("/", 1)[0] if "/" in f else ""
        table: list[str] = []
        if f.endswith(".py"):
            mods, toks, table = _py_refs(f, text)
            out += [(g, False, False) for m in mods for g in _resolve_module(m, src_dir, repo)]
        else:
            toks = _text_refs(f, text)
        for t in set(toks):
            out += [(g, d, False) for g, d in _resolve_token(t, src_dir, repo)]
        for t in set(table) - set(toks):
            out += [(g, d, True) for g, d in _resolve_token(t, src_dir, repo)]
    cache[f] = out
    return out


def deps(entry: str, repo: _Repo, data: bool = False) -> set[str]:
    """Every repo file `entry` (a file, or a directory such as a Go module)
    depends on, itself included. Code is followed; a file inside a named
    directory is always in (a fixture is the test's input); a data file named
    on its own, and anything named only in a literal data table (a list the
    code matches paths against, or reads), is in only with data=True."""
    seen = {f for f in (repo.under(entry) if entry in repo.dirs else [entry]) if f in repo.files}
    stack = list(seen)
    while stack:
        for g, via_dir, in_table in _edges(stack.pop(), repo):
            # Under skills/ a named file is a connector's, which the per-slug
            # checks own; a tool's self-test proves the tool on fixtures.
            if g in seen or g.startswith("skills/") or (in_table and not data):
                continue
            if via_dir or data or _is_code(g):
                seen.add(g)
                stack.append(g)
    return seen


def plan(scope: dict, selftests: list[str], fleet: list[str], repo: _Repo | None = None) -> dict:
    """The scoped profile's choices, each with its reason.

    selftests  entry -> the changed file that reaches it (run), or None (skip).
               An unknown change set runs every one.
    fleet      entry -> None (run per slug, for the in-scope connectors) or
               the reason it must see the whole repository: the scope is the
               whole fleet, the change set is unknown, or a changed file the
               check reads (code or data) is shared rather than one in-scope
               connector's own. The registry counts as shared unless every
               entry it changes belongs to an in-scope connector."""
    repo = repo or _Repo()
    changed = scope.get("changed_paths")
    # A deleted file (or the old side of a rename) is not in the tree, but
    # what still imports, runs or reads it depends on it all the more: it
    # stays a node a reference can resolve to (with no edges of its own).
    gone = {f for f in changed or [] if f not in repo.files and not (ROOT / f).exists()}
    if gone:
        repo = _Repo(sorted(repo.files | gone))
    affected = set(scope.get("affected") or [])
    reg = registry.skills()
    # The per-slug runs take registry slugs; a skill folder in scope with no
    # registry entry cannot be named that way, so those checks see it whole.
    slugs = sorted(s for s in reg if s in affected or registry.source_dir(s) in affected)
    mapped = {registry.source_dir(s) for s in slugs} | set(slugs)
    unmapped = sorted(d for d in scope.get("touched") or [] if d not in mapped)
    out: dict = {"selftests": {}, "fleet": {}, "slugs": slugs}
    for e in selftests:
        if changed is None:
            out["selftests"][e] = "the change set is unknown"
            continue
        d = deps(e, repo)
        hit = sorted(f for f in changed if f in d)
        out["selftests"][e] = hit[0] if hit else None
    reg_delta: set[str] | None | bool = False  # False: not read yet
    for e in fleet:
        if scope.get("full_fleet"):
            out["fleet"][e] = "the scope is the whole fleet"
            continue
        if changed is None:
            out["fleet"][e] = "the change set is unknown"
            continue
        if unmapped:
            out["fleet"][e] = f"skills/{unmapped[0]} has no registry entry to run it by"
            continue
        d = deps(e, repo, data=True)
        why = None
        for f in changed:
            who = _skill_of(f)
            if who is not None:
                if who in affected:
                    continue  # an in-scope connector's own file: the per-slug run reads it
                why = f"{f} belongs to {who}, which is not in scope"
                break
            if f == release_matrix.REGISTRY_PATH:
                if reg_delta is False:
                    reg_delta = release_matrix._registry_delta(scope.get("merge_base") or "", None) \
                        if scope.get("merge_base") else None
                if reg_delta is not None and reg_delta <= affected:
                    continue
                why = f"{f} changes entries outside the scope" if reg_delta is not None else f"{f}: unreadable diff"
                break
            if f in d:
                why = f"{f} is read by this check and is not an in-scope connector's own file"
                break
        out["fleet"][e] = why
    return out


# --------------------------------------------------------------------------- #
# CLI
# --------------------------------------------------------------------------- #


def main(argv: list[str]) -> int:
    if argv[:1] == ["--self-test"]:
        return _self_test()
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    sp = sub.add_parser("scope")
    sp.add_argument("--slug", action="append", default=[])
    sp.add_argument("--changed", action="store_true")
    sp.add_argument("--base", default="origin/main")
    ap_a = sub.add_parser("attribute")
    ap_a.add_argument("--scope", required=True)
    ap_a.add_argument("--log", required=True)
    vp = sub.add_parser("verdict")
    vp.add_argument("--scope", required=True)
    vp.add_argument("--records", required=True)
    vp.add_argument("--out", required=True)
    vp.add_argument("--seconds", type=float, default=0.0)
    vp.add_argument("--started", default="")
    vp.add_argument("--expect", type=int, default=None,
                    help="how many check results the caller wrote; any other count fails the verdict")
    vp.add_argument("--record-error", action="store_true",
                    help="the caller could not write a check result; fails the verdict")
    vp.add_argument("--profile", choices=("scoped", "full"), default="full")
    vp.add_argument("--plan", help="the plan verify_all.sh ran by")
    vp.add_argument("--linux-row", default="")
    vp.add_argument("--windows", default="")
    gg = sub.add_parser("gate-go")
    gg.add_argument("--releases")
    gr = sub.add_parser("go-releases")
    gr.add_argument("--out", required=True)
    cg = sub.add_parser("ci-go")
    cg.add_argument("--gomod", action="append", required=True)
    cg.add_argument("--releases")
    cp = sub.add_parser("cgo-context")
    cp.add_argument("--dir", required=True)
    sub.add_parser("path-collisions")
    gw = sub.add_parser("gowork")
    gw.add_argument("--dir", required=True)
    sub.add_parser("scanner-pins")
    pp = sub.add_parser("plan")
    pp.add_argument("--scope", required=True)
    pp.add_argument("--selftest", action="append", default=[], help="a self-test's entry (file or folder)")
    pp.add_argument("--fleet", action="append", default=[], help="a fleet check that takes --slug (its file)")
    dp = sub.add_parser("deps")
    dp.add_argument("entry")
    dp.add_argument("--data", action="store_true")
    bp = sub.add_parser("baseline")
    bp.add_argument("--scope", required=True)
    bp.add_argument("--head-log", required=True)
    bp.add_argument("--base-log", required=True)
    bp.add_argument("--all-lines", action="store_true",
                    help="compare every line (a per-skill check), not only attributed findings")
    a = ap.parse_args(argv)
    if a.cmd == "gate-go":
        print(gate_go(go_releases(a.releases) if a.releases else None) or "")
        return 0
    if a.cmd == "go-releases":
        rel = go_releases()
        if not rel:
            print("could not read setup-go's release manifest or go.dev's index", file=sys.stderr)
            return 1
        Path(a.out).write_text(json.dumps(rel), encoding="utf-8")
        return 0
    if a.cmd == "ci-go":
        rel = go_releases(a.releases)
        bad = 0
        for g in a.gomod:
            v = ci_go(g, rel)
            bad |= v is None
            print(f"{v or '-'}\t{g}")
        return 1 if bad else 0
    if a.cmd == "cgo-context":
        return cgo_context(a.dir)
    if a.cmd == "gowork":
        try:
            print(ci_gowork(a.dir))
        except OSError as e:
            print(e, file=sys.stderr)
            return 2
        return 0
    if a.cmd == "scanner-pins":
        pins = scanner_pins()
        if not pins:
            print("security-gate.yml does not declare every scanner pin", file=sys.stderr)
            return 1
        print("\n".join(f"{k}={v}" for k, v in pins.items()))
        return 0
    if a.cmd == "path-collisions":
        try:
            paths = repo_paths()
        except OSError as e:
            print(e)
            return 2
        try:
            ext = external_refs()
        except OSError as e:
            print(e)
            return 2
        groups, bad, long_ = path_collisions(paths), windows_invalid(paths), too_long_for_windows(paths)
        for g in groups:
            print("  one file on a case-insensitive disk (macOS, Windows): " + "  ".join(g))
        for b in bad:
            print(f"  {b}: Windows cannot check this path out (a reserved device name, a trailing space or dot,"
                  " or a character Windows forbids)")
        for p_ in long_:
            print(f"  {p_}: {len(p_)} characters, longer than CI's Windows checkout allows ({WIN_MAX_REL};"
                  " core.longpaths is off)")
        for e in ext:
            print(f"  {e}: CI's fresh checkout does not have it")
        if groups or bad or long_ or ext:
            print("rename these: a macOS or Windows checkout cannot hold them as committed, so no check run")
            print("here (and not CI's Windows job) sees what Linux sees")
            return 1
        print("every path checks out as committed on Linux, macOS and Windows, and nothing points outside the repository")
        return 0
    if a.cmd == "baseline":
        sc = json.loads(Path(a.scope).read_text(encoding="utf-8"))
        if a.all_lines:
            ok = lines_pre_existing(read_log(a.head_log), read_log(a.base_log))
            print(json.dumps({"pre_existing": ok}))
            return 0 if ok else 1
        r = pre_existing(read_log(a.head_log), read_log(a.base_log),
                         set(sc["affected"]), known_names())
        print(json.dumps(r, indent=1))
        return 0 if r["pre_existing"] else 1
    if a.cmd == "scope":
        print(json.dumps(resolve_scope(a.slug, a.changed, a.base), indent=1))
        return 0
    if a.cmd == "deps":
        print("\n".join(sorted(deps(a.entry, _Repo(), data=a.data))))
        return 0
    if a.cmd == "plan":
        sc = json.loads(Path(a.scope).read_text(encoding="utf-8"))
        print(json.dumps(plan(sc, a.selftest, a.fleet), indent=1))
        return 0
    scope = json.loads(Path(a.scope).read_text(encoding="utf-8"))
    if a.cmd == "attribute":
        text = read_log(a.log)
        print(json.dumps(attribute(text, set(scope["affected"]), known_names()), indent=1))
        return 0
    records = read_records(Path(a.records))
    if a.record_error or (a.expect is not None and len(records) != a.expect):
        # A result that never reached the record file is not a pass.
        records.append({"name": f"verify harness: {a.expect} check result(s) written, {len(records)} recorded"
                        + (", and a write failed" if a.record_error else ""),
                        "kind": "repo", "slug": "", "status": "fail", "seconds": 0.0, "log": "/dev/null"})
    plan_ = json.loads(Path(a.plan).read_text(encoding="utf-8")) if a.plan else None
    v = build_verdict(scope, records, a.seconds, a.started,
                      profile=build_profile(a.profile, scope, records, plan_, a.linux_row, a.windows))
    out = Path(a.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(v, indent=1) + "\n", encoding="utf-8")
    for o in v["out_of_scope_failures"]:
        print(f"  OUT OF SCOPE  {o['check']}: fails for {', '.join(o['slugs'])} (listed in the verdict, "
              "not blocking this change)")
    print(f"verdict: {v['profile_kind'].upper()} profile, {v['verdict'].upper()} - {len(v['blocking_failures'])} blocking, "
          f"{len(v['out_of_scope_failures'])} out of scope, {v['counts']['pass']} passed "
          f"({v['seconds']:.0f}s) -> {out}")
    return 1 if v["verdict"] == "fail" else 0


def _self_test() -> int:
    import contextlib
    import io
    import tempfile

    failures: list[str] = []

    def expect(cond: bool, label: str) -> None:
        print(("  ok   " if cond else "  FAIL ") + label)
        if not cond:
            failures.append(label)

    known = {"acme", "zeta", "_meta", "msp-skills-concierge"}
    print("attribute_line:")
    for line, want in (
        ("skills/acme/README.md:12:an em-dash here", "acme"),
        ("  - zeta: missing required file guide.md", "zeta"),
        ("  - skills/zeta/README.md: broken local link -> ../../CONTRIBUTING.md", "zeta"),
        ("  - missing skills/zeta/assets/social.png (expected 1200x630 PNG)", "zeta"),
        ("  - docs/skills/zeta.md: missing `title` front matter", "zeta"),
        ("  - docs/assets/social/zeta/wide-1200x630.png is not a valid PNG", "zeta"),
        ("  docs/assets/video/zeta/demo.mp4 is 12 bytes (expected > 1000)", "zeta"),
        ("  - [zeta] ZETA_TOKEN is read by the binary but NOT declared", "zeta"),
        ("  - R1 skills/zeta/mcp-install.md:194: names `mcp-remote`", "zeta"),
        ("skills/zeta/install.sh:498:6: warning: x is referenced but not assigned. [SC2154]", "zeta"),
        ("README.md:3: [zeta] zeta-pp-cli -> | zeta |", "<repo>"),
        ("skills/zeta/README.md:3: [other] the source location wins over a tag", "zeta"),
        ("README.md: broken local link -> skills/zeta/missing.md", "<repo>"),
        (".gitignore:197:# ignore skills/zeta/generated", "<repo>"),
        ("./skills/zeta/cli/go.mod selects go1.26.1, below the go1.26.9 floor", "zeta"),
        ("  skills/zeta/cli/NOTICE: copyright is not the project's", "zeta"),
        ("skills/zeta/README.md:1: cross-reference to skills/acme/README.md", "acme"),
        ("Release Notes.md:1: See skills/zeta/README.md for an example", "<repo>"),
        ("Release Notes.md: broken local link -> skills/zeta/missing.md", "<repo>"),
        ("  - README (/abs/r/README.md): the catalog marker pair is missing", "<repo>"),
        ("CONTRIBUTING.md:40:an em-dash here", "<repo>"),
        ("tools/maintainer/hooks/pre-push:3: something", "<repo>"),
        ("  - tools/maintainer/skills.json: not valid JSON", "<repo>"),
        ("Skill contract check FAILED:", None),
        ("check_install_docs FAILED:", None),
        ("check_registry_state: FAIL", None),
        ("FAIL: 2 finding(s) - a copyright line is not the project's.", None),
        ("  hint: em-dash found; use ' - ', a colon, or parentheses", None),
        ("==> 2. No em-dash in human-authored files", None),
        ("See docs/reprint-survival.md for how the ledger + this gate work.", None),
        ("  ... and 12 more", "<unknown>"),
        ("  - unknownthing: validation failed", "<unknown>"),
        ("registry has 3 orphan entries:", "<unknown>"),
    ):
        got = attribute_line(line, known, {"acme"})
        expect(got == want, f"{line.strip()[:60]!r} -> {want} (got {got})")

    print("attribute (real failing output of each fleet check, slug renamed to zeta):")
    real = {
        "ci_guards": "==> 1. No unresolved owner placeholder token anywhere\n==> 2. No em-dash in human-authored files\n"
                     "skills/zeta/README.md:235:x - y\n  hint: em-dash found; use ' - ', a colon, or parentheses "
                     "(CONTRIBUTING style rule)\n==> 3. No personal filesystem paths in human-authored files\n"
                     "CI guards FAILED. Fix the items above.\n",
        "copyright": "FAIL: 1 finding(s) - a copyright line is not the project's.\n  Expected in Go:             "
                     "// Copyright 2026 Servosity Inc. See LICENSE.\n  Expected in NOTICE/LICENSE: Copyright 2026 "
                     "Servosity Inc.\n  skills/zeta/cli/internal/cli/agent_context.go: // Copyright 2026 Someone Else\n"
                     "\n  Contributor credit belongs in cli/NOTICE ('contributed by ...')\n  and SKILL.md `author`, "
                     "not in per-file headers. See CONTRIBUTING.md.\n  An UNREADABLE finding is a gate failure, not "
                     "a skip: fix the file's\n  permissions or encoding so the line can actually be checked.\n",
        "env_schema": "FAIL: manifest env schema does not match what the binaries read (2 finding(s) across 1 "
                      "skill(s)):\n\n  - [zeta] ZETA_API_TOKEN is read by the binary but NOT declared in "
                      "manifest.json\n  - [zeta] server.json (mcpb) lists ZETA_API_TOKEN\n\n  Fix: a credential must "
                      "be declared identically on all three install channels - skills/<slug>/manifest.json\n",
        "handfixes": "FAIL: hand-fix ledger regressions (a reprint may have clobbered a live-validated fix):\n\n"
                     "  - [zeta] handfix 'x' REGRESSED in cli/internal/x.go: expected 1x `y` in the file, found 0.\n"
                     "\nSee docs/reprint-survival.md for how the ledger + this gate work.\n",
        "install_docs": "check_install_docs FAILED:\n  - R1 skills/zeta/mcp-install.md:194: names `mcp-remote`\n"
                        "\n1 finding(s). Every one is a doc describing an install or transport path the shipped "
                        "artifact does not provide.\n",
        "mcp_registry": "check_mcp_registry FAILED:\n  - [zeta] description: 150 characters, the registry allows "
                        "at most 100.\n\nThe MCP Registry answers 422 on these and the publish step runs AFTER the "
                        "release assets\nare uploaded, so the release looks complete while the connector never "
                        "reaches the registry\nor the catalogues that fan out from it.\n",
        "md_links": "Markdown local-link check FAILED:\n  - skills/zeta/README.md: broken local link -> ./nope.md\n",
        "media_block": "check_media_block FAILED:\n  - zeta: skills/zeta/README.md has no <!-- media:start --> block\n"
                       "\nFix: re-run the publish skill's media injection for the named skill so its README media "
                       "block + demo assets are present and in budget.\n",
        "no_todos": "check_no_todos FAILED:\n  skills/zeta/SKILL.md:625: [TODO] TODO: fill this\n\nRemove the "
                    "marker, or add 'no-todos:ignore' on the line if it is a legitimate structural reference.\n",
        "pinned": "check_pinned_artifacts: FAIL\n  - skills/zeta/README.md: zeta-v0.0.1/zeta-mcp.mcpb - new pin for "
                  "an uncut tag\n",
        "registry_state": "check_registry_state: FAIL\n  - zeta: live_verified DOWNGRADED from 'live-verified'\n",
        "release_contract": "Release contract check FAILED:\n  - zeta: install.sh CLI_BIN is 'wrong-cli', expected "
                            "'zeta-cli' (from skills.json)\n",
        "social_assets": "Social assets check FAILED:\n  - docs/assets/social/zeta/wide-1200x630.png is not a valid "
                         "PNG\n\nGenerate them (msp-skills-publish Step 6.5):\n  ~/.claude/skills/social-preview-"
                         "generator/scripts/generate.py --repo . --mode both --out docs/assets/social\n",
        "vocabulary": "check_vocabulary FAILED:\n  skills/zeta/README.md:3: banned term 'pp-cli': x\n\nBanned "
                      "terms: rephrase in words an MSP would search for, or add\n'vocab:ignore' on the line ONLY "
                      "if the term is quoted on purpose.\n",
        "shellcheck_gcc": "skills/zeta/install.sh:498:6: warning: undefined_var_x is referenced but not assigned. "
                          "[SC2154]\nskills/zeta/install.sh:499:10: error: Iterating over ls output is fragile. "
                          "[SC2045]\n",
    }
    for name, text in real.items():
        a = attribute(text, {"acme"}, known)
        expect(a["classification"] == "out_of_scope" and a["slugs"] == ["zeta"],
               f"{name}: a failure only in zeta, scope acme -> out_of_scope (got {a['classification']} "
               f"{a.get('slugs')} {a['lines'][:1]})")
        a = attribute(text, {"zeta"}, known)
        expect(a["classification"] == "blocking", f"{name}: the same failure, scope zeta -> blocking")
    for name, text, why in (
        ("surface_coverage", "check_surface_coverage FAILED:\n  - README (/abs/README.md): the <!-- catalog:start -->"
         " / <!-- catalog:end --> marker pair is missing\n", "the root README"),
        ("gitleaks", "6:49PM INF scan completed in 7.96s\n6:49PM WRN leaks found: 1\n", "a secret scan names no file"),
        ("an unknown line among other-connector lines", "Skill contract check FAILED:\n  - zeta: x\n"
         "  - unknownthing: validation failed\n", "an unattributable line"),
        ("a header with a colon is not a free pass", "Skill contract check FAILED:\n  - zeta: x\n"
         "orphans found:\n", "an unrecognised header"),
        ("an in-scope NOTICE among other failures", "FAIL: 2 finding(s) - a copyright line is not the project's.\n"
         "  skills/zeta/cli/x.go: bad\n  skills/acme/cli/NOTICE: bad\n", "acme's NOTICE"),
        ("a truncated list", "check_copyright FAILED:\n  - zeta: x\n  ... and 3 more\n", "hidden findings"),
        ("a dotfile among other failures", "==> 2. No em-dash\nskills/zeta/README.md:1:x\n.gitignore:197:# "
         "skills/zeta y\nCI guards FAILED. Fix the items above.\n", "a repo dotfile"),
        ("nothing but headers", "Skill contract check FAILED:\n", "no attributable finding"),
    ):
        a = attribute(text, {"acme"}, known)
        expect(a["classification"] == "blocking", f"{name} -> blocking ({why})")

    print("pre_existing (the merge base must already print every line):")
    linkfail = "Markdown local-link check FAILED:\n  - skills/zeta/README.md: broken local link -> missing.md\n"
    expect(not pre_existing(linkfail + " \nSee new description\n", linkfail + "See new description\n",
                            {"acme"}, known)["pre_existing"], "an extra whitespace-only line -> new")
    expect(not pre_existing(linkfail + "See new description\n", linkfail, {"acme"}, known)["pre_existing"],
           "a changed continuation line (text the base never printed) -> new, even if it reads like a hint")
    with tempfile.TemporaryDirectory() as tmp3:
        a_, b_ = Path(tmp3) / "a.log", Path(tmp3) / "b.log"
        a_.write_bytes(b"skills/zeta/README.md:1:x \xff\n")
        b_.write_bytes(b"skills/zeta/README.md:1:x \xfe\n")
        expect(not pre_existing(read_log(a_), read_log(b_), {"acme"}, known)["pre_existing"],
               "two different invalid bytes stay different (lossless decoding)")
    head = "Skill contract check FAILED:\n  - zeta: missing required file guide.md\n"
    expect(pre_existing(head, head, {"acme"}, known)["pre_existing"],
           "the base prints the same finding -> pre-existing")
    expect(not pre_existing("check_no_todos FAILED:\n  skills/zeta/SKILL.md:625: [TODO] x\n",
                            "check_no_todos FAILED:\n  skills/zeta/SKILL.md:611: [TODO] x\n", {"acme"}, known)["pre_existing"],
           "the same finding at another line number -> new (its file changed; the comparison is exact)")
    r = pre_existing(head, "Skill contract check passed for 87 skill(s).\n", {"acme"}, known)
    expect(not r["pre_existing"] and r["new_lines"],
           "the base passes (this change broke zeta: a deleted asset, a tighter vocab.json) -> NEW, blocks")
    r = pre_existing(head + "  - yotta: missing x\n", head, {"acme"}, known | {"yotta"})
    expect(not r["pre_existing"], "one more out-of-scope finding than the base -> NEW, blocks")
    expect(not pre_existing("check_no_todos FAILED:\n  skills/zeta/SKILL.md:625: [TODO] TODO ticket:101\n",
                            "check_no_todos FAILED:\n  skills/zeta/SKILL.md:625: [TODO] TODO ticket:100\n",
                            {"acme"}, known)["pre_existing"],
           "a number INSIDE a finding is content: ticket:100 -> ticket:101 is new")
    expect(not pre_existing("x\nskills/zeta/README.md:12:101: a - b\n", "x\nskills/zeta/README.md:12:100: a - b\n",
                            {"acme"}, known)["pre_existing"],
           "grep output: digits right after path:line are the file's text, not a column -> new")
    expect(not pre_existing("x\nskills/zeta/README.md:12:100: warning: a - b\n",
                            "x\nskills/zeta/README.md:12:101: warning: a - b\n", {"acme"}, known)["pre_existing"],
           "digits that only LOOK like a column are content -> new")
    expect(not pre_existing("x\nskills/zeta/README.md:3:a  - b\n", "x\nskills/zeta/README.md:3:a - b\n",
                            {"acme"}, known)["pre_existing"], "a whitespace change inside a finding -> new")
    expect(not pre_existing("x\nskills/zeta/README.md:3:a - b\r\n", "x\nskills/zeta/README.md:3:a - b\n",
                            {"acme"}, known)["pre_existing"], "a line that gained a carriage return -> new")
    with tempfile.TemporaryDirectory() as tmp2:
        crlf = Path(tmp2) / "crlf.log"
        crlf.write_bytes(b"skills/zeta/README.md:3:a - b\r\n")
        expect(read_log(crlf).endswith("\r\n"), "logs are read without newline translation")
    expect(not lines_pre_existing("plugin zeta: bad field x\nplugin zeta: bad field x\n", "plugin zeta: bad field x\n"),
           "per-skill lines are a multiset too")
    one = "check_install_docs FAILED:\n  - R1 skills/zeta/mcp-install.md:10: names `mcp-remote`\n"
    two = one + "  - R1 skills/zeta/mcp-install.md:20: names `mcp-remote`\n"
    expect(not pre_existing(two, one, {"acme"}, known)["pre_existing"],
           "a SECOND occurrence of a finding the base has once -> NEW, blocks (counts, not a set)")
    expect(pre_existing(two, two, {"acme"}, known)["pre_existing"], "the same two occurrences on the base -> pre-existing")

    print("build_verdict:")
    with tempfile.TemporaryDirectory() as tmp:
        log_other = Path(tmp) / "other.log"
        log_other.write_text("Skill contract check FAILED:\n  - zeta: missing\n", encoding="utf-8")
        log_mine = Path(tmp) / "mine.log"
        log_mine.write_text("Skill contract check FAILED:\n  - acme: missing\n", encoding="utf-8")
        scope = {"affected": ["acme"], "full_fleet": False, "head_sha": "h", "dirty": False, "base_ref": "b",
                 "base_sha": "b", "merge_base": "m", "mode": "slug", "reason": "", "notes": [],
                 "connectors": ["acme"], "touched": ["acme"], "security_gate_slugs": ["acme"], "changed_files": 0}

        def rec(name: str, kind: str, slug: str, status: str, log: Path) -> dict:
            return {"name": name, "kind": kind, "slug": slug, "status": status, "seconds": 1.0, "log": str(log)}

        v = build_verdict(scope, [rec("build+vet", "connector", "acme", "pass", log_mine),
                                  rec("skill contract", "fleet", "", "out_of_scope", log_other)], 2, "t", known)
        expect(v["verdict"] == "pass" and v["out_of_scope_failures"][0]["slugs"] == ["zeta"],
               "a confirmed out-of-scope fleet failure -> PASS, listed under out_of_scope_failures")
        v = build_verdict(scope, [rec("skill contract", "fleet", "", "fail", log_other)], 2, "t", known)
        expect(v["verdict"] == "fail",
               "a fleet failure verify_all did NOT confirm as pre-existing -> FAIL, even if it names zeta")
        v = build_verdict(scope, [rec("skill contract", "fleet", "", "fail", log_mine)], 2, "t", known)
        expect(v["verdict"] == "fail" and v["blocking_failures"] == ["skill contract"],
               "this connector's fleet failure -> FAIL")
        v = build_verdict(scope, [rec("go test", "connector", "acme", "fail", log_mine)], 2, "t", known)
        expect(v["verdict"] == "fail", "a per-connector check failure -> FAIL")
        v = build_verdict(scope, [rec("plugin validate", "fleet", "zeta", "out_of_scope", log_other)], 2, "t", known)
        expect(v["verdict"] == "pass" and v["out_of_scope_failures"][0]["slugs"] == ["zeta"],
               "a per-skill fleet check for an out-of-scope skill -> listed, not blocking")
        v = build_verdict(scope, [rec("catalog idempotency", "repo", "", "fail", log_other)], 2, "t", known)
        expect(v["verdict"] == "fail", "a repo-level check failure -> FAIL")
        v = build_verdict(dict(scope, full_fleet=True), [rec("skill contract", "fleet", "", "out_of_scope", log_other)],
                          2, "t", known)
        expect(v["verdict"] == "fail" and not v["out_of_scope_failures"],
               "full fleet: every fleet failure blocks, nothing is out of scope")
        v = build_verdict(scope, [rec("shellcheck", "fleet", "", "warn", log_other)], 2, "t", known)
        expect(v["verdict"] == "pass" and v["counts"]["warn"] == 1, "a WARN is recorded, never blocking")
        log_known = Path(tmp) / "known.log"
        log_known.write_text("skills/acme/cli/x_test.go:9: [acme] mode-bits in TestX: y (known Windows failure, "
                             "ledgered)\ncheck_unix_test_asserts: 1 connector(s), 0 new finding(s)\n", encoding="utf-8")
        v = build_verdict(scope, [rec("unix-only test lint", "connector", "acme", "pass", log_known)], 2, "t", known)
        expect(v["verdict"] == "pass" and len(v["checks"][0].get("known_findings", [])) == 1,
               "a passing check keeps its ledgered known findings in the verdict")

    print("resolve_scope (CI's classifier injected):")
    conn = connectors()
    some = sorted(conn)[0]
    mdonly = next((s for s in registry.skills() if registry.is_markdown_only(s)), None)
    real_cs, real_cc = release_matrix.change_set, release_matrix.classify_change
    try:
        def fake(files: list[str], rows: set[str] | None, why: str = "") -> None:
            release_matrix.change_set = lambda base, direct=False, worktree=False: ("mb", files)

            def cc(mb: str, f: list[str], new_rev: str | None = "HEAD", reasons: list | None = None) -> set | None:
                if rows is None and reasons is not None:
                    reasons.append(why)
                return rows
            release_matrix.classify_change = cc

        with contextlib.redirect_stderr(io.StringIO()):
            fake(["docs/reprint-survival.md"], set())
            sc = resolve_scope([], True, "HEAD")
            expect(sc["connectors"] == [] and not sc["full_fleet"] and sc["security_gate_slugs"] == [],
                   "--changed, docs only -> no connector, no security-gate slug")
            fake([f"skills/{conn[some]}/cli/internal/x.go"], {some})
            sc = resolve_scope([], True, "HEAD")
            expect(sc["connectors"] == [some] and sc["security_gate_slugs"] == [conn[some]],
                   f"--changed, one connector file -> exactly {some}, and the security gate scans it")
            fake([f"skills/{conn[some]}/README.md"], set())
            sc = resolve_scope([], True, "HEAD")
            expect(sc["connectors"] == [] and sc["security_gate_slugs"] == [conn[some]],
                   "--changed, a derived .mcpb pin re-mint -> no build row, but the security gate still "
                   "scans the slug (security-gate.yml scopes on any skills/<slug>/ path)")
            fake([".semgrep.yml"], set())
            sc = resolve_scope([], True, "HEAD")
            expect(sc["gate_logic_changed"] == [".semgrep.yml"] and sc["connectors"] == [],
                   "--changed, a security-gate LOGIC file -> recorded (CI's gate fails it by design)")
            other = sorted(conn)[1]
            fake([f"skills/{conn[other]}/cli/internal/x.go"], {other})
            sc = resolve_scope([some], False, "HEAD")
            expect(sc["connectors"] == [some] and sc["security_gate_slugs"] == sorted({conn[some], conn[other]}),
                   "--slug: builds only the named connector, but the security gate scans everything the branch "
                   "touched (as CI does)")
            fake([".semgrep.yml"], set())
            sc = resolve_scope([some], False, "HEAD")
            expect(sc["gate_logic_changed"] == [".semgrep.yml"], "--slug sees a gate-logic change in the branch too")
            fake(["tools/maintainer/check_mcp_gate.py"], None, "machinery changed (tools/maintainer/check_mcp_gate.py)")
            sc = resolve_scope([], True, "HEAD")
            expect(sc["full_fleet"] and sc["connectors"] == sorted(conn) and "machinery" in sc["reason"],
                   "--changed, shared machinery -> the FULL fleet, with CI's reason")
            release_matrix.change_set = lambda base, direct=False, worktree=False: None
            sc = resolve_scope([], True, "HEAD")
            expect(sc["full_fleet"], "--changed, the change set cannot be computed -> FULL fleet (fail open)")
            sc = resolve_scope([some], False, "HEAD")
            expect(sc["connectors"] == [some] and not sc["full_fleet"] and sc["security_gate_slugs"] == [conn[some]],
                   f"--slug {some} -> that connector only")
            if mdonly:
                sc = resolve_scope([mdonly], False, "HEAD")
                expect(sc["connectors"] == [] and mdonly in sc["affected"],
                       f"--slug {mdonly} (markdown-only) -> no Go build, still in scope for fleet checks")
            fake([], set())
            sc = resolve_scope([], False, "HEAD")
            expect(sc["full_fleet"] and sc["connectors"] == sorted(conn), "no arguments -> the full fleet")
            try:
                resolve_scope(["no-such-skill-zz"], False, "HEAD")
                expect(False, "an unknown --slug is refused")
            except SystemExit:
                expect(True, "an unknown --slug is refused")
    finally:
        release_matrix.change_set, release_matrix.classify_change = real_cs, real_cc

    print("verdict inventory:")
    with tempfile.TemporaryDirectory() as td:
        sc, rc_, out = Path(td) / "scope.json", Path(td) / "records.tsv", Path(td) / "v.json"
        sc.write_text(json.dumps({"affected": [], "full_fleet": False, "head_sha": "h", "dirty": False,
                                  "base_ref": "b", "base_sha": "b", "merge_base": "m", "mode": "slug", "reason": "",
                                  "notes": [], "connectors": [], "touched": [], "security_gate_slugs": [],
                                  "changed_files": 0}), encoding="utf-8")
        rc_.write_text("a\trepo\t\tpass\t1\t/dev/null\n", encoding="utf-8")
        args = ["verdict", "--scope", str(sc), "--records", str(rc_), "--out", str(out)]
        with contextlib.redirect_stdout(io.StringIO()):
            ok_rc, lost_rc, err_rc = (main(args + ["--expect", "1"]), main(args + ["--expect", "2"]),
                                      main(args + ["--expect", "1", "--record-error"]))
        expect(ok_rc == 0, "every written result recorded -> the verdict stands")
        expect(lost_rc == 1, "a result written but missing from the record file -> FAIL")
        expect(err_rc == 1, "a result that could not be written -> FAIL")

    print("cgo context (build inputs, both directions):")
    def pk(files=None, **kw):
        d = {"ImportPath": "m/p", "GoFiles": files or ["a.go"]}
        d.update(kw)
        return d
    base_pk = {"m/p": pk(), "fmt": {"ImportPath": "fmt", "Standard": True, "GoFiles": ["x.go"]}}
    same = build_inputs(base_pk)
    expect(context_diff(same, build_inputs(base_pk)) == [], "identical inputs -> no difference")
    expect(context_diff(same, build_inputs({"m/p": pk(["a.go", "c_windows.go"])})) ==
           ["  m/p: GoFiles c_windows.go only with cgo on"], "a file only cgo-on compiles is found")
    expect(context_diff(build_inputs({"m/p": pk(["a.go", "stub.go"])}), same) ==
           ["  m/p: GoFiles stub.go only with cgo off"], "a file only cgo-OFF compiles is found too")
    expect(any("SFiles" in x for x in context_diff(same, build_inputs({"m/p": pk(SFiles=["x_amd64.s"])}))),
           "assembly (and any other *Files list) is compared")
    expect(context_diff(same, build_inputs({**base_pk, "dep/q": {"ImportPath": "dep/q", "GoFiles": ["q.go"]}})) ==
           ["  dep/q: built only with cgo on"], "a dependency package only one context builds is found")
    expect(context_diff(same, build_inputs({"m/p": pk(Error={"Err": "boom"})})) ==
           ["  m/p: loads differently with cgo on and off"], "a load error in one context is a difference")
    expect(context_diff(same, build_inputs({**base_pk, "fmt": {"ImportPath": "fmt", "Standard": True,
                                                                "GoFiles": ["x.go", "cgo.go"]}})) == [],
           "the standard library is left out (same release, same API either way)")
    print("CI's workspace file:")
    with tempfile.TemporaryDirectory() as td:
        outer = Path(td) / "outer"
        repo = outer / "repo"
        (repo / "skills/x/cli").mkdir(parents=True)
        subprocess.run(["git", "init", "-q", str(repo)], check=True)
        (repo / ".gitignore").write_text("go.work\n", encoding="utf-8")
        (outer / "go.work").write_text("go 1.26\n", encoding="utf-8")
        expect(ci_gowork("skills/x/cli", repo) == "off", "a go.work ABOVE the repository is not CI's -> off")
        (repo / "go.work").write_text("go 1.26\n", encoding="utf-8")
        expect(ci_gowork("skills/x/cli", repo) == "off", "an IGNORED go.work in the repository is not CI's -> off")
        (repo / "skills/go.work").write_text("go 1.26\n", encoding="utf-8")
        subprocess.run(["git", "-C", str(repo), "add", "-f", "skills/go.work"], check=True)
        expect(ci_gowork("skills/x/cli", repo) == "skills/go.work",
               "a committed go.work above the module is CI's")

    pins = scanner_pins()
    expect(pins.get("GOSEC_VERSION", "").startswith("v") and len(pins) == len(_PIN_KEYS),
           "security-gate.yml declares every scanner pin")
    expect(scanner_pins('  GOSEC_VERSION: "v2.29.0"\n') == {}, "a missing pin is refused, never defaulted")

    expect(listing_errors({"m/p": pk(Error={"Err": "cannot find package"})}) != [] and
           listing_errors({"m/p": pk(DepsErrors=[{"Err": "missing"}])}) != [] and listing_errors(base_pk) == [],
           "a package go could not load (itself or a dependency) is an error, never a match")

    expect(too_long_for_windows(["skills/a/" + ("a" * 120 + "/") * 2 + "x.txt"]) != [] and
           too_long_for_windows(["skills/axcient/assets/" + "a" * 203 + "/x"]) != [] and
           too_long_for_windows(["skills/hubspot/cli/" + "x" * 140 + ".go"]) == [],
           "a path past CI's Windows MAX_PATH is refused; today's longest (164) is not")
    with tempfile.TemporaryDirectory() as td:
        r = Path(td)
        g = lambda *a: subprocess.run(["git", "-C", str(r), "-c", "user.name=t", "-c", "user.email=t@example.com", *a],
                                      check=True, capture_output=True)
        g("init", "-q")
        (r / "s/c/internal").mkdir(parents=True)
        os.symlink("/tmp/probe.txt", r / "s/c/internal/abs.go")
        os.symlink("../../../../outside.go", r / "s/c/internal/up.go")
        os.symlink("../c/go.mod", r / "s/c/internal/inside.go")
        (r / "s/c/go.mod").write_text("module m\n\nreplace a/b => ../../../x\nreplace c/d => ./local\n", encoding="utf-8")
        (r / "s/c/go.work").write_text('go 1.26\n\nreplace github.com/spf13/pflag => "/tmp//pflag" // c\n', encoding="utf-8")
        (r / "go.work").write_text("go 1.26\n\nuse (\n\t./s/c\n\t/tmp/helper\n)\n", encoding="utf-8")
        # a chain: every hop looks internal, the whole resolves to /tmp
        deep = r / "s/c" / "/".join(["d"] * 20)
        deep.mkdir(parents=True)
        os.symlink(os.path.relpath(r, deep), deep / "root")
        os.symlink("/".join(["d"] * 20) + "/root/" + "../" * 20 + "tmp/probe.txt", r / "s/c/chain.go")
        (r / "s/c/w.data").write_text('go 1.26\n\nuse .\n\nreplace github.com/spf13/pflag => "/tmp/viaLink"\n', encoding="utf-8")
        (r / "s/c/sub").mkdir()
        os.symlink("../w.data", r / "s/c/sub/go.work")
        g("add", "-A")
        g("commit", "-qm", "x")
        found = "\n".join(external_refs(r))
        expect(all(x in found for x in ("abs.go", "up.go", "'../../../x'", "'/tmp/helper'", "'/tmp//pflag'", "chain.go",
                                        "'/tmp/viaLink'")) and
               not any(x in found for x in ("inside.go", "./local", "./s/c'")),
               "symlinks (chains too) and go.work use / replace (Go's own parser, through a symlink too) that leave "
               "the repository are refused; ones inside it are not")

    print("path collisions:")
    expect(path_collisions(["a/Case_linux.go", "a/case_linux.go"]) == [["a/Case_linux.go", "a/case_linux.go"]],
           "two files that differ only by case collide")
    expect(path_collisions(["internal/Foo/a.go", "internal/foo/b.go"]) == [["internal/Foo", "internal/foo"]],
           "two folders that differ only by case collide (one package on macOS, two on Linux)")
    expect(path_collisions(["caf\u00e9.md", "cafe\u0301.md"]) == [["cafe\u0301.md", "caf\u00e9.md"]],
           "NFC and NFD spellings of one name collide")
    expect(path_collisions(["a/x.go", "a/y.go", "b/x.go"]) == [], "distinct paths do not")
    expect(windows_invalid(["cli/internal/cli/aux.go", "x/CON", "y/com1.txt", "z/nul .md", "a/b./c", "q/a:b",
                            "t/x "]) == ["cli/internal/cli/aux.go", "x/CON", "y/com1.txt", "z/nul .md", "a/b./c",
                                         "q/a:b", "t/x "], "every Windows-reserved shape is refused")
    expect(windows_invalid(["assets/git~1/example.txt", "a/GIT~1", "b/.git::$INDEX_ALLOCATION/x"]) ==
           ["assets/git~1/example.txt", "a/GIT~1", "b/.git::$INDEX_ALLOCATION/x"], "NTFS aliases of .git are refused")
    expect(windows_invalid(["auxiliary.go", "console/x.go", "com10.go", "./a/../b.go", "nulls.md", "git~2/x",
                            ".github/x.yml", ".gitignore"]) == [],
           "names that only start like a device name are fine")

    print("newest_patch (setup-go's reading of a bare minor):")
    rel = [{"version": "go1.27.3", "stable": True}, {"version": "go1.26.10", "stable": True},
           {"version": "go1.26.9", "stable": True}, {"version": "go1.26rc1", "stable": False},
           {"version": "go1.26.11", "stable": False}, {"version": "go1.2.6", "stable": True}]
    expect(newest_patch("1.26", rel) == "go1.26.10", "1.26 -> go1.26.10 (newest stable patch, not an rc)")
    expect(newest_patch("1.25", rel) is None, "a minor with no release -> None (caller falls back)")
    expect(setup_go_installs("1.26.9", rel) == "go1.26.9", "an exact go line installs exactly that patch")
    expect(setup_go_installs("1.26", rel) == "go1.26.10", "a bare go line installs its newest patch")
    expect(setup_go_installs("1.26", []) is None, "a bare go line with no release index is unknown (fail closed)")
    with tempfile.TemporaryDirectory() as td:
        gm = Path(td) / "go.mod"
        gm.write_text("module m\n\ngo 1.26\n\ntoolchain go1.26.9\n", encoding="utf-8")
        expect(ci_go(str(gm), rel) == "go1.26.10",
               "setup-go reads the go line, not the toolchain line (1.26 -> go1.26.10 despite toolchain go1.26.9)")
    expect(gate_go_spec() is not None, "security-gate.yml declares a go-version spec")
    wf = "env:\n  SCANNER_GO: \"1.26.10\"\n  OTHER: x\njobs:\n  a:\n    steps:\n      - uses: actions/setup-go@v5\n        with:\n          go-version: {v}\n"
    expect(gate_go_spec(wf.format(v='"1.26"')) == "1.26", "a literal bare minor go-version is read")
    expect(gate_go_spec(wf.format(v='"1.26.10"')) == "1.26.10", "a literal exact go-version is read")
    expect(gate_go_spec(wf.format(v="${{ env.SCANNER_GO }}")) == "1.26.10",
           "go-version: ${{ env.NAME }} resolves from the workflow's top-level env block")
    expect(gate_go_spec(wf.format(v="${{ env.MISSING }}")) is None, "an env name the workflow does not define is unknown")
    expect(gate_go_spec(wf.format(v="${{ env.OTHER }}")) is None, "an env value that is not a Go version is unknown")
    expect(gate_go_spec(wf.format(v="${{ matrix.go }}")) is None, "a non-env expression is unknown (fail closed)")
    print("dependency sets (scoped profile):")
    global ROOT
    real_root = ROOT
    with tempfile.TemporaryDirectory() as td:
        ROOT = Path(td)
        tree = {
            "tools/maintainer/a.py": '"""Docstring naming tools/maintainer/q.py."""\nimport b\n'
                                     'MACHINERY = ("tools/maintainer/m1.py", "tools/maintainer/m2.py")\n'
                                     'print("run tools/maintainer/p.py first")\nFIX = "fixtures"\nCFG = "conf.json"\n'
                                     'ACME = "skills/acme/x.go"\n',
            "tools/maintainer/b.py": 'CMD = ["bash", "tools/maintainer/s.sh", "--self-test"]\n',
            "tools/maintainer/s.sh": "#!/bin/sh\n# lib2.sh is only a comment\n. tools/maintainer/lib.sh\n",
            "tools/maintainer/lib.sh": "#!/bin/sh\n", "tools/maintainer/lib2.sh": "#!/bin/sh\n",
            "tools/maintainer/m1.py": "", "tools/maintainer/m2.py": "", "tools/maintainer/p.py": "",
            "tools/maintainer/q.py": "", "tools/maintainer/conf.json": "{}",
            "tools/maintainer/fixtures/x.json": "{}", "skills/acme/x.go": "package x\n",
            "skills/acme/README.md": "x", "skills/other/README.md": "x",
        }
        for k, v in tree.items():
            (ROOT / k).parent.mkdir(parents=True, exist_ok=True)
            (ROOT / k).write_text(v, encoding="utf-8")
        repo = _Repo(list(tree))
        try:
            d = deps("tools/maintainer/a.py", repo)
            dd = deps("tools/maintainer/a.py", repo, data=True)
            expect("tools/maintainer/b.py" in d, "an imported module is a dependency")
            expect("tools/maintainer/s.sh" in d and "tools/maintainer/lib.sh" in d,
                   "a script named in an argv, and what that script sources, are dependencies (transitive)")
            expect("tools/maintainer/lib2.sh" not in d, "a file named only in a shell comment is not")
            expect("tools/maintainer/fixtures/x.json" in d, "a named fixture folder brings in every file in it")
            expect("tools/maintainer/p.py" not in d and "tools/maintainer/q.py" not in d,
                   "a file named in prose or a docstring is not a dependency")
            expect("tools/maintainer/m1.py" not in d and "tools/maintainer/m1.py" in dd,
                   "a path-only data table is not code it runs, but is data the fleet checks read")
            expect("tools/maintainer/conf.json" not in d and "tools/maintainer/conf.json" in dd,
                   "a named data file is a dependency only for the data-reading fleet checks")
            expect("skills/acme/x.go" not in d and "skills/acme/x.go" not in dd,
                   "a connector's file is never a tool's dependency (the per-slug checks own it)")
            sc = {"affected": ["acme"], "touched": [], "full_fleet": False}
            st = ["tools/maintainer/a.py", "tools/maintainer/p.py"]
            pl = plan(dict(sc, changed_paths=["skills/acme/x.go", "skills/acme/README.md"]), st,
                      ["tools/maintainer/a.py"], repo)
            expect(pl["selftests"] == {"tools/maintainer/a.py": None, "tools/maintainer/p.py": None},
                   "a connector-only change reaches no self-test")
            expect(pl["fleet"]["tools/maintainer/a.py"] is None,
                   "a connector-only change runs the per-slug fleet checks per connector")
            pl = plan(dict(sc, changed_paths=["tools/maintainer/lib.sh"]), st, [], repo)
            expect(pl["selftests"]["tools/maintainer/a.py"] == "tools/maintainer/lib.sh"
                   and pl["selftests"]["tools/maintainer/p.py"] is None,
                   "a change to a sourced script reaches the tool that runs it, and only that one")
            # A DELETED file (or one side of a rename) is still a dependency of what imports or names it.
            (ROOT / "tools/maintainer/gone.py").write_text("", encoding="utf-8")
            (ROOT / "tools/maintainer/gone.sh").write_text("", encoding="utf-8")
            (ROOT / "tools/maintainer/b.py").write_text(
                'import gone\nCMD = ["bash", "tools/maintainer/s.sh", "--self-test"]\n', encoding="utf-8")
            (ROOT / "tools/maintainer/s.sh").write_text("#!/bin/sh\n. tools/maintainer/lib.sh\nsh tools/maintainer/gone.sh\n",
                                                        encoding="utf-8")
            for gone in ("tools/maintainer/gone.py", "tools/maintainer/gone.sh"):
                (ROOT / "tools/maintainer/gone.py").unlink(missing_ok=True)
                (ROOT / "tools/maintainer/gone.sh").unlink(missing_ok=True)
                pl = plan(dict(sc, changed_paths=[gone]), st, ["tools/maintainer/a.py"], _Repo(list(tree)))
                expect(pl["selftests"]["tools/maintainer/a.py"] == gone and bool(pl["fleet"]["tools/maintainer/a.py"]),
                       f"deleting {gone.rsplit('/', 1)[-1]}, which a tool still imports or runs, reaches that tool")
            pl = plan(dict(sc, changed_paths=None), st, ["tools/maintainer/a.py"], repo)
            expect(all(pl["selftests"].values()) and pl["fleet"]["tools/maintainer/a.py"],
                   "an unknown change set runs every self-test and every fleet check whole")
            for ch, label in ((["tools/maintainer/conf.json"], "a changed data file the check reads"),
                              (["skills/other/README.md"], "a changed connector outside the scope")):
                pl = plan(dict(sc, changed_paths=ch), [], ["tools/maintainer/a.py"], repo)
                expect(bool(pl["fleet"]["tools/maintainer/a.py"]), f"{label} runs the fleet check whole")
            pl = plan(dict(sc, changed_paths=["skills/acme/x.go"], full_fleet=True), [], ["tools/maintainer/a.py"], repo)
            expect(bool(pl["fleet"]["tools/maintainer/a.py"]), "a whole-fleet scope runs the fleet check whole")
        finally:
            ROOT = real_root
    recs = [{"name": "self-test a.py", "kind": "repo", "slug": "", "status": "pass", "seconds": 1.0, "log": "/dev/null"},
            {"name": "self-test b.py", "kind": "repo", "slug": "", "status": "skip", "seconds": 0.0, "log": "/dev/null"}]
    sc0 = {"affected": [], "full_fleet": False, "head_sha": "h", "dirty": False, "base_ref": "b", "base_sha": "b",
           "merge_base": "m", "connectors": ["acme"]}
    pr = build_profile("scoped", sc0, recs, {"selftests": {"tools/maintainer/a.py": "x.py"}, "fleet": {}, "slugs": []},
                       "linux/arm64, docker", "host")
    v0 = build_verdict(sc0, recs, 1.0, "", known=set(), profile=pr)
    expect(v0["profile_kind"] == "scoped" and not pr["equivalent_to_full"] and pr["ci_is_authority_for"]
           and pr["self_tests_ran"] == ["a.py"] and pr["self_tests_skipped"] == ["b.py"],
           "a scoped verdict says so, names what CI is the authority for, and lists the self-tests run and skipped")
    pf = build_profile("full", sc0, recs, None, "linux/amd64, docker (emulated)", "x")
    expect(pf["equivalent_to_full"] and not pf["ci_is_authority_for"], "a full verdict says it is the full profile")

    rx = gate_logic_re()
    expect(all(rx.match(p) for p in GATE_LOGIC_FALLBACK) and rx.pattern != "^(" + "|".join(
        re.escape(p) for p in GATE_LOGIC_FALLBACK) + ")$",
        "security-gate.yml's own gate-logic pattern is read, and covers every gate-logic file")
    expect(not rx.match("tools/maintainer/security_suppressions.json") and not rx.match("skills/x/README.md"),
           "the gate-logic pattern does not fire on a data file or a skill")

    # verify_all.sh's own two functions, cut from the script between its marks
    # and run by bash on throwaway folders: what is tested is what ships.
    print("verify_all.sh temp folders (cleanup and sweep_stale, run as written):")
    import shutil
    import time
    sh_text = (HERE / "verify_all.sh").read_text(encoding="utf-8")
    block = sh_text.partition("# >>> temp folders")[2].partition("# <<< temp folders")[0].partition("\n")[2]
    expect("cleanup() {" in block and "sweep_stale() {" in block,
           "verify_all.sh still marks cleanup and sweep_stale for this test")
    with tempfile.TemporaryDirectory() as tmp:
        tmpd = Path(tmp).resolve()  # as lsof names it (on macOS /var is a link to /private/var)
        sh_env = {k: v for k, v in os.environ.items() if k != "VERIFY_LINUX_VOLUME"}  # never a real volume

        def folder(name: str, kind: str, hours_old: float = 0) -> Path:
            """A run's temp folder: `inner` holds the logs, `outer` only the checkout."""
            w = tmpd / name
            for f in {"inner": ("logs/acme/build.log", "records/acme.tsv", "records.tsv", "scope.json",
                                "base/README.md", "repo/README.md", "seed.git/HEAD", "win/acme/go.mod"),
                      "outer": ("index", "refs.txt", "tree/README.md")}[kind]:
                (w / f).parent.mkdir(parents=True, exist_ok=True)
                (w / f).write_text("x\n", encoding="utf-8")
            if hours_old:
                t = time.time() - hours_old * 3600
                for p in [w, *w.rglob("*")]:
                    os.utime(p, (t, t))
            return w

        def run_sh(call: str, work: Path | str, keep: int = 0, lsof: str | None = None) -> str:
            # `lsof`, when given, is a shell function in the real one's place, so
            # the result does not depend on what this machine has open.
            script = ("set -uo pipefail\n" + (f"lsof() {{ {lsof}\n}}\n" if lsof is not None else "")
                      + block + "\n" + call + "\n")
            p = subprocess.run(["bash", "-c", script], env={**sh_env, "WORK": str(work), "keep": str(keep)},
                               capture_output=True, text=True)
            return p.stdout + p.stderr

        def left(w: Path) -> list[str] | None:
            return sorted(p.name for p in w.iterdir()) if w.exists() else None

        w = folder("verify_all.keeps1", "inner")
        out = run_sh("cleanup", w, keep=1)
        expect(left(w) == ["logs", "records", "records.tsv"] and (w / "logs/acme/build.log").is_file() and str(w) in out,
               "--keep-logs keeps the logs and records, removes every checkout beside them, and prints the folder")
        w = folder("verify_all.keeps2", "outer")
        run_sh("cleanup", w, keep=1)
        expect(left(w) is None, "--keep-logs removes the outer run's folder whole (the checkout, no log)")
        w = folder("verify_all.nokeep", "inner")
        run_sh("cleanup", w, keep=0)
        expect(left(w) is None, "without --keep-logs the whole folder goes")

        me = folder("verify_all.thisrn", "outer", hours_old=30)
        killed = folder("verify_all.oldrun", "outer", hours_old=25)
        old_logs = folder("verify_all.oldlog", "inner", hours_old=25)
        young = folder("verify_all.newrun", "outer", hours_old=23)
        in_cwd = folder("verify_all.oldcwd", "outer", hours_old=25)
        in_use = folder("verify_all.oldfil", "inner", hours_old=25)
        writing = folder("verify_all.oldwrt", "inner", hours_old=25)
        (writing / "records/acme.tsv").write_text("a check just finished\n", encoding="utf-8")
        not_ours = folder("other_tool.oldrun", "outer", hours_old=25)
        not_mktemp = folder("verify_all.oldrun.bak", "outer", hours_old=25)
        (tmpd / "verify_all.oldlnk").symlink_to(not_ours)
        # (this run's own folder is named with a doubled slash, as macOS's TMPDIR makes it)
        out = run_sh("sweep_stale", f"{tmpd}//{me.name}",
                     lsof=f'echo "p$$"; echo fcwd; echo "n{in_cwd}/tree"; echo f3; echo "n{in_use}"')
        expect(not killed.exists() and not old_logs.exists() and str(killed) in out,
               "a folder nothing wrote to for a day (a killed run, kept logs) is removed, and the run says so")
        expect(young.exists(), "a folder written to 23 hours ago stays")
        expect(in_cwd.exists() and in_use.exists(),
               "a day-old folder stays while a process has it open or is working inside it")
        expect(writing.exists(), "a day-old folder stays when a file two levels down was just written")
        expect(me.exists(), "a run never removes its own folder")
        expect(not_ours.exists() and not_mktemp.exists() and (not_ours / "tree/README.md").is_file(),
               "only folders named as mktemp names them are touched, and a link is never followed")
        blind = folder("verify_all.oldrn2", "outer", hours_old=25)
        run_sh("sweep_stale", me, lsof="true")
        expect(blind.exists(), "an lsof that cannot see this very shell vouches for nothing: nothing is removed")
        run_sh("sweep_stale", me, lsof='echo "p$$"')
        expect(not blind.exists(), "the same folder goes once lsof can see this shell and nothing has it open")
        if shutil.which("lsof"):
            live = folder("verify_all.livern", "outer", hours_old=25)
            holder = subprocess.Popen(["sleep", "120"], cwd=live / "tree")
            try:
                run_sh("sweep_stale", me)
                expect(live.exists(), "the real lsof: a day-old folder stays while a live process works inside it")
            finally:
                holder.kill()
                holder.wait()
            run_sh("sweep_stale", me)
            expect(not live.exists(), "the real lsof: the same folder goes once that process has ended")
        else:
            print("  note: no lsof on this machine, so the two cases that use the real one did not run")

    if failures:
        print(f"\nFAIL: verify_scope self-test - {len(failures)} case(s)")
        return 1
    print("\nPASS: verify_scope - scope, attribution and verdict each discriminate")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
