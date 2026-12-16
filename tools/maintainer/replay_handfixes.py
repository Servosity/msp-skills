#!/usr/bin/env python3
"""replay_handfixes.py - retire or re-apply the fleet-wide hand-fixes after a reprint.

    python3 tools/maintainer/replay_handfixes.py --slug ninjaone                 # apply and prove
    python3 tools/maintainer/replay_handfixes.py --slug ninjaone --check         # report, change nothing
    python3 tools/maintainer/replay_handfixes.py --slug ninjaone --list-outputs  # paths an apply would write
    python3 tools/maintainer/replay_handfixes.py --self-test

Why this exists
---------------
Sixteen hand-fix ids each sit in 10 or more connector ledgers (678 of 1,485
entries on 2026-10-23), in the same shared template files, and every reprint
re-reconciled them by hand. tools/maintainer/fleet_handfixes.json settles each
one once against a press release:

  retire     the press generates the behavior from `retire_at` on. On a
             connector recorded at or above it, the stale ledger entry is
             removed with the registry's reason (kept as a `retired` record),
             check_handfixes.py demands the registry's native asserts instead,
             and this tool runs the id's gates.
  replay     the press still lacks it; this tool re-applies it with the named
             recipe: hand-written files the entry asserts on that the reprint
             lacks are restored from the pre-reprint revision (--base, default
             HEAD), with declarations the press now generates dropped;
             generated files get anchored edits. A file the reprint carries is
             kept as printed, never replaced by its pre-reprint copy (the
             reprint may carry a fix that copy lacks); if it lacks an entry's
             needle, the run names it and exits 1.
  delegated  another tool owns it (secret-echo-decoded-funnel:
             apply_secret_funnel.py, which onboard.py runs after this one).

A `retire` record may also name a `recipe` (and an `adopt`): a connector printed
below its `retire_at` (or with no agreed recorded version) is replayed with that
recipe exactly as a replay id is; at or above it, the id is retired as above
(mcp-read-only-switch: the press generates the switch from 4.34.0, and the
connectors printed before it get it from this tool).

`keep_manual` names a connector whose entry under a shared id carries a part of
its own: the entry is left alone and the ledger check decides.

A replay id with `adopt` (a code shape and an entry) is added to the ledger of
every connector that carries the shape and lacks the id, a fresh print with no
ledger included, and then wired by its recipe (sync-event-writer-serialized:
sync's worker pool shares one event writer).

The registry's `floors` raise a module the press resolves below a patched
version (go get, then go mod tidy) on a connector printed at or above the
floor's `applies_from`, never below what --base already pinned. A floor the
press already meets is a no-op; set `retire_at` once a press resolves it.

Every step is idempotent and fails closed: an anchor that is missing or
ambiguous, a file the recipe cannot restore, or an assert the replay would lose
is named by site, and the run exits 1. Success is measured, never inferred
from the edits: an apply must pass go build, go vet, go vet for each release OS
(cgo off), check_handfixes.py --slug (the delegated ids excluded), go test of
every package it wrote, the id gates named in the registry, and, when a floor
was raised, go test ./... and check_security_gate.py --slug --require-scanners.
--check stays cheap: planned changes and the ledger check, no build.

Exit codes: 0 applied (or already applied) and proven. 1 a site needs a person,
a proof failed, or --check found work to do. 2 bad usage.
"""

from __future__ import annotations

import argparse
import difflib
import hashlib
import json
import os
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import check_handfixes as chf  # noqa: E402  the ledger's own semantics
import check_skill_contract as csc  # noqa: E402  where SKILL.md must carry the untrusted-data line
import registry  # noqa: E402  the release targets (TARGETS)

ROOT = HERE.parent.parent
REGISTRY = HERE / "fleet_handfixes.json"
CANON = HERE / "handfix_replay"
GENERATED = "DO NOT EDIT"
SLUG = re.compile(r"[a-z0-9][a-z0-9-]*")
EMDASH = chr(0x2014)  # generated code carries it; committed files may not


def tag(hid: str) -> str:
    return f"Hand-fix (handfixes.json {hid})"


# --------------------------------------------------------------------------- #
# Small Go helpers (comment- and string-aware, no parser dependency).
# --------------------------------------------------------------------------- #

def code_only(rel: str, text: str) -> str:
    stripped, _ = chf.strip_comments(rel, text)
    return text if stripped is None else stripped


TOP_FUNC = re.compile(r"^func [^\n]*\{\n.*?^\}\n", re.S | re.M)


def func_spans(text: str, name: str) -> list[tuple[int, int]]:
    out = []
    for m in TOP_FUNC.finditer(text):
        if re.match(r"func (?:\([^)]*\) )?(?:%s)\(" % name, m.group(0)):
            out.append((m.start(), m.end()))
    return out


DECL_START = re.compile(r"^(func|var|const|type)\b")


def go_decls(text: str, rel: str = "x.go") -> list[dict]:
    """Top-level declarations: kind, name (None for a grouped block), and the
    [start, end) span including the doc comment directly above it."""
    masked = code_only(rel, text)
    masked = re.sub(r'"(?:\\.|[^"\\\n])*"|`[^`]*`|\'(?:\\.|[^\'\\\n])*\'',
                    lambda m: re.sub(r"[^\n]", "x", m.group(0)), masked)
    lines = text.splitlines(keepends=True)
    mlines = masked.splitlines(keepends=True)
    offs, pos = [], 0
    for ln in lines:
        offs.append(pos)
        pos += len(ln)
    out, i, depth = [], 0, 0
    while i < len(lines):
        if depth == 0 and DECL_START.match(lines[i]):
            start_line = i
            while start_line > 0 and lines[start_line - 1].startswith("//"):
                start_line -= 1
            head = lines[i]
            kind = DECL_START.match(head).group(1)
            m = re.match(r"func (?:\(\s*\w*\s*\*?(\w+)[^)]*\)\s*)?(\w+)", head) if kind == "func" else \
                re.match(r"(?:var|const|type)\s+(\w+)", head)
            if kind == "func":
                name = f"{m.group(1)}.{m.group(2)}" if m and m.group(1) else (m.group(2) if m else None)
            else:
                name = m.group(1) if m and m.group(1) != "(" else None
                if re.match(r"(?:var|const|type)\s*\(", head):
                    name = None
            d = 0
            j = i
            while True:
                d += mlines[j].count("{") + mlines[j].count("(") - mlines[j].count("}") - mlines[j].count(")")
                if d <= 0:
                    break
                j += 1
                if j >= len(lines):
                    break
            end = offs[j] + len(lines[j]) if j < len(lines) else len(text)
            out.append({"kind": kind, "name": name, "start": offs[start_line], "end": end})
            i = j + 1
            continue
        depth += mlines[i].count("{") - mlines[i].count("}") if depth or not DECL_START.match(lines[i]) else 0
        i += 1
    return out


IMPORT_BLOCK = re.compile(r"^import \(\n(.*?)^\)\n", re.S | re.M)


def prune_unused_imports(text: str, rel: str) -> str:
    m = IMPORT_BLOCK.search(text)
    if not m:
        return text
    rest = code_only(rel, text[:m.start()] + text[m.end():])
    keep = []
    for line in m.group(1).splitlines(keepends=True):
        spec = re.match(r'\s*(?:(\w+|_|\.)\s+)?"([^"]+)"', line)
        if not spec:
            keep.append(line)
            continue
        alias, path = spec.group(1), spec.group(2)
        if alias in ("_", "."):
            keep.append(line)
            continue
        name = alias or re.sub(r"^v\d+$", "", path.rsplit("/", 1)[-1]) or path.rsplit("/", 2)[-2]
        if re.search(r"\b%s\." % re.escape(name), rest):
            keep.append(line)
    body = "".join(keep)
    if not body.strip():
        return text[:m.start()] + text[m.end():]
    return text[:m.start()] + "import (\n" + body + ")\n" + text[m.end():]


def add_import(text: str, path: str) -> str:
    if f'"{path}"' in text:
        return text
    m = IMPORT_BLOCK.search(text)
    if not m:
        return text
    return text[:m.end(1)] + f'\t"{path}"\n' + text[m.end(1):]


def package_decl_names(cli: Path, pkg_dir: str, skip: str, texts: dict) -> dict[str, str]:
    """name -> file (skill-relative) for every top-level declaration in the
    package's other non-test files, as planned."""
    names: dict[str, str] = {}
    d = cli / pkg_dir
    for f in sorted(d.glob("*.go")) if d.is_dir() else []:
        rel = f"cli/{pkg_dir}/{f.name}"
        if f.name.endswith("_test.go") or rel == skip:
            continue
        t = texts.get(rel, f.read_text(encoding="utf-8", errors="replace"))
        for decl in go_decls(t, rel):
            if decl["name"]:
                names.setdefault(decl["name"], rel)
    return names


def semver(v: str) -> tuple:
    """A sort key with SemVer 2.0 precedence (Go module versions follow it): a
    pre-release sorts below its release, and pre-release identifiers compare
    one by one, numeric ones as numbers and below alphanumeric ones."""
    m = re.match(r"v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$", v or "")
    if not m:
        return (0, 0, 0, 0, ())
    pre = m.group(4)
    ids = tuple((0, int(x), "") if x.isdigit() else (1, 0, x) for x in pre.split(".")) if pre else ()
    return (int(m.group(1)), int(m.group(2)), int(m.group(3)), 0 if pre else 1, ids)


# --------------------------------------------------------------------------- #
# The plan for one connector.
# --------------------------------------------------------------------------- #

class Plan:
    def __init__(self, root: Path, slug: str, base: str, registry: dict):
        self.root, self.slug, self.base, self.registry = root, slug, base, registry
        self.skill = root / "skills" / slug
        self.cli = self.skill / "cli"
        self.texts: dict[str, str] = {}
        self.orig: dict[str, str] = {}
        self.made: list[str] = []
        self.notes: list[str] = []
        self.needs_hand: list[tuple[str, str]] = []
        self.gates: list[tuple[str, dict]] = []
        self.tests: dict[str, set[str]] = {}
        self.floor_raises: list[tuple[str, str | None, str]] = []
        self.unsafe: set[str] = set()
        self.module = ""
        m = re.search(r"^module (\S+)", self.read("cli/go.mod") or "", re.M)
        if m:
            self.module = m.group(1)
        self.version, self.version_why = chf.recorded_press_version(self.skill)
        self._base_cache: dict[str, str | None] = {}
        self.relocated: dict[str, str] = {}
        self.retired_files: set[str] = set()
        self.pins: dict[str, list[dict]] = {}
        self.keep_as: dict[str, str] = {}
        self.relocated_files: dict[str, str] = {}
        self.deleted: set[str] = set()

    # files (skill-relative paths)
    def safe(self, rel: str) -> bool:
        """`rel` names a file inside this connector: relative, no `.` or `..`
        part, no symlink on the way. Anything else is never read or written."""
        parts = rel.split("/") if rel else []
        if not parts or rel.startswith("/") or "\\" in rel or any(x in ("", ".", "..") for x in parts):
            ok = False
        else:
            q, ok = self.skill, True
            for x in parts:
                q = q / x
                if q.is_symlink():
                    ok = False
                    break
        if not ok and rel not in self.unsafe:
            self.unsafe.add(rel)
            self.hand("path", f"{rel!r}: not a plain path inside skills/{self.slug}/, so it is never read or written")
        return ok

    def read(self, rel: str) -> str | None:
        if rel in self.texts:
            return self.texts[rel]
        if not self.safe(rel):
            return None
        p = self.skill / rel
        if not p.is_file():
            return None
        t = p.read_text(encoding="utf-8", errors="replace")
        self.orig.setdefault(rel, t)
        self.texts[rel] = t
        return t

    def exists(self, rel: str) -> bool:
        return self.read(rel) is not None

    def write(self, rel: str, text: str, label: str) -> None:
        if not self.safe(rel):
            return
        if rel not in self.orig:
            self.orig[rel] = (self.skill / rel).read_text(encoding="utf-8") if (self.skill / rel).is_file() else ""
        if self.texts.get(rel) != text:
            self.texts[rel] = text
            self.made.append(f"{rel}: {label}")

    def write_restored(self, site: str, rel: str, text: str, label: str) -> bool:
        """Write a whole file copied from the pre-reprint revision, only where
        the reprint left a gap. Every such copy goes through here. A file the
        vendored tree carries is never replaced, because the reprint may carry
        a fix the pre-reprint copy lacks. This reads the tree itself, so a
        caller that misjudged presence cannot overwrite one. A carried copy
        that differs is named for a person (exit 1). True when written."""
        if not self.safe(rel):
            return False
        if (self.skill / rel).is_file() or rel in self.texts:
            if self.read(rel) != text:
                self.hand(site, f"{rel}: the reprint carries its own copy, which differs from {self.base}'s; "
                                f"replay never replaces a reprinted file with its pre-reprint copy. Diff the "
                                f"two, keep what the reprint fixed, wire the hand-fix by hand and update its asserts")
            return False
        self.write(rel, text, label)
        return True

    def delete(self, rel: str, label: str) -> None:
        if self.safe(rel) and (self.skill / rel).is_file() and rel not in self.deleted:
            self.deleted.add(rel)
            self.made.append(f"{rel}: removed ({label})")

    def at_base(self, rel: str) -> str | None:
        if not self.safe(rel):
            return None
        if rel not in self._base_cache:
            try:
                p = subprocess.run(["git", "-C", str(self.root), "show", f"{self.base}:skills/{self.slug}/{rel}"],
                                   capture_output=True, text=True)
                self._base_cache[rel] = p.stdout if p.returncode == 0 else None
            except OSError:
                self._base_cache[rel] = None
        return self._base_cache[rel]

    def pin(self, hid: str, rel: str, needle: str, absent: bool = False, count: int = 1) -> None:
        """Record a ledger assert for an edit this run made, so it is protected
        on the next reprint like the rest of the entry."""
        a = {"file": rel, "not_contains": needle} if absent else \
            {"file": rel, "contains": needle, "min_count": count, "code_only": True}
        self.pins.setdefault(hid, []).append(a)

    def hand(self, site: str, msg: str) -> None:
        self.needs_hand.append((site, msg))

    def present(self, rel: str, marker: str, scope: str | None = None) -> bool:
        s = self.read(rel) or ""
        spans = func_spans(s, scope) if scope else [(0, len(s))]
        return any(marker in code_only(rel, s[a:b]) for a, b in spans)

    def edit(self, site: str, rel: str, label: str, before: str, after: str, marker: str,
             scope: str | None = None, required: bool = True) -> bool:
        """Replace `before` with `after` once (inside `scope` when given). True
        when the edit is now present; a missing or ambiguous anchor is named."""
        if self.present(rel, marker, scope):
            return True
        s = self.read(rel)
        if s is None:
            if required:
                self.hand(site, f"{rel}: missing, so {label} cannot be wired")
            return False
        spans = func_spans(s, scope) if scope else [(0, len(s))]
        hits = [(a, b) for a, b in spans for _ in range(s[a:b].count(before))]
        if len(hits) == 1:
            a, b = hits[0]
            new = s[:a] + s[a:b].replace(before, after, 1) + s[b:]
            if marker not in code_only(rel, new):
                self.hand(site, f"{rel}: {label}: the anchor sits in a comment, so the edit would not wire it")
                return False
            self.write(rel, new, label)
            return True
        where = f" in {scope}" if scope else ""
        if len(hits) > 1:
            self.hand(site, f"{rel}: {label}: its anchor appears {len(hits)} times{where}, so the site is ambiguous")
        elif required:
            self.hand(site, f"{rel}: {label}: anchor not found{where}")
        return False

    def add_tests_from(self, rel: str) -> None:
        if not rel.endswith("_test.go") or not rel.startswith("cli/"):
            return
        text = self.read(rel) or ""
        names = re.findall(r"^func (Test\w+)\(t \*testing\.T\)", text, re.M)
        if names:
            self.tests.setdefault(os.path.dirname(rel[len("cli/"):]), set()).update(names)

    def restore(self, site: str, rel: str, dedupe: bool = False) -> bool:
        """Bring back a hand-written file the press does not generate, from the
        pre-reprint revision. A file that was generated there is not restored:
        the press dropped or renamed it, and a person must decide. A file the
        reprint carries is kept as printed; the entry's asserts then decide."""
        if self.exists(rel):
            self.add_tests_from(rel)
            return True
        old = self.at_base(rel)
        if old is None:
            self.hand(site, f"{rel}: missing here and at {self.base}, so there is nothing to restore")
            return False
        if GENERATED in old[:600]:
            self.hand(site, f"{rel}: a generated file at {self.base} that this print no longer emits; "
                            f"the press renamed or dropped it, so wire the fix by hand")
            return False
        text = old
        if dedupe and rel.endswith(".go") and not rel.endswith("_test.go"):
            text = self.dedupe(rel, text)
        if not self.write_restored(site, rel, text, f"restored from {self.base}"):
            return False
        self.add_tests_from(rel)
        self.restore_dependencies(site, rel, text)
        return True

    def restore_dependencies(self, site: str, rel: str, text: str) -> None:
        """A restored file may call an exported symbol of another internal
        package that only a hand-written file declared before the reprint (the
        shared secret funnel's cliutil.FunnelWithhold, say). Restore that file
        too, one level, so the restored code builds; anything deeper is left to
        the build proof, which names it."""
        if not rel.endswith(".go") or not self.module:
            return
        code = code_only(rel, text)
        imports = dict(re.findall(r'(?m)^\s*(?:(\w+)\s+)?"%s/internal/([\w/]+)"' % re.escape(self.module), code))
        aliases = {}
        for alias, pkg in re.findall(r'(?m)^\s*(?:(\w+)\s+)?"%s/internal/([\w/]+)"' % re.escape(self.module), code):
            aliases[alias or pkg.rsplit("/", 1)[-1]] = pkg
        for name, pkg in aliases.items():
            used = set(re.findall(r"\b%s\.([A-Z]\w*)\b" % re.escape(name), code))
            if not used:
                continue
            have = package_decl_names(self.cli, f"internal/{pkg}", "", self.texts)
            missing = {u for u in used if u not in have}
            if not missing:
                continue
            listing = subprocess.run(["git", "-C", str(self.root), "ls-tree", "--name-only", self.base,
                                      f"skills/{self.slug}/cli/internal/{pkg}/"], capture_output=True, text=True)
            for path in listing.stdout.split():
                dep = path[len(f"skills/{self.slug}/"):]
                if not dep.endswith(".go") or dep.endswith("_test.go") or self.exists(dep):
                    continue
                old = self.at_base(dep) or ""
                if GENERATED in old[:600]:
                    continue
                declared = {d["name"] for d in go_decls(old, dep) if d["name"]}
                if declared & missing and self.write_restored(
                        site, dep, old, f"restored from {self.base} (declares {', '.join(sorted(declared & missing))} "
                                        f"for {rel})"):
                    missing -= declared

    def dedupe(self, rel: str, text: str) -> str:
        pkg = os.path.dirname(rel[len("cli/"):])
        have = package_decl_names(self.cli, pkg, rel, self.texts)
        dropped = []
        for decl in sorted(go_decls(text, rel), key=lambda d: -d["start"]):
            if decl["name"] and decl["name"] in have:
                if decl["name"] in self.keep_as:
                    # the press's copy is weaker: keep this one under its own name
                    new = self.keep_as[decl["name"]]
                    body = text[decl["start"]:decl["end"]]
                    body = re.sub(r"\b%s\b" % re.escape(decl["name"]), new, body)
                    text = text[:decl["start"]] + body + text[decl["end"]:]
                    self.notes.append(f"{rel}: kept the hand-fix {decl['name']} as {new}: the press's "
                                      f"{decl['name']} is weaker")
                    self.relocated[decl["name"]] = have[decl["name"]]
                    continue
                text = text[:decl["start"]] + text[decl["end"]:]
                dropped.append((decl["name"], have[decl["name"]]))
        if dropped:
            text = re.sub(r"\n{3,}", "\n\n", prune_unused_imports(text, rel))
            for name, home in dropped:
                self.relocated[name] = home
            self.notes.append(f"{rel}: dropped {', '.join(n for n, _ in reversed(dropped))}: the press now "
                              f"generates them")
        return text


def render(template: str, **subs: str) -> str:
    text = (CANON / template).read_text(encoding="utf-8").replace("{{EMDASH}}", EMDASH)
    for k, v in subs.items():
        text = text.replace(k, v)
    return text


def failing_asserts(p: Plan, asserts: list[dict]) -> list[dict]:
    """The asserts that do NOT hold on the planned tree (check_handfixes semantics)."""
    bad = []
    for a in asserts:
        text = p.read(a.get("file", ""))
        if text is None:
            bad.append(a)
            continue
        if "contains" in a:
            hay = code_only(a["file"], text) if a.get("code_only") is True else text
            if hay.count(a["contains"]) < int(a.get("min_count", 1)):
                bad.append(a)
                continue
        if "not_contains" in a and a["not_contains"] in text:
            bad.append(a)
    return bad


# --------------------------------------------------------------------------- #
# Recipes. Each re-applies one id on a press 4.34.0 or 4.34.2 tree and returns the
# needles (substrings) of entry asserts it makes obsolete, with why.
# --------------------------------------------------------------------------- #

def r_derive_lock(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/learn/derive_test.go"
    cur = p.read(rel)
    if cur is None:
        p.hand("derive-test", f"{rel}: missing, so the derive-lock tests cannot be made deterministic")
        return {}
    want = render("derive_test.go.tmpl", MODULE=p.module)
    if cur != want:
        digest = derive_digest(cur, p.module)
        if digest not in DERIVE_GENERATED:
            p.hand("derive-test", f"{rel}: differs from the generated shape this recipe knows (sha256 {digest[:12]}); "
                                  f"merge tools/maintainer/handfix_replay/derive_test.go.tmpl by hand")
            return {}
        p.write(rel, want, "derive-lock tests wait on state, not fixed windows")
    p.add_tests_from(rel)
    return {}


def derive_digest(text: str, module: str) -> str:
    """sha256 of a derive_test.go with the module path normalized and a leading
    copyright line dropped. The press stamps whoever printed the file on that
    line (a print carries its printer's owner, main the project's), so the line
    says nothing about the shape; the body is what the recipe must recognise."""
    if module:
        text = text.replace(module, "MODULE")
    if text.startswith("// Copyright "):
        text = text.partition("\n")[2]
    return hashlib.sha256(text.encode()).hexdigest()


# derive_digest of the generated derive_test.go: one body on press 4.33.5,
# 4.34.0 and 4.34.2 (measured on salesbuildr, pax8, liongard and backup-radar
# renders on 4.34.0 and 4.34.2, under two printer owner lines).
DERIVE_GENERATED = {"d9addaa057243f0dec7fedb228fc63b10149c34fcdf2b8ad1d6c4288587411d4"}

OAUTH_FOLD = "\tif !strings.EqualFold(target.Hostname(), origin.Hostname()) {\n"
OAUTH_HOST = ("\t// Hand-fix (handfixes.json token-request-stays-on-origin): hosts compare\n"
              "\t// the way the network resolves them, not with Unicode case folding.\n"
              "\tif !oauthTokenSameHost(target.Hostname(), origin.Hostname()) {\n")
OAUTH_HELPER = """
// oauthTokenSameHost compares two URL hostnames the way the network resolves
// them. An IP literal must be the same address, IPv6 zone included (Linux
// interface names are case-sensitive). A DNS name folds ASCII case only;
// strings.EqualFold also folds Unicode (the Kelvin sign equals k), which no
// resolver does. Hand-fix (handfixes.json token-request-stays-on-origin).
func oauthTokenSameHost(a, b string) bool {
	ipA, errA := netip.ParseAddr(a)
	ipB, errB := netip.ParseAddr(b)
	if errA == nil || errB == nil {
		return errA == nil && errB == nil && ipA == ipB
	}
	for _, s := range []string{a, b} {
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				return a == b
			}
		}
	}
	return strings.EqualFold(a, b)
}
"""


def r_token_host(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cliutil/oauth_token.go"
    if not p.edit("token-host", rel, "token-origin hosts compare like the network", OAUTH_FOLD, OAUTH_HOST,
                  "if !oauthTokenSameHost(target.Hostname(), origin.Hostname()) {", "oauthTokenSameOrigin"):
        return {}
    s = p.read(rel)
    if not func_spans(s, "oauthTokenSameHost"):
        span = func_spans(s, "oauthTokenSameOrigin")
        if len(span) != 1:
            p.hand("token-host", f"{rel}: oauthTokenSameOrigin is not one top-level function")
            return {}
        s = s[:span[0][1]] + OAUTH_HELPER + s[span[0][1]:]
        p.write(rel, add_import(s, "net/netip"), "oauthTokenSameHost helper")
    p.pin(hid, rel, "if !oauthTokenSameHost(target.Hostname(), origin.Hostname()) {")
    p.pin(hid, rel, "func oauthTokenSameHost(a, b string) bool {")
    restore_entry_files(p, hid, entry)
    return {}


DRY_LOGIN = ("\t\t\ttok, err := mintClientCredentialsToken(tokenHTTP, tokenURL, clientID, clientSecret)\n",
             "(dry run - no request sent, nothing saved)",
             "\t\t\t// {tag}: a preview never sends the secret or writes credentials.\n"
             "\t\t\tif flags.dryRun {{\n"
             "\t\t\t\tfmt.Fprintf(cmd.ErrOrStderr(), \"POST %s\\n(dry run - no request sent, nothing saved)\\n\", tokenURL)\n"
             "\t\t\t\treturn nil\n\t\t\t}}\n", "newAuthLoginCmd")
DRY_SET = ("\t\t\tif err := cfg.SaveTokens(\"\", \"\", token, \"\", cfg.TokenExpiry); err != nil {\n",
           "(dry run - nothing saved)",
           "\t\t\t// {tag}: a preview saves nothing.\n"
           "\t\t\tif flags.dryRun {{\n"
           "\t\t\t\tfmt.Fprintf(cmd.ErrOrStderr(), \"would save the token to %s\\n(dry run - nothing saved)\\n\", cfg.Path)\n"
           "\t\t\t\treturn nil\n\t\t\t}}\n", "newAuthSetTokenCmd")
DRY_LOGOUT = ("\t\t\tif err := cfg.ClearTokens(); err != nil {\n",
              "(dry run - nothing changed)",
              "\t\t\t// {tag}: a preview clears nothing.\n"
              "\t\t\tif flags.dryRun {{\n"
              "\t\t\t\tfmt.Fprintf(cmd.ErrOrStderr(), \"would clear the stored credentials (%s)\\n(dry run - nothing changed)\\n\", cfg.Path)\n"
              "\t\t\t\treturn nil\n\t\t\t}}\n", "newAuthLogoutCmd")
SET_TOKEN_POSITIONAL = re.compile(r'run\("", "auth", "set-token", "([^"\\]+)"((?:, "[^"]*")*)\)')


def r_auth_dry_run(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/auth.go"
    # Every credential-writing command the print has honours --dry-run: one
    # behavior class, proven by the restored tests. A command whose message
    # the ledger pins is required; the others are wired where the print has them.
    wanted = {a.get("contains") for a in entry.get("asserts", []) if a.get("file") == rel}
    gen = p.read(rel) or ""
    for anchor, marker, block, scope in (DRY_LOGIN, DRY_SET, DRY_LOGOUT):
        if marker not in wanted and anchor not in func_text(gen, scope):
            continue
        if p.edit(f"dry-run:{scope}", rel, f"{scope} honours --dry-run", anchor,
                  block.format(tag=tag(hid)) + anchor, marker, scope):
            p.pin(hid, rel, marker)
    restore_entry_files(p, hid, entry)
    # Press 4.34.0 reads `auth set-token`'s token from stdin (cobra.NoArgs); a
    # restored test written for the positional form is moved to stdin.
    gen = p.read(rel) or ""
    if "readSecretFromStdin(cmd.InOrStdin())" in func_text(gen, "newAuthSetTokenCmd"):
        for t in [a["file"] for a in entry.get("asserts", []) if a.get("file", "").endswith("_test.go")]:
            s = p.read(t)
            if s and SET_TOKEN_POSITIONAL.search(s):
                p.write(t, SET_TOKEN_POSITIONAL.sub(r'run("\1\\n", "auth", "set-token"\2)', s),
                        "set-token test reads the token from stdin (press 4.34.0 shape)")
    return {"if !c.DryRun && needsClientCredentialsMint(c.Config) {":
            "press 4.34.0 skips the automatic mint under --dry-run itself; the restored TestDryRunNeverMintsAToken proves it"}


def func_text(s: str, name: str) -> str:
    spans = func_spans(s, name)
    return s[spans[0][0]:spans[0][1]] if spans else ""


DOCTOR_SUGGEST = re.compile(
    r'(?m)^(\t+)suggestion := suggestReadCommand\(cmd\.Root\(\)\)\n'
    r'\1if suggestion != "" \{\n'
    r'\1\treport\["credentials"\] = fmt\.Sprintf\("present, not verified\. Run `%s %s` to confirm the token works end-to-end\.", "([^"]+)", suggestion\)\n'
    r'\1\} else \{\n'
    r'\1\treport\["credentials"\] = "present, not verified\. Run any read command to confirm the token works end-to-end\."\n'
    r'\1\}\n')
DOCTOR_HELPER_SIGS = (
    "func doctorProbeCredentials(ctx context.Context, c *client.Client, root *cobra.Command, bin string, report map[string]any) {",
    "func doctorUnexpectedStatus(status int, path string, report map[string]any) {",
    "const doctorBaseURLEnv = ",
)
DOCTOR_NOAUTH = f"// No auth configured {EMDASH} skip credential validation\n"
DOCTOR_VERIFY_WARN = ('report["credentials"] = fmt.Sprintf("WARN not verified (HTTP %d from %s) '
                      f'{EMDASH} probe reached a non-auth endpoint; set auth.verify_path to a known-good '
                      'authenticated GET", authAPIErr.StatusCode, verifyPath)\n')
DOCTOR_PLACEHOLDER = 'report["api"] = "not configured (base_url is a placeholder)"\n'


def r_doctor(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/doctor.go"
    p.keep_as["doctorBaseURLIsPlaceholder"] = "doctorBaseURLIsShippedPlaceholder"
    if not restore_entry_files(p, hid, entry, dedupe=True):
        return {}
    helper = code_only("x.go", p.read("cli/internal/cli/doctor_verdict.go") or "")
    missing = [sig for sig in DOCTOR_HELPER_SIGS if sig not in helper]
    if missing:
        p.hand("doctor-variant", "cli/internal/cli/doctor_verdict.go is this connector's own variant (lacks "
                                 + "; ".join(m.split("(")[0] for m in missing) + "), so doctor.go is wired by hand")
        return {}
    s = p.read(rel)
    if s is None:
        p.hand("doctor", f"{rel}: missing")
        return {}
    if "doctorProbeCredentials(cmd.Context()" not in code_only(rel, s):
        hits = list(DOCTOR_SUGGEST.finditer(s))
        if len(hits) == 1:
            m = hits[0]
            ind = m.group(1)
            s = (s[:m.start()] + f"{ind}// {tag(hid)}: probe the credential instead of guessing.\n"
                 f'{ind}doctorProbeCredentials(cmd.Context(), c, cmd.Root(), "{m.group(2)}", report)\n' + s[m.end():])
            p.write(rel, s, "doctor probes the credential")
            p.pin(hid, rel, "doctorProbeCredentials(cmd.Context(), c, cmd.Root(),")
        elif len(hits) > 1:
            p.hand("doctor-probe", f"{rel}: the generated credential suggestion appears {len(hits)} times")
        else:
            # The print probes the credential itself (auth.verify_path); its
            # non-auth branch still calls a 404 a credential WARN. Route that
            # status through doctorUnexpectedStatus so a 404 names a wrong base URL.
            n = s.count(DOCTOR_VERIFY_WARN)
            if n == 1:
                ind = re.search(r"(?m)^(\t+)" + re.escape(DOCTOR_VERIFY_WARN), s).group(1)
                s = s.replace(ind + DOCTOR_VERIFY_WARN,
                              f"{ind}// {tag(hid)}: a 404 here means base_url is not the API root.\n"
                              f"{ind}doctorUnexpectedStatus(authAPIErr.StatusCode, verifyPath, report)\n", 1)
                p.write(rel, s, "doctor reads an unexpected probe status")
                p.pin(hid, rel, "doctorUnexpectedStatus(authAPIErr.StatusCode, verifyPath, report)")
            elif "doctorUnexpectedStatus(authAPIErr.StatusCode" not in code_only(rel, s):
                p.hand("doctor-probe", f"{rel}: neither generated credential shape this recipe knows is here "
                                       f"(suggestion block: 0, verify_path WARN line: {n})")
    s = p.read(rel)
    line = next((ln for ln in s.splitlines(keepends=True) if ln.strip() == DOCTOR_NOAUTH.strip()), None)
    marker = 'report["credentials"] = "ERROR not verified: no credential is configured, so nothing was probed."'
    if line and marker not in s:
        ind = line[:len(line) - len(line.lstrip("\t"))]
        p.edit("doctor-noauth", rel, "doctor names an absent credential", line,
               line + f"{ind}{marker}\n", marker)
    if line or marker in (p.read(rel) or ""):
        p.pin(hid, rel, marker)
    s = p.read(rel)
    named = 'report["api"] = "not configured (base_url is a placeholder); set " + doctorBaseURLEnv + " to your own instance URL"'
    if DOCTOR_PLACEHOLDER.strip() in s and named not in s:
        p.edit("doctor-placeholder", rel, "doctor names the base-URL variable",
               DOCTOR_PLACEHOLDER, named + "\n", named)
    if named in (p.read(rel) or ""):
        p.pin(hid, rel, named)
    shipped = "doctorBaseURLIsShippedPlaceholder("
    if shipped in code_only("x.go", p.read("cli/internal/cli/doctor_verdict.go") or ""):
        if DOCTOR_TEMPLATED_SHAPE in code_only(rel, p.read(rel) or ""):
            return doctor_templated(p, hid, rel)
        p.edit("doctor-shipped", rel, "doctor also refuses the shipped placeholder base_url",
               "if cfg != nil && doctorBaseURLIsPlaceholder(cfg.BaseURL) {",
               "if cfg != nil && (doctorBaseURLIsPlaceholder(cfg.BaseURL) || doctorBaseURLIsShippedPlaceholder(cfg.BaseURL)) {",
               "doctorBaseURLIsShippedPlaceholder(cfg.BaseURL)")
        p.pin(hid, rel, "doctorBaseURLIsShippedPlaceholder(cfg.BaseURL)")
        p.pin(hid, "cli/internal/cli/doctor_verdict.go", "func doctorBaseURLIsShippedPlaceholder(base string) bool {")
    return {}


# Press 4.34.x on a spec with endpoint template variables ({tenant}, {instance})
# checks the RESOLVED base URL. config.Load fills each variable the operator left
# unset with its spec default, so the shipped placeholder has no braces left and
# its host can look real or answer through wildcard DNS: neither the press's
# check nor the cfg.BaseURL wiring above can see it.
DOCTOR_TEMPLATED_SHAPE = "doctorBase = client.ResolvedBaseURL(cfg.BaseURL, cfg.TemplateVars)"
DOCTOR_TEMPLATED_IF = "if doctorBaseURLIsPlaceholder(doctorBase) {"
GO_STRING = r'"(?:[^"\\\n]|\\.)*"'
CONFIG_BASE_URL = re.compile(r"(?m)^\s*BaseURL:\s+(%s),\s*$" % GO_STRING)
DOCTOR_TEMPLATE_FUNC = "func doctorBaseURLIsShippedTemplate(base string) bool {"

# Every line of the config package that names TemplateVars must be one of these
# (copies between config views, the field, the empty map), or a write
# template_var_defaults reads positively. Anything else could give a variable a
# value the recipe cannot see, so it is named for a person, never taken for
# "no default".
TV_NAME = re.compile(r"\bTemplateVars\b")
TV_BENIGN = [re.compile(x) for x in (
    r"^TemplateVars\s+map\[string\]string\s+`[^`]*`$",
    r"^if cfg\.TemplateVars == nil \{$",
    r"^cfg\.TemplateVars = map\[string\]string\{\}$",
    r"^\w+(?:\.\w+)*\.TemplateVars = cloneStringMap\(\w+(?:\.\w+)*\.TemplateVars\)$",
    r"^TemplateVars:\s+c\.TemplateVars,$",
)]
TV_SET = re.compile(r'^cfg\.TemplateVars\["(\w+)"\] = (.+)$')
TV_ENV_IF = re.compile(r'^if v := strings\.TrimSpace\((?:os\.Getenv|cliutil\.EnvOverride)\("[A-Z0-9_]+"\)\); v != "" \{$')
TV_ENV_RHS = ("normalizeEndpointTemplateValue(v)", "v")
TV_EMPTY_IF = r'^\} else if strings\.TrimSpace\(cfg\.TemplateVars\["%s"\]\) == "" \{$'
TV_VERIFY_DEF = re.compile(r'(?m)^\s*verifyMode := os\.Getenv\("PRINTING_PRESS_VERIFY"\) == "1"\s*$')


def template_var_defaults(p: Plan) -> tuple[dict[str, str], list[str]]:
    """({name: Go string literal}, unknown lines): the value config.Load gives
    each template variable when the operator sets nothing, read positively.

    A variable gets a default only in the press's two shapes, directly after
    the branch that reads its environment variable:
        if v := strings.TrimSpace(<os.Getenv|cliutil.EnvOverride>("ENV")); v != "" {
            cfg.TemplateVars["name"] = <normalizeEndpointTemplateValue(v)|v>
        } else if strings.TrimSpace(cfg.TemplateVars["name"]) == "" {   (press 4.34.x)
        } else {                                                        (older press)
            cfg.TemplateVars["name"] = "literal"
        }
    `} else if verifyMode {` (only the press verifier sets a placeholder) is
    read as no default. Every other line that names TemplateVars is returned
    as unknown, so the caller fails closed instead of guessing."""
    defaults: dict[str, str] = {}
    unknown: list[str] = []
    d = p.cli / "internal" / "config"
    for f in sorted(d.glob("*.go")) if d.is_dir() else []:
        rel = f"cli/internal/config/{f.name}"
        if f.name.endswith("_test.go"):
            continue
        code = code_only(rel, p.read(rel) or "")
        lines = [ln.strip() for ln in code.splitlines() if ln.strip()]
        for i, line in enumerate(lines):
            if not TV_NAME.search(line) or any(b.match(line) for b in TV_BENIGN):
                continue
            if re.match(TV_EMPTY_IF % r"\w+", line):
                continue  # judged with the write that follows it
            m = TV_SET.match(line)
            prev = lines[i - 1] if i else ""
            if m and m.group(2) in TV_ENV_RHS and TV_ENV_IF.match(prev):
                continue
            if m and re.fullmatch(GO_STRING, m.group(2)) and i >= 3 and i + 1 < len(lines) and lines[i + 1] == "}":
                name, lit = m.groups()
                env = TV_SET.match(lines[i - 2])
                chained = env and env.group(1) == name and env.group(2) in TV_ENV_RHS and TV_ENV_IF.match(lines[i - 3])
                if chained and (prev == "} else {" or re.match(TV_EMPTY_IF % re.escape(name), prev)) \
                        and name not in defaults:
                    defaults[name] = lit
                    continue
                if chained and prev == "} else if verifyMode {" and TV_VERIFY_DEF.search(code):
                    continue
            unknown.append(f"{rel}: {line}")
    return defaults, unknown


def doctor_template_helper(base_lit: str, defaults: list[tuple[str, str]], hid: str) -> str:
    pairs = "".join(f'\t"{name}": {lit},\n' for name, lit in defaults)
    return (f"\n// doctorShippedTemplateBaseURL is the base URL this print ships, and\n"
            f"// doctorTemplateDefaults the value config.Load gives each of its template\n"
            f"// variables when the operator sets nothing (internal/config/config.go).\n"
            f"// Resolved together they are the shipped placeholder of a templated base\n"
            f"// URL: no braces are left, so doctorBaseURLIsPlaceholder cannot see it, and\n"
            f"// the host can look real or answer through wildcard DNS.\n"
            f"// {tag(hid)}.\n"
            f"const doctorShippedTemplateBaseURL = {base_lit}\n\n"
            f"var doctorTemplateDefaults = map[string]string{{\n{pairs}}}\n\n"
            f"// doctorBaseURLIsShippedTemplate reports whether base is the shipped\n"
            f"// templated base URL with every template variable still at its default.\n"
            f"{DOCTOR_TEMPLATE_FUNC}\n"
            f"\tshipped := client.ResolvedBaseURL(doctorShippedTemplateBaseURL, doctorTemplateDefaults)\n"
            f'\tif shipped == "" || strings.ContainsAny(shipped, "{{}}") {{\n'
            f"\t\treturn false\n\t}}\n"
            f'\treturn strings.EqualFold(strings.TrimRight(strings.TrimSpace(base), "/"), strings.TrimRight(shipped, "/"))\n'
            f"}}\n")


def doctor_templated(p: Plan, hid: str, rel: str) -> dict:
    """The doctor-verdict wiring for the templated shape: refuse the shipped
    placeholder of the resolved base (the restored hand-fix's checks, plus the
    template with every variable at its config.Load default), and drop the
    cfg.BaseURL needle the shape has no place for."""
    cfg_rel, helper_rel = "cli/internal/config/config.go", "cli/internal/cli/doctor_verdict.go"
    cfg = code_only(cfg_rel, p.read(cfg_rel) or "")
    found, unknown = template_var_defaults(p)
    if unknown:
        p.hand("doctor-template", "the config package gives template variables values in a shape this recipe "
                                  "cannot read (" + "; ".join(unknown[:3]) + (" ..." if len(unknown) > 3 else "")
                                  + "), so the shipped-template guard cannot be wired; wire it by hand")
        return {}
    defaults = sorted(found.items())
    calls = ["doctorBaseURLIsPlaceholder(doctorBase)", "doctorBaseURLIsShippedPlaceholder(doctorBase)"]
    if defaults:
        bases = sorted(set(CONFIG_BASE_URL.findall(cfg)))
        if len(bases) != 1 or "{" not in bases[0]:
            p.hand("doctor-template", f"{cfg_rel}: the shipped base URL is not one templated BaseURL literal "
                                      f"({len(bases)} found), so the template-default placeholder cannot be wired")
            return {}
        names = set(re.findall(r"\{(\w+)\}", bases[0]))
        defaults = [(n, lit) for n, lit in defaults if n in names]
    if defaults:
        helper = p.read(helper_rel) or ""
        block = doctor_template_helper(bases[0], defaults, hid)
        if DOCTOR_TEMPLATE_FUNC not in code_only(helper_rel, helper):
            new = helper.rstrip("\n") + "\n" + block
            for imp in ("strings", f"{p.module}/internal/client"):
                new = add_import(new, imp)
            p.write(helper_rel, new, "doctor knows the shipped template and its defaults")
        elif not (f"const doctorShippedTemplateBaseURL = {bases[0]}\n" in helper
                  and all(re.search(r'(?m)^\s*"%s":\s+%s,$' % (n, re.escape(lit)), helper) for n, lit in defaults)):
            p.hand("doctor-template", f"{helper_rel}: doctorBaseURLIsShippedTemplate is there, but its base URL or "
                                      f"defaults are not this print's ({cfg_rel}); update them by hand")
            return {}
        calls.append("doctorBaseURLIsShippedTemplate(doctorBase)")
    after = "if " + " || ".join(calls) + " {"
    if not p.edit("doctor-shipped", rel, "doctor also refuses the shipped placeholder of a templated base_url",
                  DOCTOR_TEMPLATED_IF, after, after):
        return {}
    for call in calls[1:]:
        p.pin(hid, rel, call)
    p.pin(hid, helper_rel, "func doctorBaseURLIsShippedPlaceholder(base string) bool {")
    if defaults:
        p.pin(hid, helper_rel, DOCTOR_TEMPLATE_FUNC)
    return {"doctorBaseURLIsPlaceholder(cfg.BaseURL)":
            "this print checks the resolved base (doctorBase, press 4.34.x endpoint template variables); "
            "the doctorBase wiring is pinned instead"}


ALIAS_LINE = re.compile(r'(?m)^\t+Aliases:\s+\[\]string\{"create"\},\n')


USE_SHORT = re.compile(r'(?m)^\t+Use:\s+(".*?"),\n(?:.*\n){0,3}?\t+Short:\s+(".*?"),\n')


def find_command_file(p: Plan, rel: str) -> str | None:
    """The file in this print that defines the command `rel` defined before
    the reprint, matched by its Use and Short lines (the press renames files)."""
    old = p.at_base(rel) or ""
    m = USE_SHORT.search(old)
    if not m:
        return None
    hits = []
    for f in sorted((p.cli / "internal" / "cli").glob("*.go")):
        r = f"cli/internal/cli/{f.name}"
        s = p.read(r) or ""
        for n in USE_SHORT.finditer(s):
            if n.group(1) == m.group(1) and n.group(2) == m.group(2):
                hits.append(r)
    return hits[0] if len(hits) == 1 else None


def command_path(p: Plan, rel: str) -> list[str] | None:
    """The Cobra command path of the command a generated file defines: its
    own Use word, then each parent's, following AddCommand(newXCmd(...)) up to
    the root command. None when the chain is not plain."""
    s = p.read(rel) or ""
    m = re.search(r"^func (new\w+Cmd)\(", s, re.M)
    if not m:
        return None
    name, words = m.group(1), []
    files = sorted((p.cli / "internal" / "cli").glob("*.go"))
    for _ in range(12):
        body = None
        for f in files:
            text = p.read(f"cli/internal/cli/{f.name}") or ""
            span = func_spans(text, re.escape(name))
            if span:
                body = text[span[0][0]:span[0][1]]
                break
        use = re.search(r'Use:\s+"([^" ]+)', body or "")
        if not use:
            return None
        words.insert(0, use.group(1))
        parents = []
        for f in files:
            text = p.read(f"cli/internal/cli/{f.name}") or ""
            for hit in re.finditer(r"AddCommand\(%s\(" % re.escape(name), text):
                enclosing = [mm for mm in TOP_FUNC.finditer(text) if mm.start() <= hit.start() < mm.end()]
                if enclosing:
                    fn = re.match(r"func (?:\([^)]*\) )?(\w+)", enclosing[0].group(0))
                    parents.append(fn.group(1) if fn else None)
        if len(parents) != 1 or parents[0] is None:
            return None
        if parents[0] in ("newRootCmd", "RootCmd", "Execute"):
            return words
        name = parents[0]
    return None


def r_create_alias(p: Plan, hid: str, entry: dict) -> dict:
    files = [a["file"] for a in entry.get("asserts", []) if a.get("not_contains") == '[]string{"create"}']
    for rel in files:
        s = p.read(rel)
        if s is None:
            moved = find_command_file(p, rel)
            if moved is None:
                p.hand(f"create-alias:{rel}", f"{rel}: missing, and no file in this print defines the same command "
                                              f"(Use and Short); find it and remove its create alias by hand")
                continue
            p.relocated_files[rel] = moved
            p.notes.append(f"[{hid}] {rel} is {moved} in this print")
            rel, s = moved, p.read(moved)
        hits = ALIAS_LINE.findall(s)
        if len(hits) == 1:
            p.write(rel, ALIAS_LINE.sub("", s, count=1), "destructive command loses the create alias")
        elif '[]string{"create"}' in s:
            p.hand(f"create-alias:{rel}", f"{rel}: the create alias is not on one plain Aliases line")
        p.pin(hid, rel, '[]string{"create"}', absent=True)
    restore_entry_files(p, hid, entry, skip=set(files))
    # A generated command file is named after its command path
    # (alert_item_reset_x.go is `alert item reset x`), so a relocated command's
    # path in the restored test moves with it; running the test proves the move.
    for old, new in p.relocated_files.items():
        path = command_path(p, new)
        if path is None:
            continue  # the restored test then fails, and the proof names it
        before = ", ".join(f'"{w}"' for w in Path(old).stem.split("_"))
        after = ", ".join(f'"{w}"' for w in path)
        for rel in sorted({a["file"] for a in entry.get("asserts", []) if a.get("file", "").endswith("_test.go")}):
            s = p.read(rel) or ""
            if "{" + before + "}" in s:
                p.write(rel, s.replace("{" + before + "}", "{" + after + "}"),
                        f"test follows {Path(old).stem} to {Path(new).stem}")
    return {}


NCW_START = "// NoConfigWriteEnv is the environment switch"
NCW_LOGIN_REFUSE = ("\t\t\t// {tag}: a command whose whole purpose is to write a credential\n"
                    "\t\t\t// must not silently do nothing, so it refuses and names the variable.\n"
                    "\t\t\tif config.NoConfigWrite() {{\n"
                    "\t\t\t\treturn configErr(fmt.Errorf(\"%s is set, so no credential may be written to disk; "
                    "unset it and re-run to save one\", config.NoConfigWriteEnv))\n\t\t\t}}\n")
RUNE = "\t\tRunE: func(cmd *cobra.Command, args []string) error {\n"


def r_no_config_write(p: Plan, hid: str, entry: dict) -> dict:
    cfg = "cli/internal/config/config.go"
    s = p.read(cfg)
    if s is None:
        p.hand("ncw-config", f"{cfg}: missing")
        return {}
    if "func NoConfigWrite() bool {" not in code_only(cfg, s):
        old = p.at_base(cfg) or ""
        i = old.find(NCW_START)
        span = func_spans(old, r"saveCredentialMaterial")
        if i < 0 or len(span) != 1 or span[0][0] < i:
            p.hand("ncw-config", f"{cfg}: the switch is not at {p.base} in the shape this recipe carries "
                                 f"(NoConfigWriteEnv through saveCredentialMaterial)")
            return {}
        block = old[i:span[0][1]].replace("\treturn c.save()\n}", "\treturn c.saveCredentialsThenConfig()\n}")
        if "saveCredentialsThenConfig()" not in block:
            p.hand("ncw-config", f"{cfg}: saveCredentialMaterial at {p.base} does not end in the save this print uses")
            return {}
        anchor = "func (c *Config) SaveTokens("
        if s.count(anchor) != 1:
            p.hand("ncw-config", f"{cfg}: '{anchor}' appears {s.count(anchor)} times")
            return {}
        s = s.replace(anchor, block + "\n" + anchor, 1)
        p.write(cfg, s, "the no-config-write switch")
    if p.edit("ncw-save", cfg, "token saves go through the switch", "\treturn c.saveCredentialsThenConfig()\n}\n",
              "\treturn c.saveCredentialMaterial()\n}\n", "return c.saveCredentialMaterial()", "SaveTokens"):
        p.pin(hid, cfg, "return c.saveCredentialMaterial()")
        p.pin(hid, cfg, "func NoConfigWrite() bool {")
    auth = "cli/internal/cli/auth.go"
    if p.exists(auth):
        for scope in ("newAuthLoginCmd", "newAuthSetTokenCmd"):
            if not func_spans(p.read(auth), scope):
                continue
            p.edit(f"ncw-refuse:{scope}", auth, f"{scope} refuses under the switch", RUNE,
                   RUNE + NCW_LOGIN_REFUSE.format(tag=tag(hid)), "if config.NoConfigWrite() {", scope)
        p.pin(hid, auth, "if config.NoConfigWrite() {")
    # Press 4.34.0 resolves the MCP server's config through config.Load(""),
    # the CLI's own resolver (newMCPConfig), so the hand-fix's MCP half is
    # generated; the entry's tools.go assert keeps pinning it. Its test was
    # written against the old newMCPClient() and this connector's old config
    # format, so it is not restored.
    tools = p.read("cli/internal/mcp/tools.go") or ""
    native_mcp = "func newMCPConfig() (*config.Config, error) {\n\tcfg, err := config.Load(\"\")" in tools
    skip = {"cli/internal/mcp/mcp_config_resolution_test.go"} if native_mcp else set()
    restore_entry_files(p, hid, entry, skip=skip)
    restore_guide_section(p, hid, entry, NCW_GUIDE)
    return {"func TestMCPClientHonoursTheConfigEnvVar(":
            "press 4.34.0 resolves the MCP config through config.Load(\"\") itself (newMCPConfig); "
            "the tools.go assert pins it"} if native_mcp else {}


NCW_GUIDE = "### Keeping credentials off disk (optional)"
FENCE = re.compile(r" {0,3}(`{3,}|~{3,})(.*)$")
ATX = re.compile(r" {0,3}(#{1,6})(?:[ \t]|$)")


# New installs start read-only, existing installs keep working: every install
# guide a person or an agent copies from sets <PREFIX>_MCP_READ_ONLY=1 and says
# how to turn writes on (=0). The binary's default is unchanged (unset keeps
# every tool), so a config written before this never changes. onboard.py
# renders mcp-install.md with a placeholder for every env key and copies
# SKILL.md from the press, so a reprint drops both; this recipe puts them back.
# The .mcpb default is left alone: Claude Desktop (MCPB's reference resolver)
# applies a new bundle's default to every install that never set the field.
MRP_GUIDE = "mcp-install.md"
MRP_SKILL = "SKILL.md"
MRP_OPT_IN = "To let the agent change things in {vendor}, set `{var}` to `0` and restart your MCP host."
MRP_PARA = ("`{var}` is `1` in every JSON config on this page, so the server lists only its read-only tools. "
            + MRP_OPT_IN + " A config that never set it keeps every tool, as before.")
MRP_SKILL_NOTE = ("This registers the server read-only (`{var}=1`). To let the agent change things in {vendor}, "
                  "register it with `-e {var}=0` instead.")


def read_only_var(p: Plan) -> str | None:
    try:
        env = ((json.loads(p.read("manifest.json") or "{}").get("server") or {}).get("mcp_config") or {}).get("env") or {}
    except json.JSONDecodeError:
        return None
    keys = [k for k in env if re.fullmatch(r"[A-Z0-9_]+_MCP_READ_ONLY", k)]
    return keys[0] if len(keys) == 1 else None


def mrp_shell_code(s: str) -> tuple[str, bool]:
    """(the line before its comment, whether it holds a $ or backtick the shell
    would expand). As the shell reads it: a comment starts at an unquoted # that
    begins a word (`http#` is a word); $ and ` count outside single quotes,
    unless backslash-escaped."""
    q, i, prev, expands = "", 0, " ", False
    while i < len(s):
        c = s[i]
        if q == "'":
            q = "" if c == "'" else q
        elif c == "\\":
            i += 1
        elif c in "$`":
            expands = True
        elif c == '"':
            q = "" if q else '"'
        elif c == "'" and not q:
            q = "'"
        elif c == "#" and not q and prev in " \t;&|()<>":
            return s[:i], expands
        prev = c
        i += 1
    return s, expands


def mrp_ps_code(s: str) -> str:
    """A PowerShell line before its comment, as PowerShell reads it: # starts a
    comment at the start or after whitespace or ;, outside '...' and "...";
    a backtick escapes the next character (outside single quotes)."""
    q, i, prev = "", 0, " "
    while i < len(s):
        c = s[i]
        if q == "'":
            q = "" if c == "'" else q
        elif c == "`":
            i += 1
        elif c == '"':
            q = "" if q else '"'
        elif c == "'" and not q:
            q = "'"
        elif c == "#" and not q and prev in " \t;":
            return s[:i]
        prev = c
        i += 1
    return s


def mrp_shell_tokens(body: str, pass_through: bool = False) -> list[str] | None:
    """The words of one literal shell command, as the shell splits it, or None
    for anything else: an expansion ($, backtick), a separator or redirect, or a
    line that does not parse. A trailing comment is cut where the shell cuts it.
    pass_through: a registration may pass a variable on as `--env NAME="$NAME"`;
    that expansion reads a value and never runs code, so it reads as the literal
    NAME (keeping the name, so `-e VAR="$VAR"` is still not VAR=1)."""
    if pass_through:
        body = re.sub(r'(?<==)"\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})"', r'"\1\2"', body)
    code, expands = mrp_shell_code(body)
    if expands:  # an expansion can run code or reassign (${VAR:=0}); no guide needs one
        return None
    try:
        # A <placeholder> starts with a letter and holds no shell syntax (so not </dev/null; ...>).
        lx = shlex.shlex(re.sub(r"""<[A-Za-z][^<>;|&$`'"\n]*>""", "X", code), posix=True, punctuation_chars=True)
        lx.whitespace_split = True
        lx.commenters = ""  # mrp_shell_code cut the comment where the shell does
        toks = list(lx)
    except ValueError:
        return None
    return None if any(t and set(t) <= set(";&|()<>") for t in toks) else toks


MRP_PS_LITERAL = r"""(?:[A-Za-z0-9 \t<>:._/\\=,+-]|'[^'\n]*'|"[^"$`\n]*")*"""  # no $, backtick, ;, |, &, ( or @
# A registration may pass a variable through: "$env:NAME" inside double quotes expands, it never runs code.
MRP_PS_REG_LITERAL = r"""(?:[A-Za-z0-9 \t<>:._/\\=,+-]|'[^'\n]*'|"(?:[^"$`\n]|\$(?i:env):[A-Za-z_][A-Za-z0-9_]*\b(?!\())*")*"""
MRP_HOSTS = ("claude", "hermes", "openclaw", "codex")


# Flags the server's flag parser answers and exits on; a positional (help, version)
# stops the parser and the server starts. ponytail: the fleet's guides only use --help.
MRP_INFO = frozenset({"--help", "-h"})
MRP_HOST = re.compile(r"\b(?:claude|hermes|openclaw|codex)[ \t]+mcp[ \t]+(?:add|set)\b")


def mrp_names_binary(ln: str, binary: str | None) -> bool:
    # Case-insensitive: Windows runs abnormal-mcp.EXE (over-matching on Linux only checks more).
    return bool(binary) and re.search(r"(?<![A-Za-z0-9_.-])%s(?:-[A-Za-z0-9_]+)*(?:\.exe)?(?![A-Za-z0-9_.-])"
                                      % re.escape(binary), ln, re.I) is not None


def mrp_is_binary(word: str, binary: str) -> bool:
    """A word that runs the binary itself: any directory, then the name with an
    optional platform suffix and .exe."""
    return re.fullmatch(r"%s(?:-[A-Za-z0-9_]+)*(?:\.exe)?" % re.escape(binary), re.split(r"[/\\]", word)[-1], re.I) is not None


def mrp_logical_lines(lang: str, text: str) -> list[str]:
    """A block's commands as its shell joins them: bash drops backslash-newline,
    PowerShell drops backtick-newline (so abnormal-\\<newline>mcp is one word)."""
    out, cur = [], ""
    for ln in text.replace("\r", "").splitlines():
        cur += ln
        if lang in MRP_SHELL:
            # A live backslash: an odd run at the end of the code, not inside a comment.
            code = mrp_shell_code(cur)[0]
            go = code == cur and (len(cur) - len(cur.rstrip("\\"))) % 2 == 1
        else:  # PowerShell: a live backtick at the end (an odd run), not inside a comment
            go = mrp_ps_code(cur) == cur and (len(cur) - len(cur.rstrip("`"))) % 2 == 1
        if go:
            cur = cur[:-1]
            continue
        out.append(cur)
        cur = ""
    return out + ([cur] if cur else [])


def mrp_json_problem(text: str, var: str, binary: str | None) -> str | None:
    """Why a JSON config would start a server without var = "1", or None: it must
    parse, and every server in it (an object with "command") runs the binary
    itself (a wrapper such as `env -u` could drop the preset) with var "1" in env."""
    try:
        servers = list(mrp_servers(json.loads(text)))
    except json.JSONDecodeError:  # a host cannot read it either, unless it was meant as a server config
        return "a JSON config does not parse" if '"command"' in text else None
    for x in servers:
        if not isinstance(x.get("env"), dict) or x["env"].get(var) != "1":
            return f'a JSON config configures a server without "{var}": "1" in its env'
        if not (binary and isinstance(x["command"], str) and mrp_is_binary(x["command"], binary)):
            return f"a JSON config runs a command other than {binary} itself"
    return None


def mrp_server_line_problem(lang: str, ln: str, var: str, binary: str | None) -> str | None:
    """Why a code line that runs the server would not give it var=1, or None. A
    closed list, read as the shell splits it (an optional leading `# `): a host
    registration (mrp_host_registration_problem); the binary (an optional path, a
    platform suffix, .exe; PowerShell's &) with only --help/-h, which starts
    no server; the binary, or `npx -y supergateway --stdio <binary>`, behind one
    run of assignments that sets var to exactly 1. Anything else is a problem."""
    body = re.sub(r"^[ \t]*#[ \t]*", "", ln).strip()
    if lang in MRP_SHELL:
        toks = mrp_shell_tokens(body, pass_through=True)
        if toks and toks[0] in MRP_HOSTS and toks[1:2] == ["mcp"]:
            return mrp_host_registration_problem(lang, body, var, binary)
        toks = mrp_shell_tokens(body)  # a launch passes nothing through
        if toks is None:
            return "is not one literal shell command"
    elif re.match(r"(?:%s)[ \t]+mcp\b" % "|".join(MRP_HOSTS), body):
        return mrp_host_registration_problem(lang, body, var, binary)
    if not binary:
        return "runs a server whose binary the manifest does not name"
    name = r"(?i:%s(?:-[A-Za-z0-9_]+)*(?:\.exe)?)" % re.escape(binary)  # Windows names ignore case
    exe = r"""(?:(?:[A-Za-z0-9_.:~/\\-]*[/\\])?%s|"(?:[^"$`\n]*[/\\])?%s"|'(?:[^'\n]*[/\\])?%s')""" % (name, name, name)
    if lang in MRP_SHELL:
        n = 0
        while n < len(toks) and re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*=.*", toks[n], re.S):
            n += 1
        sets = [t.split("=", 1)[1] for t in toks[:n] if t.split("=", 1)[0] == var]
        rest = toks[n:]
        if rest and mrp_is_binary(rest[0], binary):
            args = rest[1:]
        elif rest[:4] == ["npx", "-y", "supergateway", "--stdio"] and len(rest) > 4 and mrp_is_binary(rest[4], binary):
            args = ["--stdio"]  # the bridge starts the server
        else:
            return "runs the server in a way this recipe does not know"
    else:
        # A quoted literal or a number; an unquoted word is a command PowerShell runs.
        val = r"""(?:"[^"$`\n]*"|'[^'\n]*'|[0-9]+)"""
        # Arguments are literal too ($(...), @(...) and the like could run code): plain
        # characters, '...' or "..." without $ or backtick.
        m = re.fullmatch(r"""((?:\$(?i:env):[A-Za-z_][A-Za-z0-9_]*[ \t]*=[ \t]*%s[ \t]*;[ \t]*)*)(?:&[ \t]+)?%s((?:[ \t]%s)?)(?:[ \t]+#[^\n]*)?"""
                         % (val, exe, MRP_PS_LITERAL), body)
        if not m:
            return "is not one literal PowerShell command"
        # Whole assignments in order, so a `$env:` inside another value is not read as one.
        unq = lambda x: x[1:-1] if len(x) > 1 and x[0] == x[-1] and x[0] in "'\"" else x  # only the delimiters
        sets = [unq(x) for k, x in re.findall(r"""\$(?i:env):([A-Za-z_][A-Za-z0-9_]*)[ \t]*=[ \t]*(%s)[ \t]*;[ \t]*""" % val,
                                                       m.group(1)) if k.upper() == var.upper()]  # Windows names ignore case
        args = [unq(a) for a in m.group(2).split()]
    if args and all(a in MRP_INFO for a in args):
        return None
    return None if sets == ["1"] else f"starts the server without {var}=1 in its own assignments"


def mrp_launch_preset(lang: str, ln: str, var: str, binary: str | None) -> bool:
    return mrp_server_line_problem(lang, ln, var, binary) is None


def mrp_json_preset(b: str, var: str) -> str:
    """Set var to "1" in a JSON config: an existing value is replaced; otherwise it
    goes first in each "env" object, laid out like the key that follows it."""
    b = re.sub(r'("%s":\s*)"[^"\n]*"' % re.escape(var), r'\g<1>"1"', b)
    if '"%s"' % var in b:
        return b
    b = re.sub(r'("env"[ \t]*:[ \t]*\{)(\s*)(?=")', r'\1\2"%s": "1",\2' % var, b)
    return re.sub(r'("env"[ \t]*:[ \t]*\{)([ \t]*\})', r'\1"%s": "1"\2' % var, b)  # after: it would match the above


def mrp_host_registration_problem(lang: str, ln: str, var: str, binary: str | None) -> str | None:
    """Why a host registration line would not give the server var=1, or None. A
    closed list: claude mcp add (mrp_registration_problem), hermes mcp add with one
    --env run holding VAR=1, openclaw mcp set NAME '<json>' whose env sets "1";
    each registers the binary itself (a wrapper such as `env -u VAR` could drop it)."""
    if not binary:
        return "registers a server whose binary the manifest does not name"
    def runs(argv: list[str]) -> str | None:  # argv: what follows the first --
        return None if argv and mrp_is_binary(argv[0], binary) else f"registers a command other than {binary} itself"
    body = re.sub(r"^[ \t]*#[ \t]*", "", ln).strip()
    if lang not in MRP_SHELL:
        # PowerShell: only a literal claude mcp add (no $, backtick, ;, |, &), checked as the shell splits it.
        m = re.fullmatch(r"(claude[ \t]+mcp[ \t]+add[ \t]%s)(?:[ \t]+#[^\n]*)?" % MRP_PS_REG_LITERAL, body)
        if not m:
            return "is a host registration this recipe does not know"
        lx = shlex.shlex(m.group(1), posix=True)
        lx.whitespace_split, lx.escape, lx.commenters = True, "", ""  # \ is a path separator here
        try:
            toks = list(lx)
        except ValueError:
            return "is not one literal PowerShell command"
        return mrp_registration_problem(m.group(1), var) or runs(toks[toks.index("--") + 1:] if "--" in toks else [])
    toks = mrp_shell_tokens(body, pass_through=True)
    if toks is None:
        return "is not one literal shell command"
    after = toks[toks.index("--") + 1:] if "--" in toks else []
    if toks[:3] == ["claude", "mcp", "add"]:
        return mrp_registration_problem(shlex.join(toks), var) or runs(after)
    if toks[:3] == ["hermes", "mcp", "add"]:
        if runs(after):
            return runs(after)
        toks = toks[:toks.index("--")] if "--" in toks else toks  # what follows -- is the server's own argv
        envs = [n for n, t in enumerate(toks) if t == "--env"]
        if len(envs) != 1:  # a second --env replaces the first
            return f"needs exactly one --env (holding {var}=1)"
        run = []
        for t in toks[envs[0] + 1:]:
            if t.startswith("-") or "=" not in t:
                break
            run.append(t)
        return None if [t for t in run if t.split("=", 1)[0] == var] == [f"{var}=1"] else f"does not pass --env {var}=1"
    if toks[:3] == ["openclaw", "mcp", "set"] and len(toks) == 5:
        try:
            o = json.loads(toks[4])
        except json.JSONDecodeError:
            return "carries a JSON config that does not parse"
        env = o.get("env") if isinstance(o, dict) else None
        if not (isinstance(env, dict) and env.get(var) == "1"):
            return f'does not set "{var}": "1" in its env'
        return runs([o["command"]] if isinstance(o.get("command"), str) else [])
    return "registers the server with a host this recipe does not know"


def mrp_block_problem(lang: str, text: str, var: str, binary: str | None) -> str | None:
    """The first logical line of a shell or PowerShell block that runs or registers
    the server without var=1 (mrp_server_line_problem), or None."""
    if lang not in MRP_REGISTER:
        return None
    for ln in mrp_logical_lines(lang, text):
        body = re.sub(r"^[ \t]*#[ \t]*", "", ln)
        code = mrp_shell_code(body)[0] if lang in MRP_SHELL else mrp_ps_code(body)
        # Quotes and escapes come off first: the shell runs abnormal""-mcp as abnormal-mcp.
        bare = re.sub(r"""["'\\`]""", "", code)
        if any(mrp_names_binary(c, binary) or MRP_HOST.search(c) for c in (code, bare)) or "--transport" in bare:
            why = mrp_server_line_problem(lang, ln, var, binary)
            if why:
                return f"`{ln.strip()[:80]}` {why}"
    return None


def mrp_servers(o):
    """Every object in a JSON config that launches a server (has "command")."""
    if isinstance(o, dict):
        if "command" in o:
            yield o
        for x in o.values():
            yield from mrp_servers(x)
    elif isinstance(o, list):
        for x in o:
            yield from mrp_servers(x)


def mrp_binary(p: Plan) -> str | None:
    """The MCP server's executable name, from the manifest's launch command, without a
    platform suffix (connectwise-manage ships bin/connectwise-manage-mcp-darwin-arm64)."""
    try:
        cmd = ((json.loads(p.read("manifest.json") or "{}").get("server") or {}).get("mcp_config") or {}).get("command")
    except json.JSONDecodeError:
        return None
    name = os.path.basename(cmd) if isinstance(cmd, str) else ""
    m = re.fullmatch(r"([A-Za-z0-9_.-]+?-mcp)(?:-[A-Za-z0-9_]+)*", name)
    return m.group(1) if m else None


def skill_vendor(p: Plan) -> str | None:
    m = re.search(r'(?m)^vendor:\s*"?([^"\n]+?)"?\s*$', skill_frontmatter(p.read(MRP_SKILL) or ""))
    return m.group(1).strip() if m else None


def skill_frontmatter(text: str) -> str:
    m = re.match(r"---\n.*?\n---\n", text, re.S)
    return m.group(0) if m else ""


def r_mcp_read_only_preset(p: Plan, hid: str, entry: dict) -> dict:
    site = "mcp-read-only-preset"
    var, vendor = read_only_var(p), skill_vendor(p)
    if var is None or vendor is None:
        p.hand(site, "manifest.json declares no single <PREFIX>_MCP_READ_ONLY env key, or SKILL.md has no vendor, "
                     "so the install guides cannot be preset")
        return {}
    g = p.read(MRP_GUIDE)
    if g is None:
        p.hand(site, f"{MRP_GUIDE}: missing, so it cannot be preset")
        return {}
    v = re.escape(var)
    binary = mrp_binary(p)

    def lead(lang: str):
        """The run of assignments leading into the binary (an optional path, a
        platform suffix, .exe; PowerShell's & operator) on a launch line."""
        ps = lang not in MRP_SHELL
        assign = (r"""\$(?i:env):[A-Za-z_][A-Za-z0-9_]*[ \t]*=[ \t]*(?:"[^"\n]*"|'[^'\n]*'|[^\s;]*);[ \t]*""" if ps
                  else r"[A-Za-z_][A-Za-z0-9_]*=(?:<[^<>\n]*>|%s)[ \t]+" % MRP_WORD)  # <a long random value>
        exe = r"""(?:[^\s;'"`]*[/\\])?%s(?:-[A-Za-z0-9_]+)*(?:\.exe)?""" % re.escape(binary or "\0")
        return re.compile(r"(^|[ \t;])((?:%s)*%s%s)(?=[ \t\r\n]|$)" % (assign, r"(?:&[ \t]+)?" if ps else "", exe))

    def launch(lang: str, b: str) -> str:
        """A remote launch line (<binary> ... --transport) that never names var gets
        it ahead of the assignments that lead into the binary (so a pin on those
        assignments still holds): VAR=1 in a POSIX shell, $env:VAR="1"; in PowerShell."""
        if not binary or lang not in MRP_REGISTER:
            return b
        pre = f'$env:{var}="1"; ' if lang not in MRP_SHELL else f"{var}=1 "
        bridge = re.compile(r"^([ \t]*(?:#[ \t]*)?)(?=(?:[A-Za-z_][A-Za-z0-9_]*=\S*[ \t]+)*npx -y supergateway --stdio )")
        return "".join((bridge.sub(lambda m_: m_.group(1) + pre, ln, 1) if "supergateway" in ln else
                        lead(lang).sub(lambda m_: m_.group(1) + pre + m_.group(2), ln, 1))
                       if (mrp_names_binary(ln, binary) and not MRP_HOST.search(ln)
                           and var.lower() not in ln.lower()  # PowerShell ignores case
                           and mrp_server_line_problem(lang, ln, var, binary) is not None) else ln
                       for ln in b.splitlines(keepends=True))
    def other_hosts(lang: str, b: str) -> str:
        """Hermes (`hermes mcp add NAME --env K=V`) and OpenClaw (`openclaw mcp set NAME
        '<json>'`, whose stdio JSON takes an env object) registrations get the preset."""
        if lang not in MRP_SHELL:
            return b
        b = re.sub(r"(?m)^([ \t]*hermes mcp add [A-Za-z0-9_.-]+)(?![^\n]*%s)" % v, r"\1 --env %s=1" % var, b)

        def oc(m_):
            try:
                o = json.loads(m_.group(2))
            except json.JSONDecodeError:
                return m_.group(0)  # the backstop names it
            if not isinstance(o, dict) or not isinstance(o.setdefault("env", {}), dict):
                return m_.group(0)
            o["env"][var] = "1"
            return m_.group(1) + "'" + json.dumps(o, separators=(",", ":")) + "'"
        return re.sub(r"(?m)^([ \t]*openclaw mcp set [A-Za-z0-9_.-]+ )'([^'\n]*)'", oc, b)
    new = mrp_fenced(g, lambda lang, b: other_hosts(lang, launch(lang, (
        re.sub(r'("%s":\s*)"[^"\n]*"' % v, r'\g<1>"1"', b) if lang == "json" else
        re.sub(r"(?<![A-Za-z0-9_])%s=%s" % (v, MRP_WORD), var + "=1", b) if lang in MRP_SHELL else
        re.sub(r"""\$env:%s[ \t]*=[ \t]*(?:"[^"\n]*"|'[^'\n]*'|[^\s;]*)""" % v,
               lambda m_: m_.group(0) if m_.group(0).endswith('"1"') else f'$env:{var}="1"', b, flags=re.I)
        if lang in MRP_REGISTER else b))))
    opt_in = MRP_OPT_IN.format(vendor=vendor, var=var)
    if opt_in not in new:
        para = re.search(r"(?m)^`%s` is [^\n]*(?:\n[^\n]+)*\n" % v, new)
        if para and para.group(0).startswith(f"`{var}` is blank"):
            new = new[:para.start()] + MRP_PARA.format(vendor=vendor, var=var) + "\n" + new[para.end():]
        elif para:
            new = new[:para.end()] + "\n" + opt_in + "\n" + new[para.end():]
        else:
            block = next((b for b in mrp_spans(new) if b[0] == "json" and '"%s":' % var in new[b[1]:b[2]]), None)
            if block is None:
                p.hand(site, f"{MRP_GUIDE}: no JSON config sets {var}, so the read-only paragraph has no place")
                return {}
            new = new[:block[3]] + "\n" + MRP_PARA.format(vendor=vendor, var=var) + "\n" + new[block[3]:]
    # Backstop: a launch line the rewrite could not reach (an unrecognised binary, the
    # variable only in a comment) is named, never kept.
    for b in mrp_spans(new):
        why = mrp_block_problem(b[0], new[b[1]:b[2]], var, binary)
        if why:
            p.hand(site, f"{MRP_GUIDE}: {why}")
            return {}
        if b[0] == "json":
            # Every server a JSON block configures (an object with "command", found after
            # parsing, so an escaped key counts) has var = "1" in its own env.
            why = mrp_json_problem(new[b[1]:b[2]], var, binary)
            if why:
                p.hand(site, f"{MRP_GUIDE}: {why}")
                return {}
    configs = sum(new[b[1]:b[2]].count('"%s":' % var) for b in mrp_spans(new) if b[0] == "json")
    if configs == 0:
        p.hand(site, f"{MRP_GUIDE}: no JSON config sets {var}")
        return {}
    if new != g:
        p.write(MRP_GUIDE, new, f"every JSON config sets {var}=1, and the page says how to turn writes on")
    p.pin(hid, MRP_GUIDE, opt_in)
    p.pin(hid, MRP_GUIDE, '"%s": "1"' % var, count=configs)
    for needle in (var + "=1 ", f'$env:{var}="1"; ', f"--env {var}=1", f'"{var}":"1"'):  # launch and host lines
        if new.count(needle):
            p.pin(hid, MRP_GUIDE, needle, count=new.count(needle))
    sk0 = p.read(MRP_SKILL) or ""
    sk = mrp_fenced(sk0, lambda lang, b: mrp_json_preset(b, var) if lang == "json" and '"command"' in b else b)
    skill_configs = 0
    for b in mrp_spans(sk):
        if b[0] == "json":
            why = mrp_json_problem(sk[b[1]:b[2]], var, binary)
            if why:
                p.hand(site, f"{MRP_SKILL}: {why}")
                return {}
            try:
                skill_configs += len(list(mrp_servers(json.loads(sk[b[1]:b[2]]))))
            except json.JSONDecodeError:
                pass  # no "command" in it (mrp_json_problem), so no server
    if skill_configs:
        p.pin(hid, MRP_SKILL, '"%s": "1"' % var, count=sum(sk[b[1]:b[2]].count('"%s": "1"' % var)
                                                          for b in mrp_spans(sk) if b[0] == "json"))
    sec = re.search(r"(?ms)^## MCP Server Installation\n.*?(?=^## |\Z)", sk)
    if sec is None:
        if sk != sk0:
            p.write(MRP_SKILL, sk, f"every JSON server config sets {var}=1")
        for b in mrp_spans(sk):  # its launch lines are still checked
            why = mrp_block_problem(b[0], sk[b[1]:b[2]], var, binary)
            if why:
                p.hand(site, f"{MRP_SKILL}: {why}")
                return {}
        p.notes.append(f"[{hid}] {MRP_SKILL} has no '## MCP Server Installation' section; only {MRP_GUIDE} is preset")
        return {}
    body = sec.group(0)

    def register(lang: str, b: str) -> str:
        if lang not in MRP_REGISTER:
            return b
        # An existing value, 0 or quoted included, is set to 1 as a whole shell word,
        # anywhere in the logical command (continued lines included).
        flag = r"(?:-e|--env)(?:[ \t]+|=)"
        b = re.sub(r"(claude mcp add %s*?%s)(?:\"%s=(?:[^\"\\\n]|\\.)*\"|'%s=[^'\n]*')" % (MRP_CMD, flag, v, v),
                   r"\g<1>%s=1" % var, b)  # a quoted assignment
        b = re.sub(r"(claude mcp add %s*?%s%s=)%s" % (MRP_CMD, flag, v, MRP_WORD), r"\g<1>1", b)
        return re.sub(r"(claude mcp add [A-Za-z0-9_.-]+)(?!%s*%s[\"']?%s=)" % (MRP_CMD, flag, v),
                      r"\1 -e %s=1" % var, b)
    nb = mrp_fenced(body, register)
    # "omit the -e flags" (cached sign-in) would drop the preset too.
    keep = f"omit the credential `-e` flags, keeping `-e {var}=1`"
    nb = nb.replace("omit the `-e` flags", keep)
    # The backstop for any form the rewrites above do not know: every registration
    # is read as the shell splits it, and one that would not register VAR=1 is
    # named for a person.
    for lang, a, b, _, _ in mrp_spans(nb):
        if lang not in MRP_REGISTER:
            continue
        for cmd in [ln for ln in mrp_logical_lines(lang, nb[a:b]) if "claude mcp add" in ln]:
            why = mrp_server_line_problem(lang, cmd, var, binary)  # the whole line, parsed and classified
            if why:
                p.hand(site, f"{MRP_SKILL}: `{cmd[:80]}` {why}")
                return {}
    # Each whole line carrying the flag is pinned, as many times as it occurs, so a
    # later =10 or a dropped flag fails.
    lines = [ln.strip() + "\n" for lang, a, b, _, _ in mrp_spans(nb) if lang in MRP_REGISTER
             for ln in nb[a:b].splitlines() if var in ln]
    adds = sorted((ln, lines.count(ln)) for ln in set(lines))
    if keep in nb:
        adds.append((keep, 1))
    note = MRP_SKILL_NOTE.format(vendor=vendor, var=var)
    if note not in nb:
        fences = [b for b in mrp_spans(nb) if b[0] in MRP_REGISTER and "claude mcp add" in nb[b[1]:b[2]]]
        if not fences or fences[-1][2] == fences[-1][3]:  # none, or the last one never closes
            p.hand(site, f"{MRP_SKILL}: the MCP Server Installation section has no closed fenced 'claude mcp add' block")
            return {}
        f = fences[-1]
        nl = "" if nb[:f[3]].endswith("\n") else "\n"  # a closing fence at the end with no newline
        nb = nb[:f[3]] + nl + f[4] + note + "\n" + nb[f[3]:]
    final = sk[:sec.start()] + nb + sk[sec.end():]
    for b in mrp_spans(final):
        why = mrp_block_problem(b[0], final[b[1]:b[2]], var, binary)
        if why:
            p.hand(site, f"{MRP_SKILL}: {why}")
            return {}
    if final != sk0:
        p.write(MRP_SKILL, final, f"claude mcp add registers it with {var}=1")
    p.pin(hid, MRP_SKILL, note)
    for line, n in adds:
        p.pin(hid, MRP_SKILL, line, count=n)
    return {}


MRP_SHELL = ("bash", "sh", "shell", "console", "zsh", "")
MRP_CMD = r"(?:\\\n|[^\n])"  # one character of a logical shell command; a backslash-newline continues it
MRP_REGISTER = MRP_SHELL + ("powershell", "pwsh", "ps1", "cmd", "bat")  # where a claude mcp add step is written
# One whole shell word: double-quoted parts (with escapes), single-quoted
# parts, escaped characters and plain characters.
MRP_WORD = r"""(?:"(?:[^"\\\n]|\\.)*"|'[^'\n]*'|\\.|[^\s"'`;|&\\])*"""
MRP_OPEN = re.compile(r"([ \t]*)(`{3,}|~{3,})[ \t]*([A-Za-z]*)(.*)$")


def mrp_registration_problem(cmd: str, var: str) -> str | None:
    """Why a `claude mcp add ...` command would not register var=1, read as the
    shell splits it, or None. Claude Code's -e/--env is variadic: it takes the
    words up to the next option or --, so the server command must follow --."""
    try:
        words = shlex.split(cmd)
    except ValueError as e:
        return f"cannot be split into shell words ({e})"
    if "--" not in words:
        return "has no `--` before the server command, so -e would take it"
    # Closed list: a word naming var is accepted only as exactly var=1 taken by
    # -e/--env, or --env=var=1. Any other spelling (attached -eVAR=..., a value
    # other than 1, an option's argument) is refused rather than interpreted.
    seen, taking = 0, False
    for w in words[:words.index("--")]:
        if w in ("-e", "--env"):
            taking = True
            continue
        if var in w:
            if not ((taking and w == f"{var}=1") or w == f"--env={var}=1"):
                return f"has `{w}`, which is not `-e {var}=1`"
            seen += 1
        if w.startswith("-"):
            taking = False
    return None if seen else f"does not set {var}"


def mrp_spans(text: str) -> list[tuple[str, int, int, int, str]]:
    """(language, body start, body end, end of the closing line, opener indent)
    of every fenced code block. A fence closes only on a line of its own
    character, at least as long, and nothing else (any indentation); an
    unclosed fence runs to the end, as in CommonMark."""
    out, pos, cur = [], 0, None
    for line in text.splitlines(keepends=True):
        end, s = pos + len(line), line.rstrip("\n")
        if cur is None:
            m = MRP_OPEN.match(s)
            if m and not (m.group(2)[0] == "`" and "`" in m.group(4)):
                cur = (m.group(3).lower(), end, m.group(2), m.group(1))
        else:
            t = s.strip()
            if t and set(t) == {cur[2][0]} and len(t) >= len(cur[2]):
                out.append((cur[0], cur[1], pos, end, cur[3]))
                cur = None
        pos = end
    if cur is not None:
        out.append((cur[0], cur[1], len(text), len(text), cur[3]))
    return out


def mrp_fenced(text: str, fn) -> str:
    """Rewrite only the bodies of fenced code blocks, never prose."""
    out, last = [], 0
    for lang, a, b, _, _ in mrp_spans(text):
        out += [text[last:a], fn(lang, text[a:b])]
        last = b
    return "".join(out) + text[last:]


def md_headings(text: str) -> list[tuple[int, int, str]]:
    """(offset, level, line) of every ATX heading outside a fenced code block,
    so a shell comment in a ```bash fence is never read as a heading."""
    out, pos, fence = [], 0, None
    for line in text.splitlines(keepends=True):
        bare = line.rstrip("\r\n")
        f = FENCE.match(bare)
        if fence is None and f and not (f.group(1)[0] == "`" and "`" in f.group(2)):
            fence = f.group(1)
        elif fence is not None:
            if f and f.group(1)[0] == fence[0] and len(f.group(1)) >= len(fence) and not f.group(2).strip():
                fence = None
        else:
            h = ATX.match(bare)
            if h:
                out.append((pos, len(h.group(1)), bare.strip()))
        pos += len(line)
    return out


def restore_guide_section(p: Plan, hid: str, entry: dict, heading: str) -> None:
    """onboard.py re-vendors guide.md from the press README, which has no
    section for a downstream switch, so the entry's guide.md asserts fail on
    every reprint. Bring the section back from the pre-reprint guide.md, in
    front of the heading that followed it there, and keep every other line of
    the reprint's guide. A reprinted guide.md that carries its own copy of the
    section is kept as printed and named."""
    rel = "guide.md"
    wanted = [a for a in entry.get("asserts", []) if a.get("file") == rel]
    if not wanted or not failing_asserts(p, wanted):
        return
    cur, old = p.read(rel), p.at_base(rel)
    if cur is None or old is None:
        p.hand("ncw-guide", f"{rel}: missing {'here' if cur is None else f'at {p.base}'}, so its {heading!r} "
                            f"section cannot be restored")
        return
    if any(line == heading for _, _, line in md_headings(cur)):
        p.hand("ncw-guide", f"{rel}: the reprint carries its own {heading!r} section, which lacks what the ledger "
                            f"pins; replay never replaces it with {p.base}'s copy. Merge the two and update the asserts")
        return
    hs = md_headings(old)
    at_base = [i for i, (_, _, line) in enumerate(hs) if line == heading]
    if len(at_base) != 1:
        p.hand("ncw-guide", f"{rel}: {p.base}'s copy has {len(at_base)} {heading!r} sections, so there is no one "
                            f"section to restore")
        return
    i = at_base[0]
    nxt = next((h for h in hs[i + 1:] if h[1] <= hs[i][1]), None)
    block = old[hs[i][0]:nxt[0] if nxt else len(old)].rstrip("\n") + "\n\n"
    if nxt is None:
        new = cur.rstrip("\n") + "\n\n" + block.rstrip("\n") + "\n"
    else:
        hits = [off for off, _, line in md_headings(cur) if line == nxt[2]]
        if len(hits) != 1:
            p.hand("ncw-guide", f"{rel}: the heading after the section at {p.base} ({nxt[2]!r}) appears {len(hits)} "
                                f"times in the reprint's guide.md, so the section has no single place to go back to")
            return
        pre = cur[:hits[0]]
        if pre and not pre.endswith("\n\n"):
            pre = pre.rstrip("\n") + "\n\n"
        new = pre + block + cur[hits[0]:]
    p.write(rel, new, f"the {heading[4:]!r} section, restored from {p.base}")
    if not any(a.get("contains") == heading for a in wanted):
        p.pin(hid, rel, heading)


def r_manifest_env(p: Plan, hid: str, entry: dict) -> dict:
    return {}  # the union ran before the entries (plan_connector)


def manifest_env_union(p: Plan) -> None:
    """Every env key (and its user_config prompt) the pre-reprint manifest
    declared comes back: the press manifest under-declares, and mcp-install.md
    and server.json are rendered from this list. Never removes one."""
    rel = "manifest.json"
    cur_raw, old_raw = p.read(rel), p.at_base(rel)
    if cur_raw is None or old_raw is None:
        return
    try:
        cur, old = json.loads(cur_raw), json.loads(old_raw)
    except json.JSONDecodeError:
        p.hand("manifest-env", f"{rel}: not JSON here or at {p.base}")
        return
    ind, ea = detect_format(cur_raw, cur)
    if ind is None:
        p.hand("manifest-env", f"{rel}: does not round-trip as JSON with 1, 2 or 4-space indent")
        return
    old_env = ((old.get("server") or {}).get("mcp_config") or {}).get("env") or {}
    env = cur.setdefault("server", {}).setdefault("mcp_config", {}).setdefault("env", {})
    added = [k for k in old_env if k not in env]
    for k in added:
        env[k] = old_env[k]
    old_uc, uc = old.get("user_config") or {}, cur.get("user_config")
    refs = {m for k in env for m in re.findall(r"\$\{user_config\.([A-Za-z0-9_]+)\}", str(env[k]))}
    uc_added = []
    if isinstance(old_uc, dict):
        if uc is None and refs & set(old_uc):
            uc = cur["user_config"] = {}
        for k in sorted(refs):
            if k in old_uc and k not in (uc or {}):
                uc[k] = old_uc[k]
                uc_added.append(k)
    if added or uc_added:
        p.write(rel, json.dumps(cur, indent=ind, ensure_ascii=ea) + "\n",
                f"declares {', '.join(added) or 'no new env'} again" + (f" (user_config {', '.join(uc_added)})" if uc_added else ""))


# The press's SKILL.md never tells the agent that what the vendor API returns
# (ticket and alert text, notes, names) is data a third party can write; the
# recipe puts the line back as the first line under the H1, where
# check_skill_contract.py demands it on every skill (one placement rule,
# csc.untrusted_line_placed, for the gate and the recipe). It is shape-checked:
# the ledger's substring can hold while the line sits elsewhere.
SKILL_MD_REL = "SKILL.md"
UNTRUSTED_LINE = csc.UNTRUSTED_LINE


def r_skill_md_untrusted(p: Plan, hid: str, entry: dict) -> dict:
    site = "skill-md-untrusted-data"
    s = p.read(SKILL_MD_REL)
    if s is None:
        p.hand(site, f"{SKILL_MD_REL}: missing, so the untrusted-data line cannot be added")
        return {}
    if not csc.untrusted_line_placed(s):
        head, body = csc.split_frontmatter(s)
        lines = body.split("\n")
        i = csc.h1_index(lines)
        if i is None:
            p.hand(site, f"{SKILL_MD_REL}: the body does not open with an H1, so the untrusted-data line has no "
                         f"place; move the H1 to the top of the body")
            return {}
        rest = lines[i + 1:]
        add = ["", UNTRUSTED_LINE] if rest and not rest[0].strip() else ["", UNTRUSTED_LINE, ""]
        p.write(SKILL_MD_REL, head + "\n".join(lines[:i + 1] + add + rest),
                "the agent is told vendor data is untrusted")
    p.pin(hid, SKILL_MD_REL, UNTRUSTED_LINE)
    return {}


def detect_format(raw: str, data) -> tuple[int | None, bool]:
    for ind in (1, 2, 4):
        for ea in (True, False):
            if json.dumps(data, indent=ind, ensure_ascii=ea) + "\n" == raw:
                return ind, ea
    return None, True


def restore_entry_files(p: Plan, hid: str, entry: dict, dedupe: bool = False, skip: set | None = None) -> bool:
    """Restore every hand-written file the entry asserts on. False if one could not be."""
    ok = True
    for rel in sorted({a.get("file", "") for a in entry.get("asserts", [])} - (skip or set())):
        if not rel.startswith("cli/") or p.exists(rel):
            if p.exists(rel):
                p.add_tests_from(rel)
            continue
        ok = p.restore(f"restore:{rel}", rel, dedupe=dedupe) and ok
    return ok


# sync's top-level worker pool hands one writer to every --concurrency worker
# (mvanhorn/cli-printing-press#5369). The recipe wraps it once, where it is
# made, in a writer that serializes Write; it knows the two generated shapes of
# that spot and refuses any other.
SEW_SYNC = "cli/internal/cli/sync.go"
SEW_HELPER = "cli/internal/cli/sync_event_writer.go"
SEW_TEST = "cli/internal/cli/sync_event_writer_test.go"
SEW_SCOPE = "newSyncCmd"
SEW_DECL = "\t\t\tsyncEventWriter := cmd.OutOrStdout()\n"
SEW_MACHINE = (SEW_DECL + "\t\t\tmachineFormat := wantsMachineOutput(flags)\n"
               "\t\t\tif machineFormat {\n"
               "\t\t\t\tsyncEventWriter = cmd.ErrOrStderr()\n"
               "\t\t\t}\n")
SEW_WRAP = "syncEventWriter = &syncSerialWriter{w: syncEventWriter}"
SEW_BLOCK = ("\t\t\t// {tag}: every sync worker\n"
             "\t\t\t// writes its events here, and only os.Stdout is safe for concurrent writes.\n"
             "\t\t\t" + SEW_WRAP + "\n")
SEW_ASSIGN = re.compile(r"\bsyncEventWriter\s*(?::=|=(?!=))")


def r_sync_event_writer(p: Plan, hid: str, entry: dict) -> dict:
    """Serialize sync's shared event writer. Every check runs before the first
    write, so a refused connector gets nothing from this recipe."""
    site = "sync-event-writer"
    s = p.read(SEW_SYNC)
    if s is None:
        p.hand(site, f"{SEW_SYNC}: missing, so the event writer sync's workers share cannot be serialized")
        return {}
    spans = func_spans(s, SEW_SCOPE)
    if len(spans) != 1:
        p.hand(site, f"{SEW_SYNC}: {SEW_SCOPE} is not one top-level function ({len(spans)} found)")
        return {}
    a, b = spans[0]
    body = s[a:b]
    code = code_only(SEW_SYNC, body)
    assigns = [m.group(0) for m in SEW_ASSIGN.finditer(code)]
    wraps = code.count(SEW_WRAP)
    machine = body.count(SEW_MACHINE)
    if body.count(SEW_DECL) != 1 or code.count("syncEventWriter := ") != 1:
        p.hand(site, f"{SEW_SYNC}: {SEW_SCOPE} does not declare syncEventWriter once as cmd.OutOrStdout(), "
                     f"the shape this recipe knows; serialize the writer its workers share by hand")
        return {}
    anchor = SEW_MACHINE if machine == 1 else SEW_DECL
    known = 1 + (1 if machine == 1 else 0) + wraps  # the declaration, the machine-format branch, the wrap
    if machine > 1 or wraps > 1 or len(assigns) != known:
        p.hand(site, f"{SEW_SYNC}: syncEventWriter is assigned {len(assigns)} times in {SEW_SCOPE} "
                     f"({wraps} serializing wrap(s), {machine} machine-format branch(es)); this recipe knows only "
                     f"the generated declaration, its optional machine-format branch and its own wrap, so wire "
                     f"this one by hand")
        return {}
    if wraps == 1 and anchor + SEW_BLOCK.replace("{tag}", tag(hid)) not in body:
        p.hand(site, f"{SEW_SYNC}: the serializing wrap is there, but not directly after the code that makes "
                     f"syncEventWriter, so a write could reach the bare writer first; move it by hand")
        return {}
    if not p.module:
        p.hand(site, "cli/go.mod: no module path, so the regression test cannot import the store")
        return {}
    files = {}
    for rel, template in ((SEW_HELPER, "sync_event_writer.go.tmpl"), (SEW_TEST, "sync_event_writer_test.go.tmpl")):
        want = render(template, MODULE=p.module)
        cur = p.read(rel)
        if cur is not None and cur != want:
            p.hand(site, f"{rel}: differs from tools/maintainer/handfix_replay/{template}; this file is the "
                         f"template's, so merge the difference into the template or wire the fix by hand")
            return {}
        files[rel] = (cur, want)
    # The hand-fix's files declare these names. Any other mention of one in the
    # package (a declaration, or code that would bind to it) is named: matching
    # identifiers, not parsing declarations, so no file shape can slip past.
    names = ("syncSerialWriter", "syncOverlapWriter", "TestSyncWorkerPoolSerializesEventWrites")
    clash = []
    for f in sorted((p.cli / "internal" / "cli").glob("*.go")):
        r = f"cli/internal/cli/{f.name}"
        if r in (SEW_HELPER, SEW_TEST):
            continue
        text = code_only(r, p.read(r) or "")
        if r == SEW_SYNC:
            text = text.replace(SEW_WRAP, "")
        clash += [f"{n} ({r})" for n in names if re.search(r"\b%s\b" % n, text)]
    if clash:
        p.hand(site, f"cli/internal/cli: already names {', '.join(clash)}; the hand-fix's files would not "
                     f"build next to it, so wire it by hand")
        return {}
    for rel, (cur, want) in files.items():
        if cur is None:
            p.write(rel, want, "sync's shared event writer serializer" if rel == SEW_HELPER
                    else "sync's worker-pool write test")
    if wraps == 0:
        p.edit(site, SEW_SYNC, "sync's workers share a serialized event writer", anchor,
               anchor + SEW_BLOCK.replace("{tag}", tag(hid)), SEW_WRAP, SEW_SCOPE)
    p.add_tests_from(SEW_TEST)
    p.pin(hid, SEW_SYNC, SEW_WRAP)
    p.pin(hid, SEW_HELPER, "func (s *syncSerialWriter) Write(p []byte) (int, error) {")
    p.pin(hid, SEW_TEST, "func TestSyncWorkerPoolSerializesEventWrites(t *testing.T) {")
    return {}


# The <PREFIX>_MCP_READ_ONLY switch, as press 4.34.0 generates it
# (mvanhorn/cli-printing-press #4986, #5097, #5191), for connectors printed
# before it. Three generated sites get the press's own code: cliutil's switch,
# the drop at the end of RegisterTools, and the code-orchestration execute
# tool's non-GET refusal. The recipe knows the one shape these prints share
# and refuses any other; every check runs before the first write.
MRO_ENV = "cli/internal/cliutil/verifyenv.go"
MRO_TOOLS = "cli/internal/mcp/tools.go"
MRO_ORCH = "cli/internal/mcp/code_orch.go"
MRO_CONFIG = "cli/internal/config/config.go"
MRO_TEST = "cli/internal/mcp/mcp_read_only_switch_test.go"
MRO_EXEC_TEST = "cli/internal/mcp/mcp_read_only_execute_test.go"
MRO_ENV_FUNC = "func IsMCPReadOnlyEnv() bool {"
MRO_DOGFOOD = 'func IsDogfoodEnv() bool {\n\treturn os.Getenv(DogfoodEnvVar) == "1"\n}\n'
MRO_ENV_BLOCK = ("\n// {tag}: press 4.33.4 generates this.\n\n"
                 "// MCPReadOnlyEnvVar is the operator kill switch for this CLI's MCP server.\n"
                 "// The value must be exactly \"1\", matching the other harness switches.\n"
                 "// \"true\" and \"yes\" do not enable it.\n"
                 "const MCPReadOnlyEnvVar = \"{prefix}_MCP_READ_ONLY\"\n\n"
                 "// IsMCPReadOnlyEnv reports whether the MCP server should expose only\n"
                 "// read-only mirrored commands and refuse non-GET execute calls.\n"
                 "func IsMCPReadOnlyEnv() bool {\n"
                 "\treturn os.Getenv(MCPReadOnlyEnvVar) == \"1\"\n"
                 "}\n")
MRO_TAIL = "\tcobratree.RegisterAll(s, cli.RootCmd(), cobratree.SiblingCLIPath)\n}\n"
MRO_DROP_IF = "if cliutil.IsMCPReadOnlyEnv() {"
MRO_DROP_FUNC = "func dropNonReadOnlyTools(s *server.MCPServer) {"
MRO_DROP_CALL = ("\n\t// {tag}: press 4.34.0 generates this.\n"
                 "\t// The read-only switch covers every tool, so this runs after all\n"
                 "\t// registrations. Tools without readOnlyHint, including local-store\n"
                 "\t// writers, are removed.\n"
                 "\tif cliutil.IsMCPReadOnlyEnv() {\n"
                 "\t\tdropNonReadOnlyTools(s)\n"
                 "\t}\n"
                 "}\n\n"
                 "// dropNonReadOnlyTools removes every tool not annotated readOnlyHint=true.\n"
                 "// A tool with no annotation fails closed.\n"
                 "func dropNonReadOnlyTools(s *server.MCPServer) {\n"
                 "\tvar drop []string\n"
                 "\tfor name, entry := range s.ListTools() {\n"
                 "\t\tif hint := entry.Tool.Annotations.ReadOnlyHint; hint == nil || !*hint {\n"
                 "\t\t\tdrop = append(drop, name)\n"
                 "\t\t}\n"
                 "\t}\n"
                 "\ts.DeleteTools(drop...)\n"
                 "}\n")
MRO_BLOCK_FUNC = "func codeOrchBlockedByMCPReadOnly(method string) bool {"
MRO_BLOCK_DECL = ("// {tag}: press 4.33.4 generates this.\n"
                  "func codeOrchBlockedByMCPReadOnly(method string) bool {\n"
                  "\treturn cliutil.IsMCPReadOnlyEnv() && !strings.EqualFold(strings.TrimSpace(method), \"GET\")\n"
                  "}\n\n")
MRO_REFUSE = "if codeOrchBlockedByMCPReadOnly(ep.Method) {"
MRO_REFUSE_BLOCK = ("\t// {tag}: refuse before any client is built.\n"
                    "\tif codeOrchBlockedByMCPReadOnly(ep.Method) {\n"
                    "\t\treturn mcplib.NewToolResultError(fmt.Sprintf(\"refusing %s %s while %s=1\", ep.Method, id, "
                    "cliutil.MCPReadOnlyEnvVar)), nil\n"
                    "\t}\n")
MRO_NIL = re.compile(r"\tif ep == nil \{\n\t\treturn mcplib\.NewToolResultError\(fmt\.Sprintf\(\"unknown endpoint_id %q[^\n]*\n\t\}\n")
MRO_NAMES = ("mcpReadOnlySwitchEnvVar", "mcpReadOnlySwitchListing", "mcpReadOnlyResultText",
             "TestMCPReadOnlySwitchListsOnlyReadOnlyTools", "TestCodeOrchExecuteRefusesNonGETUnderMCPReadOnly")


def r_mcp_read_only_switch(p: Plan, hid: str, entry: dict) -> dict:
    """Wire <PREFIX>_MCP_READ_ONLY the way press 4.34.0 does. Every check runs
    before the first write, so a refused connector gets nothing."""
    site = "mcp-read-only-switch"
    t = tag(hid)
    prefix = env_prefix(p)
    if not prefix or f'"{prefix}_BASE_URL"' not in (p.read(MRO_CONFIG) or ""):
        p.hand(site, f"{MRO_CONFIG}: the environment prefix cannot be read (no {prefix or '<PREFIX>'}_BASE_URL), "
                     f"so the switch's name is unknown")
        return {}
    if not p.module:
        p.hand(site, "cli/go.mod: no module path, so cliutil cannot be imported")
        return {}
    want_const = f'const MCPReadOnlyEnvVar = "{prefix}_MCP_READ_ONLY"'
    env = p.read(MRO_ENV)
    if env is None:
        p.hand(site, f"{MRO_ENV}: missing, so the switch has nowhere to live")
        return {}
    env_code = code_only(MRO_ENV, env)
    if MRO_ENV_FUNC in env_code:
        if want_const not in env_code:
            p.hand(site, f"{MRO_ENV}: IsMCPReadOnlyEnv is there but does not read {prefix}_MCP_READ_ONLY; "
                         f"reconcile it by hand")
            return {}
        new_env = None
    elif "MCPReadOnlyEnvVar" in env_code or env.count(MRO_DOGFOOD) != 1:
        p.hand(site, f"{MRO_ENV}: not the generated shape this recipe knows (IsDogfoodEnv once, no "
                     f"MCPReadOnlyEnvVar); add the switch by hand")
        return {}
    else:
        new_env = env.replace(MRO_DOGFOOD, MRO_DOGFOOD + MRO_ENV_BLOCK.replace("{tag}", t)
                              .replace("{prefix}", prefix), 1)
    tools = p.read(MRO_TOOLS)
    spans = func_spans(tools or "", "RegisterTools")
    if tools is None or len(spans) != 1:
        p.hand(site, f"{MRO_TOOLS}: RegisterTools is not one top-level function")
        return {}
    a, b = spans[0]
    tcode = code_only(MRO_TOOLS, tools)
    if f'"{p.module}/internal/cliutil"' not in tools:
        p.hand(site, f"{MRO_TOOLS}: does not import cliutil, the shape this recipe knows")
        return {}
    pkg_names = package_decl_names(p.cli, "internal/mcp", MRO_TOOLS, p.texts)
    if MRO_DROP_IF in code_only(MRO_TOOLS, tools[a:b]) or MRO_DROP_FUNC in tcode:
        if not (MRO_DROP_IF in code_only(MRO_TOOLS, tools[a:b]) and MRO_DROP_FUNC in tcode
                and code_only(MRO_TOOLS, tools[a:b]).rstrip().endswith("dropNonReadOnlyTools(s)\n\t}\n}")):
            p.hand(site, f"{MRO_TOOLS}: a read-only drop is there, but not as the last statement of "
                         f"RegisterTools with its helper beside it; reconcile it by hand")
            return {}
        new_tools = None
    elif not tools[a:b].endswith(MRO_TAIL) or "dropNonReadOnlyTools" in pkg_names:
        p.hand(site, f"{MRO_TOOLS}: RegisterTools does not end with the Cobra-tree mirror, or the package "
                     f"already declares dropNonReadOnlyTools; place the drop after every registration by hand")
        return {}
    else:
        new_tools = tools[:b - 2] + MRO_DROP_CALL.replace("{tag}", t) + tools[b:]
    orch = p.read(MRO_ORCH)
    new_orch = None
    if orch is not None:
        espans = func_spans(orch, "handleCodeOrchExecute")
        if len(espans) != 1:
            p.hand(site, f"{MRO_ORCH}: handleCodeOrchExecute is not one top-level function")
            return {}
        ea, eb = espans[0]
        ocode = code_only(MRO_ORCH, orch)
        has_func = MRO_BLOCK_FUNC in ocode
        has_refuse = MRO_REFUSE in code_only(MRO_ORCH, orch[ea:eb])
        if not has_func and "codeOrchBlockedByMCPReadOnly" in ocode:
            p.hand(site, f"{MRO_ORCH}: names codeOrchBlockedByMCPReadOnly without the generated declaration")
            return {}
        if not has_refuse:
            hits = list(MRO_NIL.finditer(orch, ea, eb))
            if len(hits) != 1:
                p.hand(site, f"{MRO_ORCH}: handleCodeOrchExecute does not look up its endpoint once in the "
                             f"generated shape ({len(hits)} found); refuse non-GET calls by hand")
                return {}
            nil_end = hits[0].end()
            text = orch[:nil_end] + MRO_REFUSE_BLOCK.replace("{tag}", t) + orch[nil_end:]
        else:
            text = orch
        if not has_func:
            at = text.index("func handleCodeOrchExecute(")
            text = text[:at] + MRO_BLOCK_DECL.replace("{tag}", t) + text[at:]
        if text != orch:
            text = add_import(text, f"{p.module}/internal/cliutil")
            if f'"{p.module}/internal/cliutil"' not in text or '"strings"' not in text or '"fmt"' not in text:
                p.hand(site, f"{MRO_ORCH}: its import block is not the shape this recipe knows")
                return {}
            new_orch = text
    files = {MRO_TEST: render("mcp_read_only_switch_test.go.tmpl", PREFIX_=prefix + "_")}
    if orch is not None:
        files[MRO_EXEC_TEST] = render("mcp_read_only_execute_test.go.tmpl", PREFIX_=prefix + "_")
    for rel, want in files.items():
        cur = p.read(rel)
        if cur is not None and cur != want:
            p.hand(site, f"{rel}: differs from its template in tools/maintainer/handfix_replay/; merge the "
                         f"difference into the template or wire the fix by hand")
            return {}
    clash = []
    for f in sorted((p.cli / "internal" / "mcp").glob("*.go")):
        r = f"cli/internal/mcp/{f.name}"
        if r in files:
            continue
        code = code_only(r, p.read(r) or "")
        clash += [f"{n} ({r})" for n in MRO_NAMES if re.search(r"\b%s\b" % n, code)]
    if clash:
        p.hand(site, f"cli/internal/mcp: already names {', '.join(clash)}; the hand-fix's tests would not build "
                     f"next to it, so wire it by hand")
        return {}
    if new_env is not None:
        p.write(MRO_ENV, new_env, "the MCP read-only switch")
    if new_tools is not None:
        p.write(MRO_TOOLS, new_tools, "the read-only switch drops every tool without readOnlyHint")
    if new_orch is not None:
        p.write(MRO_ORCH, new_orch, "execute refuses every non-GET call under the read-only switch")
    for rel, want in files.items():
        if p.read(rel) is None:
            p.write(rel, want, "the read-only switch's regression test")
        p.add_tests_from(rel)
    p.pin(hid, MRO_ENV, want_const)
    p.pin(hid, MRO_ENV, MRO_ENV_FUNC)
    p.pin(hid, MRO_TOOLS, MRO_DROP_IF)
    p.pin(hid, MRO_TOOLS, MRO_DROP_FUNC)
    p.pin(hid, MRO_TEST, "func TestMCPReadOnlySwitchListsOnlyReadOnlyTools(t *testing.T) {")
    if orch is not None:
        p.pin(hid, MRO_ORCH, MRO_BLOCK_FUNC)
        p.pin(hid, MRO_ORCH, MRO_REFUSE)
        p.pin(hid, MRO_EXEC_TEST, "func TestCodeOrchExecuteRefusesNonGETUnderMCPReadOnly(t *testing.T) {")
    return {}


# sync-skips-withheld-row (#612): a row the credential check withholds from the
# store is skipped, not the batch; sync keeps walking and ends the resource
# stored, naming the rows (never fatal: synccpu), with its watermark where it was.
WITHHELD_GO = """// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-written (NOT generated): HID. A row the credential check withholds
// from the store is skipped and named, so one row never aborts a batch (#612).

package store

import (
\t"encoding/json"
\t"errors"
\t"fmt"
\t"strings"

\t"MODULE/internal/credkit"
)

// WithheldRowsError names the rows of a batch the credential check refused
// whole: each carried a credential this program holds, or its check ran out
// of budget. The batch's other rows were stored. errors.Is(err,
// credkit.ErrWithheld) holds for it.
type WithheldRowsError struct {
\tResource string
\tIDs      []string
}

func (e *WithheldRowsError) Error() string {
\treturn fmt.Sprintf("%s: %d row(s) not stored, withheld by the credential check (each carries a secret a vendor response returned); the next sync fetches them again: %s",
\t\te.Resource, len(e.IDs), strings.Join(e.IDs, ", "))
}

func (e *WithheldRowsError) Is(target error) bool { return target == credkit.ErrWithheld }

func isWithheldRow(err error) bool { return errors.Is(err, credkit.ErrWithheld) }

// WithheldEvent is the sync_warning event line that names a page's withheld rows.
func WithheldEvent(resource string, ids []string) string {
\tb, _ := json.Marshal(map[string]any{"event": "sync_warning", "resource": resource, "reason": "rows_withheld", "ids": ids})
\treturn string(b)
}

// WithheldSummary is the sync_summary event's "withheld" member (resource to
// row ids), or "" when no row was withheld.
func WithheldSummary(rows map[string][]string) string {
\tif len(rows) == 0 {
\t\treturn ""
\t}
\tb, _ := json.Marshal(rows)
\treturn `,"withheld":` + string(b)
}
"""

WITHHELD_TEST_GO = """// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-written (NOT generated): HID.

package store

import (
\t"bytes"
\t"encoding/json"
\t"errors"
\t"os"
\t"os/exec"
\t"path/filepath"
\t"strings"
\t"testing"

\t"MODULE/internal/credkit"
)

// One row carrying a held credential is withheld and named; the rows around
// it are stored, and the credential is nowhere in the store file (#612).
// It runs in a process of its own: a value stays held until exit, and this
// package's other tests must not run with it held.
func TestUpsertBatchSkipsWithheldRow(t *testing.T) {
\tif os.Getenv("WITHHELD_ROW_TEST_PROCESS") != "1" {
\t\tcmd := exec.Command(os.Args[0], "-test.run=^TestUpsertBatchSkipsWithheldRow$", "-test.count=1", "-test.v")
\t\tcmd.Env = append(os.Environ(), "WITHHELD_ROW_TEST_PROCESS=1")
\t\tout, err := cmd.CombinedOutput()
\t\tif err != nil || !bytes.Contains(out, []byte("--- PASS: TestUpsertBatchSkipsWithheldRow")) {
\t\t\tt.Fatalf("in a process of its own: %v\\n%s", err, out)
\t\t}
\t\treturn
\t}
\tsecret := "kitmem-" + strings.Repeat("Qx7v", 10)
\tcredkit.Hold("response:password", secret) // the store refuses only a held vendor response value (synccpu)
\tpath := filepath.Join(t.TempDir(), "store.db")
\ts, err := Open(path)
\tif err != nil {
\t\tt.Fatal(err)
\t}
\titems := []json.RawMessage{
\t\tjson.RawMessage(`{"id":"1","name":"first"}`),
\t\tjson.RawMessage(`{"id":"2","name":"note ` + secret + `"}`),
\t\tjson.RawMessage(`{"id":"3","name":"third"}`),
\t}
\tstored, _, _, err := s.UpsertBatchDetailed("kitmem_rows", items)
\tvar w *WithheldRowsError
\tif !errors.As(err, &w) || len(w.IDs) != 1 || !errors.Is(err, credkit.ErrWithheld) {
\t\tt.Fatalf("err = %v, want the one withheld row named", err)
\t}
\tif stored != 2 {
\t\tt.Fatalf("stored %d rows, want the 2 around the withheld one", stored)
\t}
\tif n, err := s.Count("kitmem_rows"); err != nil || n != 2 {
\t\tt.Fatalf("Count = %d, %v; want 2", n, err)
\t}
\t// A clean batch names nothing.
\tif _, _, _, err := s.UpsertBatchDetailed("kitmem_rows", items[:1]); err != nil {
\t\tt.Fatalf("a clean batch: %v", err)
\t}
\ts.Close()
\tfor _, f := range []string{path, path + "-wal"} {
\t\tif b, err := os.ReadFile(f); err == nil && bytes.Contains(b, []byte(secret)) {
\t\t\tt.Fatalf("%s carries the held credential", filepath.Base(f))
\t\t}
\t}
}
"""

WH_STORE = [
    ("withheld rows declared",
     "\tvar stored, skippedCount, extractFailures, typedFailures",
     "\tvar withheld []string // TAG\n\tvar stored, skippedCount, extractFailures, typedFailures",
     "\tvar withheld []string"),
    ("a withheld row is skipped",
     "\t\tif err := s.upsertGenericResourceTx(tx, resourceType, storageID, item); err != nil {\n",
     "\t\tif err := s.upsertGenericResourceTx(tx, resourceType, storageID, item); isWithheldRow(err) {\n"
     "\t\t\t// TAG: the credential check refused this row whole. Skip it, keep\n"
     "\t\t\t// the batch, and name it once the batch commits.\n"
     "\t\t\twithheld = append(withheld, storageID)\n"
     "\t\t\tcontinue\n"
     "\t\t} else if err != nil {\n",
     "upsertGenericResourceTx(tx, resourceType, storageID, item); isWithheldRow(err) {"),
    ("withheld rows named after the commit",
     "\treturn stored, extractFailures, typedFailures, nil\n}\n",
     "\tif len(withheld) > 0 { // TAG\n"
     "\t\treturn stored, extractFailures, typedFailures, &WithheldRowsError{Resource: resourceType, IDs: withheld}\n"
     "\t}\n"
     "\treturn stored, extractFailures, typedFailures, nil\n}\n",
     "&WithheldRowsError{Resource: resourceType, IDs: withheld}"),
]

WH_SYNC = [
    ("upsertResourceBatch", "every target's withheld rows declared",
     "\tvar stored, extractFailures, typedFailures int\n\tfor _, target := range order {\n",
     "\tvar stored, extractFailures, typedFailures int\n\tvar withheld []string // TAG\n\tfor _, target := range order {\n",
     "\tvar withheld []string"),
    ("upsertResourceBatch", "every target's withheld rows collected",
     "grouped[target])\n\t\tif err != nil {\n",
     "grouped[target])\n"
     "\t\tif w := (*store.WithheldRowsError)(nil); errors.As(err, &w) { // TAG\n"
     "\t\t\twithheld = append(withheld, w.IDs...)\n"
     "\t\t\terr = nil\n"
     "\t\t}\n"
     "\t\tif err != nil {\n",
     "if w := (*store.WithheldRowsError)(nil); errors.As(err, &w) {"),
    ("upsertResourceBatch", "every target's withheld rows named",
     "\treturn stored, extractFailures, typedFailures, nil\n}\n",
     "\tif len(withheld) > 0 { // TAG\n"
     "\t\treturn stored, extractFailures, typedFailures, &store.WithheldRowsError{Resource: resource, IDs: withheld}\n"
     "\t}\n"
     "\treturn stored, extractFailures, typedFailures, nil\n}\n",
     "&store.WithheldRowsError{Resource: resource, IDs: withheld}"),
    ("syncResource", "the resource's withheld rows declared",
     "\tvar consumedTotal int\n",
     "\tvar consumedTotal int\n\tvar withheldIDs []string // TAG\n",
     "\tvar withheldIDs []string"),
    ("syncResource", "a withheld row does not stop the walk",
     "\t\tstored, extractFailures, typedFailures, err := upsertResourceBatch(db, resource, items)\n\t\tif err != nil {\n",
     "\t\tstored, extractFailures, typedFailures, err := upsertResourceBatch(db, resource, items)\n"
     "\t\tvar pageWithheld *store.WithheldRowsError\n"
     "\t\tif errors.As(err, &pageWithheld) {\n"
     "\t\t\t// TAG: the credential check refused these rows whole; the rest of\n"
     "\t\t\t// the page is stored and the walk goes on. The resource ends stored,\n"
     "\t\t\t// naming them, and keeps its watermark, so the next run fetches\n"
     "\t\t\t// them again.\n"
     "\t\t\twithheldIDs = append(withheldIDs, pageWithheld.IDs...)\n"
     "\t\t\ttimestampOrderSafe = false\n"
     "\t\t\tif !humanFriendly {\n"
     "\t\t\t\tfmt.Fprintln(syncEvents, store.WithheldEvent(resource, pageWithheld.IDs))\n"
     "\t\t\t}\n"
     "\t\t\terr = nil\n"
     "\t\t}\n"
     "\t\tif err != nil {\n",
     "if errors.As(err, &pageWithheld) {"),
    ("syncResource", "a page of withheld rows is not an empty page",
     "\t\tif fetchedThisPage > 0 && stored == 0 {\n",
     "\t\tif fetchedThisPage > 0 && stored == 0 && pageWithheld == nil { // TAG\n",
     "stored == 0 && pageWithheld == nil {"),
    ("syncResource", "the resource ends stored, naming its withheld rows (synccpu: never fatal)",
     "\t// Integrity verdicts must precede completion persistence.",
     "\tif len(withheldIDs) > 0 { // TAG: before any completion is saved\n"
     "\t\treturn syncResult{Resource: resource, Count: cachedCount, Withheld: withheldIDs, Duration: time.Since(started)}\n"
     "\t}\n"
     "\t// Integrity verdicts must precede completion persistence.",
     "Withheld: withheldIDs, Duration: time.Since(started)}"),
    ("syncResource", "the resume point stays where the attempt began",
     "\t\treturn syncResult{Resource: resource, Count: cachedCount, Withheld: withheldIDs, Duration: time.Since(started)}\n",
     "\t\t// TAG: resume where this attempt began, not after\n"
     "\t\t// the page that held the withheld rows, so the next run reads them again.\n"
     "\t\tif err := SAVE(resource, SCOPEexistingCursor, cachedCount); err != nil {\n"
     "\t\t\treturn syncResult{Resource: resource, Count: cachedCount, Err: fmt.Errorf(\"saving sync progress for %s: %w\", resource, err), Duration: time.Since(started)}\n"
     "\t\t}\n"
     "\t\treturn syncResult{Resource: resource, Count: cachedCount, Withheld: withheldIDs, Duration: time.Since(started)}\n",
     "existingCursor, cachedCount); err != nil {"),
    ("syncResource", "a walk with withheld rows proves no partition",
     "\tif prune && flatReconcilable {\n",
     "\tif len(withheldIDs) > 0 { // TAG: reconcile never deletes a row the walk could not store\n"
     "\t\toutcome.complete = false\n"
     "\t\toutcome.reason = \"rows_withheld\"\n"
     "\t}\n"
     "\tif prune && flatReconcilable {\n",
     "outcome.reason = \"rows_withheld\""),
    ("syncResource", "no page moves the resume point past a withheld row",
     "\t\tif err := SAVE(resource, SCOPEnextCursor, totalCount); err != nil {\n",
     "\t\tpageCursor := nextCursor\n"
     "\t\tif len(withheldIDs) > 0 { // TAG: whatever ends this walk, the\n"
     "\t\t\t// next run resumes where it began and reads the withheld rows again.\n"
     "\t\t\tpageCursor = existingCursor\n"
     "\t\t}\n"
     "\t\tif err := SAVE(resource, SCOPEpageCursor, totalCount); err != nil {\n",
     "pageCursor = existingCursor"),
    # synccpu: a withheld row is reported, never fatal (the run exits 0 when every other row stored).
    (None, "syncResult carries the withheld rows",
     "\tIntegrityFailure bool\n",
     "\tIntegrityFailure bool\n\tWithheld         []string // TAG: rows not stored; every other row was\n",
     "\tWithheld         []string"),
    (None, "the run names each resource's withheld rows on stderr",
     "\t\t\tfor res := range results {\n",
     "\t\t\twithheldRows := map[string][]string{} // TAG\n"
     "\t\t\tfor res := range results {\n"
     "\t\t\t\tif len(res.Withheld) > 0 { // a withheld row is reported, never fatal: every other row stored, and the next sync fetches it again\n"
     "\t\t\t\t\tfmt.Fprintf(os.Stderr, \"warning: %v\\n\", &store.WithheldRowsError{Resource: res.Resource, IDs: res.Withheld})\n"
     "\t\t\t\t\twithheldRows[res.Resource] = res.Withheld\n"
     "\t\t\t\t}\n",
     "withheldRows[res.Resource] = res.Withheld"),
    (None, "the summary event names them",
     "\"duration_ms\":%d}`+\"\\n\",\n\t\t\t\t\ttotalSynced, totalResources, successCount, warnCount, errCount, elapsed.Milliseconds())\n",
     "\"duration_ms\":%d%s}`+\"\\n\",\n\t\t\t\t\ttotalSynced, totalResources, successCount, warnCount, errCount, elapsed.Milliseconds(), store.WithheldSummary(withheldRows)) // TAG\n",
     "store.WithheldSummary(withheldRows)"),
    (None, "the JSON summary names them",
     "\t\t\t\t\t\"duration_ms\":   elapsed.Milliseconds(),\n\t\t\t\t}\n",
     "\t\t\t\t\t\"duration_ms\":   elapsed.Milliseconds(),\n\t\t\t\t}\n"
     "\t\t\t\tif len(withheldRows) > 0 { // TAG\n"
     "\t\t\t\t\tsummary[\"withheld\"] = withheldRows\n"
     "\t\t\t\t}\n",
     "summary[\"withheld\"] = withheldRows"),
]


def r_withheld_rows(p: Plan, hid: str, entry: dict) -> dict:
    t = tag(hid)
    store_rel = "cli/internal/store/store.go"
    for rel, tpl in (("cli/internal/store/withheld.go", WITHHELD_GO),
                     ("cli/internal/store/withheld_test.go", WITHHELD_TEST_GO)):
        if not p.exists(rel):
            if not p.module:
                p.hand("withheld-rows", "cli/go.mod names no module")
                return {}
            p.write(rel, tpl.replace("MODULE", p.module).replace("HID", t), "withheld rows named")
        p.add_tests_from(rel)
    p.pin(hid, "cli/internal/store/withheld.go", "func isWithheldRow(err error) bool")
    for label, before, after, marker in WH_STORE:
        if p.edit("withheld-rows", store_rel, label, before, after.replace("TAG", t), marker):
            p.pin(hid, store_rel, marker)
    sync_rel = "cli/internal/cli/sync.go"
    if not p.exists(sync_rel) or "func upsertResourceBatch(" not in (p.read(sync_rel) or ""):
        return {}  # no REST sync walk: the store names the rows to every caller
    text = p.read(sync_rel) or ""
    walk = next((name for name in ("syncResource", "syncResourceWalk")
                 if any("upsertResourceBatch(db, resource, items)" in text[a:b] for a, b in func_spans(text, name))),
                None)  # the function that stores each page; None: the whole file, each anchor still unique
    scoped = "SaveSyncProgressInScope(resource, scopeKey," in text
    save, sc = ("db.SaveSyncProgressInScope", "scopeKey, ") if scoped else ("db.SaveSyncProgress", "")
    for scope, label, before, after, marker in WH_SYNC:
        scope = walk if scope == "syncResource" else scope  # None: the whole file, its anchor unique there
        before = before.replace("SAVE(", save + "(").replace("SCOPE", sc)
        after = after.replace("TAG", t).replace("SAVE(", save + "(").replace("SCOPE", sc)
        if "stderrW()" in text:  # this print escapes stderr through stderrW (output-escapes-c*-controls)
            after = after.replace("fmt.Fprintf(os.Stderr, ", "fmt.Fprintf(stderrW(), ")
        optional = label == "a walk with withheld rows proves no partition"  # no reconcile in this print
        if p.edit("withheld-rows", sync_rel, label, before, after, marker, scope=scope, required=not optional):
            p.pin(hid, sync_rel, marker)
    return {}


# limiter-ramps-only-while-pacing (synccpu): the adaptive limiter's blind ramp
# (x1.25 every 10 successes, no ceiling on a header-less API) grew a rate no
# request reached: sync printed rate_rps 6.6e24 on hubspot, and a 429's halving
# could no longer slow a single request. The ramp now grows only a rate the
# last Wait slept on.
LIM_REL = "cli/internal/cliutil/ratelimit.go"
LIM_TEST_REL = "cli/internal/cliutil/cliutil_test.go"
LIM_EDITS = [
    ("the limiter remembers whether its last Wait slept",
     "\tpending      []time.Time // in-flight reservedAt values; cancel must not rewind past these\n}\n",
     "\tpending      []time.Time // in-flight reservedAt values; cancel must not rewind past these\n"
     "\tpaced        bool        // TAG: the last Wait slept, so the rate is what holds requests back\n}\n",
     "\tpaced        bool"),
    ("Wait records it",
     "\tl.lastRequest = reservedAt\n\tif sleep > 0 {\n",
     "\tl.lastRequest = reservedAt\n\tl.paced = sleep > 0\n\tif sleep > 0 {\n",
     "\tl.paced = sleep > 0\n"),
    ("the blind ramp grows only a rate that is pacing",
     "\tl.successes++\n\tif l.successes >= l.rampAfter {\n",
     "\tif !l.paced { // TAG: a rate the requests never reach is not raised\n"
     "\t\treturn // (unbounded, it reached 6.6e24 on hubspot and a 429's halving could no longer slow a request)\n"
     "\t}\n"
     "\tl.successes++\n\tif l.successes >= l.rampAfter {\n",
     "\tif !l.paced {"),
]
LIM_TEST_EDITS = [
    ("the ramp test: no ramp until the rate paces",
     "\tl := NewAdaptiveLimiterAuto(2.0)\n\tstartRate := l.Rate()\n\tfor i := 0; i < l.rampAfter; i++ {\n\t\tl.OnSuccess()\n",
     "\tl := NewAdaptiveLimiterAuto(2.0)\n\tstartRate := l.Rate()\n"
     "\tfor i := 0; i < 5*l.rampAfter; i++ { // TAG\n"
     "\t\tl.OnSuccess() // no Wait slept: the rate is not what holds requests back\n"
     "\t}\n"
     "\tif got := l.Rate(); got != startRate {\n"
     "\t\tt.Fatalf(\"Rate() ramped to %v with no Wait pacing, want %v\", got, startRate)\n"
     "\t}\n"
     "\tl.paced = true\n"
     "\tfor i := 0; i < l.rampAfter; i++ {\n\t\tl.OnSuccess()\n",
     "with no Wait pacing, want %v"),
]


def r_limiter_paced(p: Plan, hid: str, entry: dict) -> dict:
    t = tag(hid)
    for rel, edits in ((LIM_REL, LIM_EDITS), (LIM_TEST_REL, LIM_TEST_EDITS)):
        for label, before, after, marker in edits:
            if p.edit("limiter-paced", rel, label, before, after.replace("TAG", t), marker):
                p.pin(hid, rel, marker)
    p.add_tests_from(LIM_TEST_REL)
    return {}


# sync-progress-measured-rate (#694): sync_progress printed the adaptive
# limiter's ceiling as rate_rps. The recipe measures the rows the walk stored
# over a recent window, reports that as rows_per_sec (rate_rps keeps its name
# and now carries it), and gives the ceiling its own name.
SYNC_REL = "cli/internal/cli/sync.go"
RATE_HELPER = "cli/internal/cli/sync_throughput.go"
RATE_TEST = "cli/internal/cli/sync_throughput_test.go"
RATE_HUMAN = re.compile(r"(\t+)if currentRate > 0 \{\n(\t+[^\n]*)\[%\.1f req/s\]\", resource, atomic\.LoadInt64\(&progressCount\), currentRate\)")
RATE_JSON = ("\"fetched\":%d,\"rate_rps\":%.1f}`+\"\\n\", resource, atomic.LoadInt64(&progressCount), currentRate)")
RATE_JSON_IF = re.compile(r"(\t+)if currentRate > 0 \{\n(\t+[^\n]*)\"fetched\":%d,\"rate_rps\":%\.1f\}`")
DEP_EMIT = ("func emitDependentSyncProgress(w io.Writer, resource string, done, total int, rate float64) {\n"
            "\tif rate > 0 {\n"
            "\t\tfmt.Fprintf(w, `{\"event\":\"sync_progress\",\"resource\":\"%s\",\"parents_done\":%d,\"parents\":%d,\"rate_rps\":%.1f}`+\"\\n\", resource, done, total, rate)\n"
            "\t\treturn\n"
            "\t}\n"
            "\tfmt.Fprintf(w, `{\"event\":\"sync_progress\",\"resource\":\"%s\",\"parents_done\":%d,\"parents\":%d}`+\"\\n\", resource, done, total)\n"
            "}\n")
DEP_EMIT_NEW = ("func emitDependentSyncProgress(w io.Writer, resource string, done, total int, rate, measured float64) { // TAG\n"
                "\tfmt.Fprintf(w, `{\"event\":\"sync_progress\",\"resource\":\"%s\",\"parents_done\":%d,\"parents\":%d%s}`+\"\\n\", resource, done, total, syncProgressRateJSON(measured, rate))\n"
                "}\n")
DEP_CALL = "emitDependentSyncProgress(syncEvents, dep.Name, done, depProgress.total, c.RateLimit())"
DEP_CALL_NEW = "emitDependentSyncProgress(syncEvents, dep.Name, done, depProgress.total, c.RateLimit(), depRate.rowsPerSec(time.Now(), depRowsStored))"
SYNC_RESOURCE_SIG = re.compile(r"func syncResource\(ctx context\.Context, c interface \{\n.*?\n\}, (.*?)\) syncResult \{", re.S)
SYNC_ARGS_CALL = re.compile(r"SYNC_ARGS\(([^)]*)\)")
SYNC_ARG_BY_TYPE = {"string": '""', "bool": "false", "int": "0", "*store.Store": "db",
                    "*syncUserParams": "&syncUserParams{}", "[]string": "nil", "io.Writer": "EVENTS",
                    "dependentResourceDef": "dep", "map[string]syncResult": "nil"}
DEP_SIG = re.compile(r"func syncDependentResource\(ctx context\.Context, c interface \{\n.*?\n\}, (.*?)\) syncResult \{", re.S)
DEP_ARGS_CALL = re.compile(r"DEP_ARGS\(([^)]*)\)")


def sync_resource_args(p: Plan, sig: re.Pattern = SYNC_RESOURCE_SIG) -> str | None:
    """The argument list a test passes syncResource (or, with DEP_SIG,
    syncDependentResource) after its client, read from this print's own
    signature (a few prints add one), or None if unknown."""
    for f in sorted((p.cli / "internal" / "cli").glob("*.go")):
        m = sig.search(code_only(f.name, p.read(f"cli/internal/cli/{f.name}") or ""))
        if not m:
            continue
        names, typ, args = [], None, []
        for part in reversed(m.group(1).split(", ")):
            name, _, t = part.partition(" ")
            typ = t or typ
            names.append((name, typ))
        for name, typ in reversed(names):
            lit = "resource" if name == "resource" else SYNC_ARG_BY_TYPE.get(typ)
            if lit is None:
                return None
            args.append(lit)
        return ", ".join(args)
    return None


def render_sync_test(p: Plan, site: str, template: str) -> str | None:
    args = sync_resource_args(p)
    if args is None:
        p.hand(site, f"{SYNC_REL}: syncResource has a signature this recipe cannot call; write its test by hand")
        return None
    return SYNC_ARGS_CALL.sub(lambda m: args.replace("EVENTS", m.group(1)), render(template, MODULE=p.module))


def write_template(p: Plan, site: str, rel: str, want: str, template: str, label: str) -> bool:
    cur = p.read(rel)
    if cur is not None and cur != want:
        p.hand(site, f"{rel}: differs from tools/maintainer/handfix_replay/{template}; this file is the template's, "
                     f"so merge the difference into the template or wire the fix by hand")
        return False
    if cur is None:
        p.write(rel, want, label)
    return True


def r_sync_measured_rate(p: Plan, hid: str, entry: dict) -> dict:
    site, t = "sync-measured-rate", tag(hid)
    s = p.read(SYNC_REL)
    if s is None or not p.module:
        p.hand(site, f"{SYNC_REL}: missing, or cli/go.mod names no module, so the measured rate cannot be wired")
        return {}
    test = render_sync_test(p, site, "sync_throughput_test.go.tmpl")
    if test is None or not write_template(p, site, RATE_HELPER, render("sync_throughput.go.tmpl"), "sync_throughput.go.tmpl",
                                          "sync's measured rate") \
            or not write_template(p, site, RATE_TEST, test, "sync_throughput_test.go.tmpl", "sync's measured rate test"):
        return {}
    decl = "syncRate := newSyncThroughput(time.Now())"
    p.edit(site, SYNC_REL, "the walk's rate is measured from its start", "\tvar progressCount int64\n",
           f"\tvar progressCount int64\n\t{decl} // {t}\n", decl)
    sample = "measuredRate := syncRate.rowsPerSec(time.Now(), atomic.LoadInt64(&progressCount))"
    p.edit(site, SYNC_REL, "each page samples the measured rate", "\t\tcurrentRate := c.RateLimit()\n",
           f"\t\tcurrentRate := c.RateLimit()\n\t\t{sample}\n", sample)
    text = "syncProgressRateText(measuredRate, currentRate)"
    if not p.present(SYNC_REL, text):
        m = RATE_HUMAN.search(p.read(SYNC_REL) or "")
        if m is None:
            p.hand(site, f"{SYNC_REL}: the human progress line is not the shape this recipe knows")
        else:
            p.edit(site, SYNC_REL, "the human line says rows/s", m.group(0),
                   f"{m.group(1)}if measuredRate > 0 || currentRate > 0 {{\n{m.group(2)}%s\", resource, "
                   f"atomic.LoadInt64(&progressCount), {text})", text)
    fields = "syncProgressRateJSON(measuredRate, currentRate)"
    if not p.present(SYNC_REL, fields):
        m = RATE_JSON_IF.search(p.read(SYNC_REL) or "")
        if m is None or RATE_JSON not in (p.read(SYNC_REL) or ""):
            p.hand(site, f"{SYNC_REL}: the sync_progress event is not the shape this recipe knows")
        else:
            cur = p.read(SYNC_REL)
            a = cur.index(m.group(0))
            b = cur.index(RATE_JSON, a) + len(RATE_JSON)
            new = (f"{m.group(1)}if measuredRate > 0 || currentRate > 0 {{\n{m.group(2)}\"fetched\":%d%s}}`+\"\\n\", "
                   f"resource, atomic.LoadInt64(&progressCount), {fields})")
            p.edit(site, SYNC_REL, "sync_progress reports what was measured", cur[a:b], new, fields)
    if "func emitDependentSyncProgress(" in (p.read(SYNC_REL) or ""):
        p.edit(site, SYNC_REL, "the dependent event reports what was measured", DEP_EMIT, DEP_EMIT_NEW.replace("TAG", t),
               "syncProgressRateJSON(measured, rate)")
        p.edit(site, SYNC_REL, "the dependent walk's rate starts with its parents",
               "\tdryRunHit := false\n\tcancelSeen := false\n",
               "\tdepRate := newSyncThroughput(time.Now())\n\tvar depRowsStored int64\n\tdryRunHit := false\n\tcancelSeen := false\n",
               "depRate := newSyncThroughput(time.Now())")
        p.edit(site, SYNC_REL, "each parent's rows count", "\t\trep := ev.rep\n\t\treportedParents++\n",
               "\t\trep := ev.rep\n\t\tdepRowsStored += int64(rep.stored)\n\t\treportedParents++\n",
               "depRowsStored += int64(rep.stored)")
        for label, head in (("the heartbeat reports the measured rate", "if done, emit := depProgress.heartbeat(); emit {\n\t\t\t\t\t"),
                            ("each parent reports the measured rate", "if done, emit := depProgress.noteParent(); emit {\n\t\t\t\t")):
            p.edit(site, SYNC_REL, label, head + DEP_CALL, head + DEP_CALL_NEW, head + DEP_CALL_NEW)
        p.pin(hid, SYNC_REL, "syncProgressRateJSON(measured, rate)")
        p.pin(hid, SYNC_REL, "depRate.rowsPerSec(time.Now(), depRowsStored)")
    p.add_tests_from(RATE_TEST)
    p.pin(hid, SYNC_REL, sample)
    p.pin(hid, SYNC_REL, fields)
    p.pin(hid, SYNC_REL, text)
    p.pin(hid, SYNC_REL, '"rate_rps":%.1f', absent=True)
    p.pin(hid, RATE_HELPER, "func syncProgressRateJSON(rowsPerSec, limiterCeiling float64) string {")
    p.pin(hid, RATE_TEST, "func TestSyncProgressRateNamesWhatWasMeasured(t *testing.T) {")
    return {}


# sync-progress-throttled (#696): every write to stdout or stderr costs a full
# credential check, whatever its size, and sync wrote one sync_progress line
# per page. The recipe lets a resource's walk write its first page's line and
# then at most one every syncProgressEvery; sync_complete keeps the final count.
THROTTLE_HELPER = "cli/internal/cli/sync_progress_throttle.go"
THROTTLE_TEST = "cli/internal/cli/sync_progress_throttle_test.go"
THROTTLE_SITE = re.compile(r"((?:\t\t// Progress reporting[^\n]*\n)?\t\tcurrentRate := c\.RateLimit\(\)\n(?:\t\tmeasuredRate := [^\n]*\n)?)"
                           r"\t\tif humanFriendly \{\n")


def r_sync_progress_throttled(p: Plan, hid: str, entry: dict) -> dict:
    site, t = "sync-progress-throttled", tag(hid)
    if p.read(SYNC_REL) is None or not p.module:
        p.hand(site, f"{SYNC_REL}: missing, or cli/go.mod names no module, so the progress throttle cannot be wired")
        return {}
    test = render_sync_test(p, site, "sync_progress_throttle_test.go.tmpl")
    if test is None or not write_template(p, site, THROTTLE_HELPER, render("sync_progress_throttle.go.tmpl"),
                                          "sync_progress_throttle.go.tmpl", "sync's progress throttle") \
            or not write_template(p, site, THROTTLE_TEST, test, "sync_progress_throttle_test.go.tmpl",
                                  "sync's progress throttle test"):
        return {}
    decl = "var lastProgressAt time.Time"
    p.edit(site, SYNC_REL, "each walk times its own progress lines", "\tvar progressCount int64\n",
           f"\tvar progressCount int64\n\t{decl} // {t}\n", decl)
    guard = "if !syncProgressDue(&lastProgressAt) {"
    if not p.present(SYNC_REL, guard):
        m = THROTTLE_SITE.search(p.read(SYNC_REL) or "")
        if m is None:
            p.hand(site, f"{SYNC_REL}: the per-page progress block is not the shape this recipe knows")
        else:
            p.edit(site, SYNC_REL, "a page writes a progress line only when one is due", m.group(0),
                   f"{m.group(1)}\t\t{guard} // {t}\n\t\t\t// No line this page: each write costs a full credential check.\n"
                   f"\t\t}} else if humanFriendly {{\n", guard)
    p.add_tests_from(THROTTLE_TEST)
    p.pin(hid, SYNC_REL, decl)
    p.pin(hid, SYNC_REL, guard)
    p.pin(hid, THROTTLE_HELPER, "func syncProgressDue(last *time.Time) bool {")
    p.pin(hid, THROTTLE_TEST, "func TestSyncWritesProgressAtMostOncePerInterval(t *testing.T) {")
    return {}


# sync-forbidden-not-partial (#692): a resource the vendor refuses this token
# (HTTP 403) never completes, so its sync_state row held the whole store at
# partial for good. The recipe records the refusal beside sync_state, clears it
# as each attempt starts, and has store_status say complete_with_skips only
# when every other resource finished. Failures stay partial and are named.
OUT_HELPER = "cli/internal/cli/sync_outcome.go"
OUT_TEST = "cli/internal/cli/sync_outcome_test.go"
OUT_STORE = "cli/internal/store/sync_forbidden.go"
OUT_MCP = "cli/internal/mcp/sync_coverage.go"
OUT_MCP_TEST = "cli/internal/mcp/sync_coverage_test.go"
OUT_DEP_TEST = "cli/internal/cli/sync_forbidden_dependent_test.go"
OUT_TOOLS = "cli/internal/mcp/tools.go"
OUT_START = re.compile(r"(?m)^(\t+)if err := db\.SaveSyncProgress(?:InScope)?\(([\w.]+),[^\n]*\n[^\n]*"
                       r"syncResult\{Resource: ([\w.]+), Err: fmt\.Errorf\(\"saving sync progress for %s: starting attempt")
OUT_FIELD = re.compile(r"(?m)^\tWarn +error\n")
OUT_FLAT_WARN = ("Warn: fmt.Errorf(\"skipped due to insufficient access: %s (%s)\", resource, w.Reason), "
                 "Duration: time.Since(started)}")
OUT_DEP_WARN = ("\t\t\tWarn:     fmt.Errorf(\"skipped due to insufficient access: %s (%s on all %d parents)\", dep.Name, "
                "firstDenial.Reason, len(parentRows)),\n")
OUT_DEP_OLD_MARK = "ForbiddenKey: syncForbiddenKey(firstDenial, 0, dep.Name),"
OUT_DEP_MARK = "ForbiddenKey: dependentForbiddenKey,"
OUT_DEP_IF = "\tif deniedParents == len(parentRows) && totalCount == 0 && firstDenial != nil {\n"
OUT_DEP_FIELD = re.compile(r"(?m)^\tfirstDenial( +)\*accessWarning\n")
OUT_DEP_WORKER = re.compile(r"(?m)^(\t+)rep\.firstDenial = w\n")
OUT_DEP_COUNT = re.compile(r"(?m)^(\t+)deniedParents\+\+\n")
OUT_RESULTS = re.compile(r"(?m)^(\t+)for res := range results \{\n")
OUT_DEP_RESULTS = re.compile(r"(?m)^(\t+)for _, res := range depResults \{\n")
OUT_TOTALS = re.compile(r"(?m)^(\t+)totalResources := successCount \+ warnCount \+ errCount\n")
OUT_MAP_END = re.compile(r"(?m)^(\t+)\"duration_ms\": +elapsed\.Milliseconds\(\),\n\t+\}\n")
OUT_SUMMARY_WITHHELD = "store.WithheldSummary(withheldRows))"
OUT_SUMMARY_PLAIN = ("\"errored\":%d,\"duration_ms\":%d}`+\"\\n\",\n\t\t\t\t\ttotalSynced, totalResources, successCount, "
                     "warnCount, errCount, elapsed.Milliseconds())")
OUT_STATUS = ("\t\tif completed == checkpoints {\n\t\t\treturn mcpStoreStatusReady, nil\n\t\t}\n"
              "\t\treturn mcpStoreStatusPartial, nil\n")
OUT_ENVELOPES = (re.compile(r"return toolResultJSON\((mcpSearchEnvelope\([^\n]*\))\)\n"),
                 re.compile(r"return toolResultJSON\((mcpSQLEnvelope\([^\n]*\))\)\n"))


def outcome_helper(p: Plan) -> str:
    """The helper, writing through termio or stderrW() on a print whose sync
    does (a test there refuses a direct terminal write)."""
    text = render("sync_outcome.go.tmpl", MODULE=p.module)
    sync = p.read(SYNC_REL) or ""
    if f'"{p.module}/internal/termio"' not in sync:
        if "stderrW()" in sync:
            return text.replace("os.Stderr", "stderrW()").replace('\t"os"\n', "")
        return text
    return (text.replace("os.Stderr", "termio.Stderr()").replace('\t"os"\n', "")
            .replace(f'\t"{p.module}/internal/store"\n', f'\t"{p.module}/internal/store"\n\t"{p.module}/internal/termio"\n'))


def r_sync_forbidden(p: Plan, hid: str, entry: dict) -> dict:
    site, t = "sync-forbidden", tag(hid)
    s = p.read(SYNC_REL)
    if s is None or not p.module:
        p.hand(site, f"{SYNC_REL}: missing, or cli/go.mod names no module, so the skip cannot be recorded")
        return {}
    starts = OUT_START.findall(s)
    flat = [x for x in starts if x[2] == "resource"]
    if len(flat) != 1 or OUT_FLAT_WARN not in s or not OUT_FIELD.search(s):
        p.hand(site, f"{SYNC_REL}: {len(flat)} flat attempt start(s) and no recognized access-warning return; "
                     f"this recipe knows one of each, so wire the skip by hand")
        return {}
    test = render_sync_test(p, site, "sync_outcome_test.go.tmpl")
    if test is None:
        return {}
    for rel, want, template, label in (
            (OUT_HELPER, outcome_helper(p), "sync_outcome.go.tmpl", "sync's per-run outcomes"),
            (OUT_TEST, test, "sync_outcome_test.go.tmpl", "sync's forbidden-skip test"),
            (OUT_STORE, render("sync_forbidden_store.go.tmpl"), "sync_forbidden_store.go.tmpl", "the store's forbidden record"),
            (OUT_MCP, render("sync_coverage_mcp.go.tmpl", MODULE=p.module), "sync_coverage_mcp.go.tmpl", "store_status complete_with_skips"),
            (OUT_MCP_TEST, render("sync_coverage_mcp_test.go.tmpl", MODULE=p.module), "sync_coverage_mcp_test.go.tmpl", "store_status test")):
        if not write_template(p, site, rel, want, template, label):
            return {}
    p.edit(site, SYNC_REL, "syncResult says what was refused", OUT_FIELD.search(s).group(0),
           OUT_FIELD.search(s).group(0) + f"\tForbiddenKey     string // {t}: the sync_state key the vendor refused\n",
           "\tForbiddenKey ")
    for indent, key, res in starts:
        clear = f"if err := db.ClearSyncForbidden({key}); err != nil {{"
        line = re.search(r"(?m)^%sif err := db\.SaveSyncProgress(?:InScope)?\(%s,[^\n]*\n[^\n]*starting attempt" % (indent, re.escape(key)),
                         p.read(SYNC_REL)).group(0)
        p.edit(site, SYNC_REL, f"an attempt at {key} starts unrefused", line,
               f"{indent}{clear} // {t}\n{indent}\treturn syncResult{{Resource: {res}, Err: fmt.Errorf(\"clearing the forbidden "
               f"mark for %s: %w\", {res}, err), Duration: time.Since(started)}}\n{indent}}}\n{line}", clear)
        p.pin(hid, SYNC_REL, clear)
    flat_key = flat[0][1]
    mark = f"ForbiddenKey: syncForbiddenKey(w, pagesFetched, {flat_key}),"
    p.edit(site, SYNC_REL, "a flat 403 is recorded as a skip", OUT_FLAT_WARN,
           OUT_FLAT_WARN.replace("Duration: time.Since(started)}", f"{mark} Duration: time.Since(started)}}"), mark)
    p.pin(hid, SYNC_REL, mark)
    obsolete = r_sync_forbidden_dependent(p, hid, entry)
    note = "resourceOutcomes.note(db, res, c.DryRun)"
    if not p.present(SYNC_REL, "resourceOutcomes := &syncOutcomes{}"):
        cur = p.read(SYNC_REL) or ""
        m = OUT_RESULTS.search(cur)
        if m is None:
            p.hand(site, f"{SYNC_REL}: no results loop, so a run's outcomes cannot be collected")
            return {}
        p.edit(site, SYNC_REL, "a run collects its outcomes", m.group(0),
               f"{m.group(1)}resourceOutcomes := &syncOutcomes{{}} // {t}\n{m.group(0)}{m.group(1)}\t{note}\n",
               "resourceOutcomes := &syncOutcomes{}")
        m = OUT_DEP_RESULTS.search(p.read(SYNC_REL) or "")
        if m is not None:
            p.edit(site, SYNC_REL, "dependent outcomes are collected", m.group(0), f"{m.group(0)}{m.group(1)}\t{note}\n",
                   "for _, res := range depResults {\n" + m.group(1) + "\t" + note)
    human = "resourceOutcomes.printHuman()"
    if not p.present(SYNC_REL, human):
        m = OUT_TOTALS.search(p.read(SYNC_REL) or "")
        if m is None:
            p.hand(site, f"{SYNC_REL}: no run totals, so the human summary cannot name the outcomes")
        else:
            p.edit(site, SYNC_REL, "the human summary names the outcomes", m.group(0),
                   f"{m.group(0)}{m.group(1)}if humanFriendly {{\n{m.group(1)}\t{human}\n{m.group(1)}}}\n", human)
    summary = "resourceOutcomes.summaryJSON()"
    if not p.present(SYNC_REL, summary):
        cur = p.read(SYNC_REL) or ""
        if OUT_SUMMARY_WITHHELD in cur:
            p.edit(site, SYNC_REL, "sync_summary names the outcomes", OUT_SUMMARY_WITHHELD,
                   f"store.WithheldSummary(withheldRows)+{summary})", summary)
        else:
            p.edit(site, SYNC_REL, "sync_summary names the outcomes", OUT_SUMMARY_PLAIN,
                   OUT_SUMMARY_PLAIN.replace('"duration_ms":%d}', '"duration_ms":%d%s}')[:-1] + f", {summary})", summary)
    add = "resourceOutcomes.addTo(summary)"
    if not p.present(SYNC_REL, add):
        m = OUT_MAP_END.search(p.read(SYNC_REL) or "")
        if m is None:
            p.hand(site, f"{SYNC_REL}: no machine summary map, so it cannot name the outcomes")
        else:
            indent = m.group(1)[:-1]
            p.edit(site, SYNC_REL, "the machine summary names the outcomes", m.group(0), f"{m.group(0)}{indent}{add}\n", add)
    p.edit(site, OUT_TOOLS, "store_status settles an incomplete store", OUT_STATUS,
           OUT_STATUS.replace("\t\treturn mcpStoreStatusPartial, nil\n",
                              f"\t\treturn mcpIncompleteStoreStatus(db, completed) // {t}\n"),
           "return mcpIncompleteStoreStatus(db, completed)")
    for pattern in OUT_ENVELOPES:
        tools = p.read(OUT_TOOLS) or ""
        m = pattern.search(tools)
        if m is None:
            if "mcpWithSyncCoverage(db, storeStatus, " + pattern.pattern[len(r"return toolResultJSON\(("):].split("\\")[0] not in tools:
                p.hand(site, f"{OUT_TOOLS}: the envelope {pattern.pattern} is not the shape this recipe knows")
            continue
        p.edit(site, OUT_TOOLS, "the envelope names the coverage", m.group(0),
               f"return toolResultJSON(mcpWithSyncCoverage(db, storeStatus, {m.group(1)}))\n",
               f"mcpWithSyncCoverage(db, storeStatus, {m.group(1)})")
    p.add_tests_from(OUT_TEST)
    p.add_tests_from(OUT_MCP_TEST)
    p.pin(hid, SYNC_REL, note)
    p.pin(hid, SYNC_REL, summary)
    p.pin(hid, OUT_TOOLS, "return mcpIncompleteStoreStatus(db, completed)")
    p.pin(hid, OUT_TOOLS, "mcpWithSyncCoverage(db, storeStatus, ")
    p.pin(hid, OUT_STORE, "func (s *Store) MarkSyncForbidden(stateKey string) error {")
    p.pin(hid, OUT_MCP, 'const mcpStoreStatusCompleteWithSkips mcpStoreStatusKind = "complete_with_skips"')
    p.pin(hid, OUT_MCP_TEST, "func TestStoreStatusSeparatesForbiddenFromBroken(t *testing.T) {")
    return obsolete


def r_sync_forbidden_dependent(p: Plan, hid: str, entry: dict) -> dict:
    """A dependent is a forbidden skip only when EVERY parent was refused
    outright (a 403 before any page). A 400, 401, 404, 429 or a 403 after a
    page on any parent keeps it partial, whichever parent reports first: the
    skip used to follow the first denial drained (Codex syncfix r1 P1). Also a
    shape check, so a print carrying the first-denial gate is upgraded."""
    site, t = "sync-forbidden", tag(hid)
    s = p.read(SYNC_REL) or ""
    if not any(x in s for x in (OUT_DEP_WARN, OUT_DEP_OLD_MARK, OUT_DEP_MARK)):
        return {}  # no dependent access skip in this print
    m, w, c = OUT_DEP_FIELD.search(s), OUT_DEP_WORKER.search(s), OUT_DEP_COUNT.search(s)
    if not (m and w and c and "\tvar deniedParents int\n" in s and OUT_DEP_IF in s):
        p.hand(site, f"{SYNC_REL}: the dependent's denial bookkeeping is not the shape this recipe knows, so gate "
                     f"its forbidden skip on every parent's outright 403 by hand")
        return {}
    test = render(OUT_DEP_TEST.rsplit("/", 1)[1] + ".tmpl", MODULE=p.module)
    args = sync_resource_args(p, DEP_SIG)
    parents = re.search(r"parentRows, err := dependentParentRows\(db, ([^,]+), ", s)
    if args is None or parents is None:
        p.hand(site, f"{SYNC_REL}: syncDependentResource has a signature or parent lookup this recipe cannot call")
        return {}
    test = DEP_ARGS_CALL.sub(lambda x: args.replace("EVENTS", x.group(1)), test).replace("PARENT_PARTITION", parents.group(1))
    if not write_template(p, site, OUT_DEP_TEST, test, "sync_forbidden_dependent_test.go.tmpl",
                          "the dependent forbidden-skip test"):
        return {}
    pad = m.group(1) + " " * 4
    p.edit(site, SYNC_REL, "a parent says whether it was refused outright", m.group(0),
           f"{m.group(0)}\trefused{pad}bool // {t}: an outright 403 before any page\n", "\trefused ")
    worker = 'rep.refused = syncForbiddenKey(w, pagesFetched, dep.Name) != ""'
    p.edit(site, SYNC_REL, "a parent records an outright refusal", w.group(0), f"{w.group(0)}{w.group(1)}{worker}\n", worker)
    decl = "\tvar refusedParents int"
    p.edit(site, SYNC_REL, "the dependent counts outright refusals", "\tvar deniedParents int\n",
           f"\tvar deniedParents int\n\tvar refusedParents int // {t}: parents refused outright (parentReport.refused)\n", decl)
    count = OUT_DEP_COUNT.search(p.read(SYNC_REL) or "")
    i = count.group(1)
    p.edit(site, SYNC_REL, "an outright refusal is counted", count.group(0),
           f"{count.group(0)}{i}if rep.refused {{\n{i}\trefusedParents++\n{i}}}\n", "refusedParents++")
    gate = "dependentForbiddenKey = syncForbiddenKey(firstDenial, 0, dep.Name)"
    p.edit(site, SYNC_REL, "the dependent skip needs every parent refused", OUT_DEP_IF,
           f"\t// {t}: a skip only when every parent was refused outright; any other\n"
           f"\t// denial on any parent keeps the dependent partial, in either order.\n"
           f"\tdependentForbiddenKey := \"\"\n\tif refusedParents == len(parentRows) {{\n\t\t{gate}\n\t}}\n{OUT_DEP_IF}", gate)
    cur = p.read(SYNC_REL) or ""
    if OUT_DEP_OLD_MARK in cur:
        p.edit(site, SYNC_REL, "the dependent skip follows every parent", OUT_DEP_OLD_MARK, OUT_DEP_MARK, OUT_DEP_MARK)
    else:
        p.edit(site, SYNC_REL, "a dependent refused on every parent is recorded as a skip", OUT_DEP_WARN,
               OUT_DEP_WARN + f"\t\t\t{OUT_DEP_MARK}\n", OUT_DEP_MARK)
    p.add_tests_from(OUT_DEP_TEST)
    for needle in (worker, "refusedParents++", "if refusedParents == len(parentRows) {", gate, OUT_DEP_MARK):
        p.pin(hid, SYNC_REL, needle)
    p.pin(hid, OUT_DEP_TEST, "func TestSyncDependentSkipNeedsEveryParentRefused(t *testing.T) {")
    return {OUT_DEP_OLD_MARK: "the dependent skip now needs every parent refused outright (refusedParents), not the first denial"}


# mcp-search-desc-resources (#629): the <api>_search tool's description was
# the same sentence in every connector and named none of the API's resources,
# so a host that picks tools by matching words (BM25 over name and
# description) never showed it for "<api> <resource>". The recipe writes
# codeOrchSearchResources (the resource families of codeOrchEndpoints, capped)
# and appends it to that one WithDescription call. The same function is
# proposed for the press template; the registry names the upstream PR.
SEARCH_DESC_HELPER = "cli/internal/mcp/search_desc.go"
SEARCH_DESC_TEST = "cli/internal/mcp/search_desc_test.go"
CODE_ORCH_REL = "cli/internal/mcp/code_orch.go"
# One whole line: the call holds one Go string literal and ends the line, so
# the helper can never be appended to another option on the same line.
SEARCH_DESC_LINE = re.compile(r'(?m)^(\t+mcplib\.WithDescription\("Search the ([A-Za-z0-9_. -]+) API for endpoints matching '
                              r'a natural-language query\.(?:[^"\\\n]|\\.)*")\),\n')


def r_search_desc(p: Plan, hid: str, entry: dict) -> dict:
    site = "mcp-search-desc-resources"
    s = p.read(CODE_ORCH_REL)
    if s is None:
        p.hand(site, f"{CODE_ORCH_REL}: missing, so the search tool's description cannot name its resources")
        return {}
    if not write_template(p, site, SEARCH_DESC_HELPER, render("search_desc.go.tmpl"), "search_desc.go.tmpl",
                          "the search tool's resource list") \
            or not write_template(p, site, SEARCH_DESC_TEST, render("search_desc_test.go.tmpl"), "search_desc_test.go.tmpl",
                                  "the search tool's ranking test"):
        return {}
    call = "+codeOrchSearchResources("
    if not p.present(CODE_ORCH_REL, call, "RegisterCodeOrchestrationTools"):
        spans = func_spans(s, "RegisterCodeOrchestrationTools")
        hits = [m for a, b in spans for m in SEARCH_DESC_LINE.finditer(s[a:b])]
        if len(hits) != 1:
            p.hand(site, f"{CODE_ORCH_REL}: RegisterCodeOrchestrationTools has {len(hits)} <api>_search description "
                         f"lines of the shape this recipe knows (want 1); append "
                         f"+codeOrchSearchResources(\"<api>\", codeOrchEndpoints) to it by hand")
            return {}
        m = hits[0]
        p.edit(site, CODE_ORCH_REL, "the search tool's description names its resources", m.group(0),
               f"{m.group(1)}{call}{json.dumps(m.group(2))}, codeOrchEndpoints)),\n", call,
               scope="RegisterCodeOrchestrationTools")
    p.add_tests_from(SEARCH_DESC_TEST)
    p.pin(hid, CODE_ORCH_REL, call)
    p.pin(hid, SEARCH_DESC_HELPER, "func codeOrchSearchResources(apiName string, endpoints []codeOrchEndpoint) string {")
    p.pin(hid, SEARCH_DESC_TEST, "func TestSearchToolFoundByResourceWords(t *testing.T) {")
    return {}


# The press marks some write tools destructiveHint=false (POST creates, orders,
# local learning-store writes), and a host that gates on annotations may run
# those unasked. The recipe writes markWriteToolsDestructive, which lists every
# tool not declared readOnlyHint=true as readOnlyHint=false and
# destructiveHint=true, and calls it once at the end of RegisterTools: before
# the read-only switch's drop when that is the last statement (the drop must
# stay last, see mcp-read-only-switch's adopt), otherwise as the last statement.
WTD_REL = "cli/internal/mcp/tools.go"
WTD_HELPER = "cli/internal/mcp/write_tools_destructive.go"
WTD_TEST = "cli/internal/mcp/write_tools_destructive_test.go"
WTD_CALL = "markWriteToolsDestructive(s)"
WTD_DROP = "\tif cliutil.IsMCPReadOnlyEnv() {\n\t\tdropNonReadOnlyTools(s)\n\t}\n}\n"


def r_write_tools_destructive(p: Plan, hid: str, entry: dict) -> dict:
    site = "mcp-write-tools-destructive"
    s = p.read(WTD_REL)
    if s is None:
        p.hand(site, f"{WTD_REL}: missing, so the write tools cannot be marked destructive")
        return {}
    spans = func_spans(s, "RegisterTools")
    if len(spans) != 1:
        p.hand(site, f"{WTD_REL}: RegisterTools is not one top-level function ({len(spans)} found)")
        return {}
    if not p.module:
        p.hand(site, "cli/go.mod: no module path, so the regression test cannot import cliutil")
        return {}
    if not write_template(p, site, WTD_HELPER, render("write_tools_destructive.go.tmpl"),
                          "write_tools_destructive.go.tmpl", "write tools are listed destructive") \
            or not write_template(p, site, WTD_TEST, render("write_tools_destructive_test.go.tmpl", MODULE=p.module),
                                  "write_tools_destructive_test.go.tmpl", "the write tool annotation test"):
        return {}
    if not p.present(WTD_REL, WTD_CALL, "RegisterTools"):
        a, b = spans[0]
        # The drop and the comment lines right above it stay together, after the call.
        last = re.search(r"\n((?:\t//[^\n]*\n)*)" + re.escape(WTD_DROP) + r"\Z", s[a:b])
        before = last.group(1) + WTD_DROP if last else "\n}\n"
        after = f"\t// {tag(hid)}.\n\t{WTD_CALL}\n" + before if last else f"\n\t// {tag(hid)}.\n\t{WTD_CALL}\n}}\n"
        p.edit(site, WTD_REL, "RegisterTools marks every write tool destructive", before, after, WTD_CALL,
               scope="RegisterTools")
    p.add_tests_from(WTD_TEST)
    p.pin(hid, WTD_REL, WTD_CALL)
    p.pin(hid, WTD_HELPER, "func markWriteToolsDestructive(s *server.MCPServer) {")
    p.pin(hid, WTD_TEST, "func TestWriteToolsAskBeforeRunning(t *testing.T) {")
    return {}


# A run profile sets root flags (--ca-cert, --tls-server-name, --deliver, ...),
# and the generated profile store reads profiles.json with no permission check,
# so a store other local users can change was applied. The recipe reads it
# through ReadOpenedConfig or ReadConfigTrust (the verdict and the bytes share one open
# file, as config.go does) and refuses a store that fails it. It knows the
# ReadFileWithLegacyFallback shape press 4.27 to 4.35 generates and refuses any
# other; every check runs before the first write.
LPS_REL = "cli/internal/cli/profile.go"
LPS_TEST = "cli/internal/cli/loose_profile_store_test.go"
LPS_SCOPE = "loadProfileStore"
LPS_READ = "\tdata, sourcePath, err := cliutil.ReadFileWithLegacyFallback(p, legacy)\n"
LPS_OPEN = "opened, err := cliutil.ReadOpenedConfig(p)"
LPS_OPENED = ("\t// {tag}: the permission\n"
              "\t// verdict and the bytes come from one open file.\n"
              "\t" + LPS_OPEN + "\n"
              "\tsourcePath := p\n"
              "\tif os.IsNotExist(err) && legacy != \"\" {\n"
              "\t\topened, err = cliutil.ReadOpenedConfig(legacy)\n"
              "\t\tsourcePath = legacy\n"
              "\t}\n"
              "\tdata := opened.Data\n")
LPS_DECL = "\tvar s profileStore\n"
LPS_GUARD = "if opened.PermErr != nil {"
LPS_REFUSE = ("\t// {tag}: a run profile sets root\n"
              "\t// flags such as --ca-cert, --tls-server-name and --deliver, so a store other\n"
              "\t// users can change is not applied.\n"
              "\t" + LPS_GUARD + "\n"
              "\t\treturn nil, fmt.Errorf(\"refusing profiles, other users can change them: %w\", opened.PermErr)\n"
              "\t}\n" + LPS_DECL)


LPS_TRUST_OPEN = "data, trusted, err := cliutil.ReadConfigTrust(p)"
LPS_TRUST_LEGACY = "data, trusted, err = cliutil.ReadConfigTrust(legacy)"
LPS_TRUST_GUARD = "if err == nil && !trusted {"
LPS_TRUST_OPENED = ("\t// {tag}: use the same handle for the trust check and the read.\n"
                    "\t" + LPS_TRUST_OPEN + "\n"
                    "\tsourcePath := p\n"
                    "\tif os.IsNotExist(err) && legacy != \"\" {\n"
                    "\t\t" + LPS_TRUST_LEGACY + "\n"
                    "\t\tsourcePath = legacy\n"
                    "\t}\n")
LPS_TRUST_REFUSE = ("\t" + LPS_TRUST_GUARD + "\n"
                    "\t\treturn nil, fmt.Errorf(\"refusing profiles from an untrusted file\")\n"
                    "\t}\n")


def r_loose_profile_store(p: Plan, hid: str, entry: dict) -> dict:
    """Both edits are built in memory, checked against executable code, and
    written together, so a refused connector gets nothing. An applied store is
    accepted only in the exact shape this recipe writes."""
    site = "loose-profile-store"
    s = p.read(LPS_REL)
    if s is None:
        p.hand(site, f"{LPS_REL}: missing, so the profile store cannot be judged")
        return {}
    spans = func_spans(s, LPS_SCOPE)
    if len(spans) != 1:
        p.hand(site, f"{LPS_REL}: {LPS_SCOPE} is not one top-level function ({len(spans)} found)")
        return {}
    a, b = spans[0]
    body = s[a:b]
    code = code_only(LPS_REL, body)

    # Prefer the newer API after a reprint. The older one must exist on
    # both platforms, even when the reprint runs on just one of them.
    def declares(name: str, signature: str) -> bool:
        rel = "cli/internal/cliutil/" + name
        source = p.read(rel) or ""
        return signature in source and signature in code_only(rel, source).splitlines()

    obsolete = {}
    if any(declares(f.name, "func ReadOpenedConfig(path string) (OpenedConfig, error) {")
           for f in sorted((p.cli / "internal" / "cliutil").glob("*.go")) if not f.name.endswith("_test.go")):
        reader, ident, uses = "ReadOpenedConfig", "opened", 5
        first, guard = LPS_OPEN, LPS_GUARD
        opened_block, refuse_block = LPS_OPENED, LPS_REFUSE
        obsolete = dict.fromkeys((LPS_TRUST_OPEN, LPS_TRUST_LEGACY, LPS_TRUST_GUARD),
                                 "ReadOpenedConfig now supplies the verdict")
    elif all(declares(f"filelock_{platform}.go", "func ReadConfigTrust(path string) ([]byte, bool, error) {")
             for platform in ("unix", "windows")):
        reader, ident, uses = "ReadConfigTrust", "trusted", 3
        first, guard = LPS_TRUST_OPEN, LPS_TRUST_GUARD
        # Refuse before any credential registration sees the bytes. Keep
        # the generated error handling for absent or unreadable stores.
        opened_block, refuse_block = LPS_TRUST_OPENED + LPS_TRUST_REFUSE, LPS_DECL
    else:
        p.hand(site, "cli/internal/cliutil: no ReadOpenedConfig or cross-platform ReadConfigTrust")
        return {}
    opened_block = opened_block.replace("{tag}", tag(hid))
    refuse_block = refuse_block.replace("{tag}", tag(hid))
    reads = code.count("ReadFileWithLegacyFallback(") + code.count("os.ReadFile(")
    checked = code.count("ReadOpenedConfig(") + code.count("ReadConfigTrust(")
    if checked or guard in code:
        applied = (body.count(opened_block) == 1 and body.count(refuse_block) == 1 and reads == 0
                   and checked == code.count(reader + "(") == 2 and len(re.findall(rf"\b{ident}\b", code)) == uses
                   and code.count(first) == code.count(guard) == 1 and body.index(opened_block) < body.index(refuse_block))
        if not applied:
            p.hand(site, f"{LPS_REL}: {LPS_SCOPE} reads through {reader} in a shape this recipe did not "
                         f"write, so it cannot tell the refusal judges the bytes parsed; check it by hand")
            return {}
        new_body = body
    else:
        if reads != 1 or code.count(LPS_READ) != 1 or code.count(LPS_DECL) != 1 or re.search(rf"\b{ident}\b", code) \
                or body.count(LPS_READ) != 1 or body.count(LPS_DECL) != 1:
            p.hand(site, f"{LPS_REL}: {LPS_SCOPE} does not read the store once with ReadFileWithLegacyFallback "
                         f"and declare one profileStore, the shape this recipe knows; refuse a loose store by hand")
            return {}
        new_body = body.replace(LPS_READ, opened_block, 1).replace(LPS_DECL, refuse_block, 1)
        new_code = code_only(LPS_REL, new_body)
        if new_code.count(first) != 1 or new_code.count(guard) != 1 or new_code.index(first) > new_code.index(guard):
            p.hand(site, f"{LPS_REL}: {LPS_SCOPE}: an anchor sits in a comment, so the edit would not wire it")
            return {}
    if not p.module:
        p.hand(site, "cli/go.mod: no module path, so the regression test cannot import cliutil")
        return {}
    want = render("loose_profile_store_test.go.tmpl", MODULE=p.module)
    # Newer prints resolve the profile path without creating its parent on reads.
    # The test owns the temporary directory in that case.
    for start, end in func_spans(s, "profileStorePath"):
        if "os.MkdirAll(" not in code_only(LPS_REL, s[start:end]):
            want = want.replace("\tbody :=", "\tif err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {\n"
                                "\t\tt.Fatal(err)\n\t}\n\tbody :=", 1)
    cur = p.read(LPS_TEST)
    if cur is not None and cur != want:
        p.hand(site, f"{LPS_TEST}: differs from tools/maintainer/handfix_replay/loose_profile_store_test.go.tmpl; "
                     f"merge the difference into the template or wire the fix by hand")
        return {}
    clash = [f"cli/internal/cli/{f.name}" for f in sorted((p.cli / "internal" / "cli").glob("*.go"))
             if f"cli/internal/cli/{f.name}" != LPS_TEST
             and re.search(r"\bTestLooseRunProfileStoreIsRefused\b",
                           code_only(f"cli/internal/cli/{f.name}", p.read(f"cli/internal/cli/{f.name}") or ""))]
    if clash:
        p.hand(site, f"cli/internal/cli: {', '.join(clash)} already names TestLooseRunProfileStoreIsRefused")
        return {}
    if cur is None:
        p.write(LPS_TEST, want, "the loose profile store test")
    if new_body != body:
        p.write(LPS_REL, s[:a] + new_body + s[b:],
                f"the profile store is read through {reader} and a loose one is refused")
    p.add_tests_from(LPS_TEST)
    p.pin(hid, LPS_REL, first)
    if reader == "ReadConfigTrust":
        p.pin(hid, LPS_REL, LPS_TRUST_LEGACY)
    p.pin(hid, LPS_REL, guard)
    p.pin(hid, LPS_TEST, "func TestLooseRunProfileStoreIsRefused(t *testing.T) {")
    return obsolete


def apply_source_patch(p: Plan, hid: str, rel: str, name: str, **subs: str) -> bool:
    """Apply a reviewed, single-file generated-code delta to the planned file.
    Work on a copy so a context mismatch leaves every downstream edit intact."""
    source = p.read(rel)
    if source is None:
        p.hand(hid, f"{rel}: missing")
        return False
    patch = render(name + ".patch", **{"{{" + key + "}}": value for key, value in subs.items()})
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory) / "source"
        path.write_text(source, encoding="utf-8")
        cmd = ["git", "apply", "--no-index", "--recount"]
        if subprocess.run(cmd + ["--reverse", "--check", "-"], cwd=directory,
                          input=patch, text=True, capture_output=True).returncode == 0:
            return True
        result = subprocess.run(cmd + ["-"], cwd=directory, input=patch, text=True, capture_output=True)
        if result.returncode:
            p.hand(hid, f"{rel}: {name} patch does not match this print; reconcile with its local edits")
            return False
        p.write(rel, path.read_text(encoding="utf-8"), name)
    return True


def r_unpaged_mcp(p: Plan, hid: str, entry: dict) -> dict:
    bound = "cli/internal/mcp/bound/bound.go"
    rel = "cli/internal/mcp/code_orch.go"
    filtered = "original = cliutil.WithholdSecretFieldsText(original)" in (p.read(bound) or "")
    if not apply_source_patch(p, hid, bound, "unpaged-bound",
                              NEXT_PREVIEW_LINE=("\t// Hand-fix (handfixes.json secret-family-never-persisted): this preview is cut raw too."
                                                 if filtered else "\tlimit := maxPreviewBytes"),
                              FILTER_ITEM="raw = []byte(cliutil.WithholdSecretFieldsText(string(raw)))\n+\t" if filtered else ""):
        return {}
    # The request-contract variant copies caller arguments before validating them.
    text = p.read(rel) or ""
    if "params[key] = value" in text:
        anchor = "\t\tparams[key] = value\n\t}\n"
    else:
        anchor = "\tif params == nil {\n\t\tparams = map[string]any{}\n\t}\n"
    strip = """
	localCursor := ""
	rawCursor := params[bound.LocalPageCursorParam]
	delete(params, bound.LocalPageCursorParam)
	unpagedRead := method == "GET" && !ep.Mutating && !ep.NeedsConfirm && ep.Page.CursorParam == "" && ep.Page.NextCursorPath == ""
	if unpagedRead && rawCursor != nil {
		localCursor = strings.TrimSpace(formatMCPParamValue(rawCursor))
		if err := bound.LocalPageCursor(localCursor); err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
	}
"""
    p.edit(hid, rel, "consume local cursor before request routing", anchor, anchor + strip,
           "delete(params, bound.LocalPageCursorParam)", scope="codeOrchInvoke")
    tail = "\t} else {\n\t\ttext = bound.EndpointResponse(method, data)"
    branch = ("\t} else if unpagedRead && !gated {\n"
              "\t\ttext = bound.EndpointLocalPageResponse(method, data, localCursor)\n" + tail)
    p.edit(hid, rel, "page only refetchable GETs", tail, branch,
           "text = bound.EndpointLocalPageResponse(method, data, localCursor)", scope="codeOrchInvoke")
    test = "unpaged_read_test.go.tmpl"
    write_template(p, hid, "cli/internal/mcp/bound/unpaged_read_test.go", render(test), test,
                   "local cursor regression")
    return {}


LEGACY_PROFILE_ID = "legacy-loose-profile-store-refused"
MODERN_PROFILE_ID = "loose-profile-store-refused"
LEGACY_PROFILE_DIR = "cli/internal/profiletrust"
LEGACY_PROFILE_TEST = "cli/internal/cli/legacy_profile_store_test.go"
LEGACY_PROFILE_FILES = {
    "store.go": "return readStore(legacy)",
    "store_unix.go": "int64(st.Uid) != int64(os.Geteuid())",
    "store_windows.go": "windows.GetSecurityInfo(windows.Handle(f.Fd())",
    "creds_perms_eval.go": "func evalCredsSecurityResolved(",
    "windows_account.go": "func currentUserSID(",
    "store_darwin_test.go": "func TestLegacyProfileDescriptorACL(",
    "creds_perms_eval_test.go": "func TestLegacyProfileStoreWindowsSecurity(",
    "store_windows_test.go": "func TestLegacyProfileStoreWindowsDACL(",
}

# Backport the complete press ACL reader and its tests. A modern reprint
# owns these four files, so only the legacy adapter is retired on migration.
PROFILE_ACL_FILES = {
    "darwin_acl.go": "func evalDarwinFileSec(",
    "darwin_acl_darwin.go": "unix.SYS_FGETATTRLIST",
    "darwin_acl_test.go": "func TestDarwinACL(",
    "darwin_acl_live_test.go": "func TestDarwinACLLive(",
}
LEGACY_ACL_ADAPTER = {
    "opened_profile_acl.go": "return rejectDarwinForeignFile(f, path,",
    "opened_profile_acl_darwin_test.go": "func TestLegacyProfileACLFailure(",
}

LEGACY_PROFILE_FALLBACK_TEST = """legacy, err := legacyProfileStorePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	write(legacy)
	check(true, false)
	checkACL(legacy)
	write(current)
	if err := os.Chmod(current, 0o666); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(legacy, 0o666); err != nil {
		t.Fatal(err)
	}
	check(false, true)"""


def r_datagate_module(p: Plan, hid: str, entry: dict) -> dict:
    """Use the fleet module name for internal imports, including credkit on adoption.
    The public program, cmd directory, user agents and discovery hints stay datagate-cli.
    """
    old, new = "datagate-cli", "datagate-pp-cli"
    if p.slug != "datagate" or p.module not in (old, new):
        p.hand(hid, "unexpected DataGate module, reconcile its imports before replay")
        return {}
    # Restrict the rewrite to the press's leading import group. Never rename
    # command strings, including strings that look like internal package paths.
    changes = {}
    for path in sorted(p.cli.rglob("*.go")):
        rel = path.relative_to(p.skill).as_posix()
        text = p.read(rel)
        if text is None:
            return {}
        if '"datagate-cli/internal/' not in text:
            continue
        block = re.search(r"(?ms)^package \w+\n(?:[ \t]*(?://[^\n]*)?\n)*import \(\n(?P<body>.*?)^\)", text)
        if not block:
            p.hand(hid, f"{rel}: unexpected import layout")
            return {}
        a, b = block.span("body")
        imports = re.sub(r'(?m)^(\s*(?:\w+ )?")datagate-cli/internal/', r'\1datagate-pp-cli/internal/', text[a:b])
        if '"datagate-cli/internal/' in imports:
            p.hand(hid, f"{rel}: unexpected DataGate import")
            return {}
        if imports != text[a:b]:
            changes[rel] = text[:a] + imports + text[b:]
    if p.module == old:
        p.write("cli/go.mod", re.sub(r"(?m)^module datagate-cli$", "module " + new, p.read("cli/go.mod") or ""),
                "use the fleet's internal Go module name")
        p.module = new
    p.pin(hid, "cli/go.mod", "module " + new)
    for rel, text in changes.items():
        p.write(rel, text, "use the DataGate fleet module for internal imports")
        # Handwritten test and adapter files are owned by their respective recipes.
        if GENERATED in text[:600]:
            p.pin(hid, rel, '"datagate-pp-cli/internal/')
    return {}


def legacy_profile_layout(p: Plan, fallback: bool) -> dict[str, tuple[str, str]]:
    files = {
        f"{LEGACY_PROFILE_DIR}/{name}": (render(f"legacy_profile_{name}.tmpl", MODULE_PATH=p.module), marker)
        for name, marker in LEGACY_PROFILE_FILES.items()
    }
    for name, marker in (PROFILE_ACL_FILES | LEGACY_ACL_ADAPTER).items():
        source = render(f"legacy_profile_{name}.tmpl")
        if name == "darwin_acl_darwin.go" and p.exists("cli/internal/credkit/exec.go"):
            from vendor_credkit import darwin_acl_kit_routed
            source = darwin_acl_kit_routed(source, p.module)
            if source is None:
                return {}
        files[f"cli/internal/cliutil/{name}"] = source, marker
    env = re.search(r'^const envPrefix = "(\w+)"', p.read("cli/internal/cliutil/paths.go") or "", re.M)
    if fallback and not env:
        return {}
    test = render("legacy_profile_load_test.go.tmpl",
                  CONFIG_ENV=f't.Setenv("{env[1]}_CONFIG_DIR", t.TempDir())' if fallback else "",
                  FALLBACK_TEST=LEGACY_PROFILE_FALLBACK_TEST if fallback else "")
    if fallback:
        test = test.replace('\t"os/exec"\n', '\t"os/exec"\n\t"path/filepath"\n')
    else:
        test = test.replace("\n\t\n", "\n")
    files[LEGACY_PROFILE_TEST] = test, "func TestLegacyProfileStoreTrust("
    return files


def legacy_profile_shape(fallback: bool) -> tuple[str, str, str]:
    kind = "fallback" if fallback else "single"
    baseline = render(f"legacy_profile_load_{kind}.txt").rstrip()
    marker = 'profiletrust.Read(p, legacy)' if fallback else 'profiletrust.Read(p, "")'
    patched = baseline.replace(LPS_READ.rstrip() if fallback else "data, err := os.ReadFile(p)",
                               f"data, err := {marker}")
    patched = patched.replace("os.IsNotExist(err) || sourcePath == legacy", "os.IsNotExist(err)")
    return baseline, patched, marker


def r_legacy_profile_store(p: Plan, hid: str, entry: dict) -> dict:
    site = "legacy-profile-store"
    code = p.read(LPS_REL) or ""
    spans = func_spans(code, LPS_SCOPE)
    if len(spans) != 1 or not p.module:
        p.hand(site, "cannot identify the profile loader and module")
        return {}
    a, b = spans[0]
    body = code[a:b].rstrip()
    fallback = "legacyProfileStorePath()" in body
    baseline, patched, marker = legacy_profile_shape(fallback)
    import_line = f'\t"{p.module}/internal/profiletrust"\n'
    anchor = '\t"github.com/spf13/cobra"\n'
    if body == baseline and code.count(anchor) == 1 and import_line not in code:
        code = (code[:a] + patched + code[a + len(body):]).replace(anchor, import_line + anchor, 1)
    elif body != patched or code.count(import_line) != 1:
        p.hand(site, "profile loader differs from the supported legacy shapes")
        return {}
    files = legacy_profile_layout(p, fallback)
    if not files or not re.search(r"^\s*(?:require )?golang\.org/x/sys v", p.read("cli/go.mod") or "", re.M):
        p.hand(site, "cannot render the isolated profile reader with the existing module dependencies and paths")
        return {}
    for rel, (want, _) in files.items():
        if not p.safe(rel) or p.read(rel) not in (None, want):
            p.hand(site, f"{rel}: differs from the legacy profile reader template")
            return {}
    p.write(LPS_REL, code, "judge the legacy profile store before reading it")
    p.pin(hid, LPS_REL, marker)
    p.pin(hid, f"{LEGACY_PROFILE_DIR}/store_unix.go", "return cliutil.CheckOpenedProfileACL(f, path)")
    for rel, (want, pin) in files.items():
        p.write(rel, want, "legacy profile store trust check and proof")
        p.pin(hid, rel, pin)
        p.add_tests_from(rel)
    return {}


def migrate_legacy_profile_store(p: Plan, entries: list[dict]) -> list[dict]:
    """A reprint with the new API uses the modern recipe and drops the backport."""
    if not any(e.get("id") == LEGACY_PROFILE_ID for e in entries):
        return entries
    if not any(p.present(f"cli/internal/cliutil/{f.name}",
                         "func ReadOpenedConfig(path string) (OpenedConfig, error) {")
               for f in sorted((p.cli / "internal/cliutil").glob("*.go"))):
        return entries

    site = "legacy-profile-store"
    # Verify carried files before removing them. A reprint may already have
    # dropped them, and may have introduced credkit where it used to be absent.
    stale = []
    for rel in [*(f"{LEGACY_PROFILE_DIR}/{name}" for name in LEGACY_PROFILE_FILES),
                *(f"cli/internal/cliutil/{name}" for name in LEGACY_ACL_ADAPTER), LEGACY_PROFILE_TEST]:
        if not p.safe(rel):
            return entries
        if p.read(rel) is None:
            continue
        original = p.at_base(rel)
        if original is None or p.read(rel) != original:
            p.hand(site, f"{rel}: carried file differs from the base; reconcile before migration")
            return entries
        stale.append(rel)

    code = p.read(LPS_REL) or ""
    if "profiletrust.Read(" in code:
        p.hand(site, "restore the reprinted profile loader before migrating the legacy reader")
        return entries

    errors_before = len(p.needs_hand)
    r_loose_profile_store(p, MODERN_PROFILE_ID, {})
    if len(p.needs_hand) != errors_before:
        return entries
    for rel in stale:
        p.delete(rel, "reprint provides ReadOpenedConfig")
    p.notes.append(f"migrated [{LEGACY_PROFILE_ID}] to [{MODERN_PROFILE_ID}]")
    modern = next((e for e in entries if e.get("id") == MODERN_PROFILE_ID), None)
    if modern is None:
        modern = dict(next(e for e in entries if e.get("id") == LEGACY_PROFILE_ID),
                      id=MODERN_PROFILE_ID,
                      summary="Use ReadOpenedConfig to refuse an untrusted profile store.",
                      why="The reprinted CLI supplies the same-handle config reader used to validate the profile store.")
    modern = dict(modern, asserts=p.pins[MODERN_PROFILE_ID])
    return [e for e in entries if e.get("id") not in (LEGACY_PROFILE_ID, MODERN_PROFILE_ID)] + [modern]


def replay_metadata_dispatch(p: Plan, hid: str, rel: str) -> None:
    scope = "codeOrchInvoke"
    src = func_text(p.read(rel) or "", scope)
    if "readPageEligible :=" not in src:
        start = 'if method == "GET" && ep.Page.CursorParam != "" {'
        setup = ('readPageEligible := !executeTool && !ep.Mutating && !ep.NeedsConfirm && '
                 '(method == "GET" || method == "POST")\n\tif readPageEligible && ep.Page.CursorParam != "" {')
        p.edit(hid, rel, "decode continuations only for declared read requests", start, setup,
               "if readPageEligible && ep.Page.CursorParam", scope=scope)
        if 'method == "GET" && ep.Page.PaginationType == "page"' in src:
            p.edit(hid, rel, "retain the native replay page size for reads",
                   'method == "GET" && ep.Page.PaginationType == "page"', 'readPageEligible && ep.Page.PaginationType == "page"',
                   'readPageEligible && ep.Page.PaginationType == "page"', scope=scope)
    src = func_text(p.read(rel) or "", scope)
    if "return mcplib.NewToolResultText(bound.EndpointPageWithMetadata(" not in src:
        old = 'if method == "GET" && (ep.Page.CursorParam != "" || ep.Page.NextCursorPath != "") {'
        new = ('var metadata any\n\tif platformSession != nil {\n\t\tmetadata = platformSession.OutputMetadata()\n\t}\n\t'
               'if readPageEligible && !gated && (ep.Page.CursorParam != "" || ep.Page.NextCursorPath != "" || ep.Page.ExternalContinuation) {')
        p.edit(hid, rel, "fit metadata only after resolved read authorization", old, new,
               "if readPageEligible && !gated", scope=scope)
        # Preserve the whole native options literal, including the total calculation.
        call = re.search(r'text = bound\.EndpointPageResponse\(method, data, (bound\.PageOptions\{[^{}]*}|'
                         r'withSinglePageTotal\(bound\.PageOptions\{[^{}]*}, data, ep.Page, query, path\))\)', src)
        if not call or "RequestCursor:" not in call[1]:
            p.hand(hid, "reconcile the dispatcher's native options for a paged read")
            return
        options = call[1]
        if "HasMoreField:" not in options:
            options = options.replace("RequestCursor:", "HasMoreField: ep.Page.HasMoreField,\n\t\t\tRequestCursor:")
        options = options.replace("RequestCursor:", "ReadOnly: true,\n\t\t\tExternalContinuation: ep.Page.ExternalContinuation,\n\t\t\tRequestCursor:")
        options = options.replace("data, ep.Page, query, path)", "data, ep.Page, mcpPagingParams(query, params, ep.Page, requestCursor), path)")
        result = "return mcplib.NewToolResultText(bound.EndpointPageWithMetadata(method, data, opts, metadata)), nil"
        p.edit(hid, rel, "fit paged read output with the incoming offset and vendor cursor", call[0],
               "opts := " + options + "\n\t\t" + result, result, scope=scope)
    # Some installed connectors already carry a previous version of the local correction.
    previous = ("var metadata any\n\t\tif platformSession != nil {\n\t\t\tmetadata = platformSession.OutputMetadata()\n\t\t}\n\t\t"
                "return mcplib.NewToolResultText(bound.LocalReadPage(data,")
    src = func_text(p.read(rel) or "", scope)
    if previous in src:
        p.write(rel, p.read(rel).replace(previous, "return mcplib.NewToolResultText(bound.LocalReadPage(data,", 1),
                "reuse the invocation's output metadata")
    elif "bound.LocalReadPage(" not in src:
        local = re.search(r'text = bound\.EndpointLocalPageResponse\(method, data, (\w+)\)', src)
        if not local:
            p.hand(hid, "reconcile the connector's request-bound local cursor")
            return
        result = "return mcplib.NewToolResultText(bound.LocalReadPage(data, " + local[1] + ", metadata)), nil"
        p.edit(hid, rel, "fit the local read with its original offset", local[0], result, result, scope=scope)
    # All auth and confirmation checks run before this ordinary JSON POST
    # branch. Keep the same client transport and the original write path.
    post = 'body := writeBody()\n\t\tif len(hdrs) > 0 {'
    limit = "ep.Page.LimitParam" if "LimitParam " in (p.read("cli/internal/mcp/tools.go") or "") else '""'
    patched = ('body := writeBody()\n\t\tif readPageEligible && !gated && ep.Page.CursorParam != "" {\n'
               '\t\t\tpagePath, pageQuery := codeOrchPostPageQuery(path, ep, ' + limit + ')\n'
               '\t\t\tdata, _, err = c.PostWithParamsAndHeaders(ctx, pagePath, pageQuery, body, hdrs)\n\t\t\tbreak\n\t\t}\n\t\tif len(hdrs) > 0 {')
    post_start = src.find('\n\tcase "POST":')
    post_end = src.find('\n\tcase ', post_start + 1)
    post_case = src[post_start:post_end]
    if "codeOrchPostPageQuery(" not in post_case:
        if post_case.count(post) != 1:
            p.hand(hid, "reconcile the read-only JSON POST client call")
            return
        # Match the POST case so equally shaped PUT or PATCH handlers stay intact.
        p.edit(hid, rel, "keep read POST budget identity independent of paging controls",
               post_case, post_case.replace(post, patched), "codeOrchPostPageQuery(path, ep,", scope=scope)
    for name in ("post_page_query.go", "post_page_query_test.go"):
        template = name + ".tmpl"
        content = render(template)
        if "QueryArray " not in (p.read(rel) or ""):
            content = content.replace("binding.QueryArray || ", "")
        write_template(p, hid, "cli/internal/mcp/" + name, content, template, "read POST paging query")
    old = 'out["cursor_param"] = ep.Page.CursorParam\n\t}'
    p.edit(hid, rel, "expose the local cursor in endpoint discovery", old,
           old + ' else if ep.Method == "GET" && !ep.Mutating && !ep.NeedsConfirm && ep.Page.NextCursorPath == "" {\n'
           '\t\tout["cursor_param"] = bound.LocalPageCursorParam\n\t}', 'out["cursor_param"] = bound.LocalPageCursorParam',
           scope="codeOrchEndpointMetadata")


def check_metadata_topology(p: Plan, hid: str, entry: dict) -> bool:
    why = chf.metadata_page_topology(p.skill, p.read, entry.get("asserts", []))
    if why:
        p.hand(hid, why)
    return not why


def r_metadata_page(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/mcp/code_orch.go"
    tools = "cli/internal/mcp/tools.go"
    tool_source = p.read(tools) or ""
    body = func_text(tool_source, "mcpToolPageResultTextWithPlatform")
    if not check_metadata_topology(p, hid, entry):
        return {}
    dispatcher = p.read(rel)
    if dispatcher is not None:
        problems = len(p.needs_hand)
        replay_metadata_dispatch(p, hid, rel)
        if len(p.needs_hand) != problems:
            return {}
    if "bound.EndpointPageWithMetadata(" not in body:
        # Keep the native options expression, including withSinglePageTotal in newer prints.
        m = re.search(r'result := bound.EndpointPageResponse\(method, data, (.*?)\)\n\tif platformSession != nil \{\n\t\tresult = bound.WithMetadata\(result, platformSession.OutputMetadata\(\)\)\n\t}', body, re.S)
        if not m:
            p.hand(hid, "reconcile the typed page options and metadata call")
            return {}
        new = ("opts := " + m[1] + "\n\tvar metadata any\n\tif platformSession != nil {\n\t\tmetadata = platformSession.OutputMetadata()\n"
               "\t}\n\tresult := bound.EndpointPageWithMetadata(method, data, opts, metadata)")
        p.edit(hid, tools, "fit the typed read against its incoming cursor", m[0], new,
               "bound.EndpointPageWithMetadata(method, data, opts, metadata)", scope="mcpToolPageResultTextWithPlatform")
    native = p.read("cli/internal/mcp/bound/bound.go") or ""
    fit = func_text(native, "fitJSONPageItems")
    modern = "pageSize int, build func(" in fit
    if not modern and "nextUpstream string, build func(" not in fit:
        p.hand(hid, "reconcile the native page fitter signature")
        return {}
    template = "metadata_page.go.tmpl"
    helper = render(template)
    if dispatcher is None and not re.search(r"^\s*localPageListNote\s*=", native, re.M):
        # Earlier endpoint mirrors have no generic _read or its params._pp_cursor hint.
        helper = helper.replace('page["note"] = localPageListNote',
                                'page["note"] = "Pass next_cursor back to the same read to continue."')
    if modern:
        helper = helper.replace("// PP_TOTAL_NEXT", 'if nextUpstream == "" {\n\t\t\tnextUpstream = opts.TotalNextCursor\n\t\t}')
        helper = helper.replace("// PP_PAGE_SIZE", 'pageSize := opts.ReplayPageSize\n\tif pageSize <= 0 {\n\t\tpageSize = state.PageSize\n\t}')
        helper = helper.replace("currentUpstream, nextUpstream)", "currentUpstream, nextUpstream, pageSize)")
        helper = helper.replace("currentUpstream, nextUpstream, build)", "currentUpstream, nextUpstream, pageSize, build)")
    else:
        helper = re.sub(r'(?m)^[ \t]*// PP_(TOTAL_NEXT|PAGE_SIZE)\n', "", helper)
    if p.slug == "cisco-meraki":
        if not dispatcher or "cli.AnnotateMerakiNextPage(text, linkNext(), codeOrchTakesPerPage(ep))" not in dispatcher:
            p.hand(hid, "reconcile the Meraki Link header annotation with the page budget")
            return {}
        branch = 'if readPageEligible && !gated && (ep.Page.CursorParam != "" || ep.Page.NextCursorPath != "" || ep.Page.ExternalContinuation) {'
        p.edit(hid, rel, "budget the existing Link header annotations on every slice", branch,
               "if linkNext != nil {\n\t\tmetadata = merakiPageMetadata(metadata, linkNext(), codeOrchTakesPerPage(ep))\n\t}\n\t" + branch,
               "metadata = merakiPageMetadata(", scope="codeOrchInvoke")
        helper = helper.replace("// LocalReadPage fits", "// AnnotatedMetadata includes connector annotations in each candidate page's budget.\n"
                                "type AnnotatedMetadata struct {\n\tOutput   any\n\tAnnotate func(page map[string]any, total, returned int, localRemaining bool)\n}\n\n// LocalReadPage fits")
        helper = helper.replace("var meta map[string]json.RawMessage", "annotations, _ := metadata.(AnnotatedMetadata)\n"
                                "\tif annotations.Annotate != nil {\n\t\tmetadata = annotations.Output\n\t}\n\tvar meta map[string]json.RawMessage")
        helper = helper.replace("payload = page", "if annotations.Annotate != nil {\n\t\t\t\tannotations.Annotate(page, 0, 0, false)\n\t\t\t}\n\t\t\tpayload = page")
        helper = helper.replace('return wrap(page, limited)',
                                'if annotations.Annotate != nil {\n'
                                '\t\t\tannotations.Annotate(page, len(items), len(subset), localRemaining)\n\t\t}\n'
                                '\t\treturn wrap(page, limited)')
        if not apply_source_patch(p, hid, "cli/internal/mcp/meraki_execute_link_test.go", "meraki-local-availability"):
            return {}
        for name in ("meraki_page_metadata.go", "meraki_page_metadata_test.go"):
            meraki = name + ".tmpl"
            write_template(p, hid, "cli/internal/mcp/" + name, render(meraki), meraki, "preserve Meraki Link pagination")
    write_template(p, hid, "cli/internal/mcp/bound/metadata_page.go", helper, template, "fit complete MCP pages")
    template = "metadata_page_test.go.tmpl"
    write_template(p, hid, "cli/internal/mcp/bound/metadata_page_test.go", render(template), template, "page traversal regression")
    if p.slug == "rewst":
        template = "rewst_metadata_dispatch_test.go.tmpl"
        write_template(p, hid, "cli/internal/mcp/metadata_dispatch_test.go", render(template),
                       template, "full read dispatch regression")
    return {}


def r_operator_path_env(p: Plan, hid: str, entry: dict) -> dict:
    prefix = env_prefix(p)
    if not prefix:
        p.hand(hid, "cannot identify path-valued environment names")
        return {}
    shell = "cli/internal/mcp/cobratree/shellout.go"
    body = func_text(p.read(shell) or "", "anchorOperatorPathValue")
    if 'case "SSL_CERT_DIR":' not in body:
        if not apply_source_patch(p, hid, shell, "operator-path-env-names", PREFIX=prefix):
            return {}
    # Both slash and the native separator delimit path components on Windows.
    p.edit(hid, shell, "compare native path separators without narrowing Unicode",
           "r < 0x80 && os.IsPathSeparator(uint8(r))", "r == '/' || r == filepath.Separator",
           "r == '/' || r == filepath.Separator", scope="leavesWorkDir")
    if p.exists("cli/internal/credkit/declare.go"):
        declaration = next((rel for rel in ("cli/internal/credwire/declarations.go",
                                            "cli/internal/cli/credkit_wiring.go")
                            if "Identifiers: []credkit.Identifier{" in (p.read(rel) or "")), None)
        if not declaration:
            p.hand(hid, "cannot find the connector's credential identifier declarations")
            return {}
        anchor = "Identifiers: []credkit.Identifier{"
        identifier = '{Source: "env:' + prefix + '_MCP_SERVER_CWD", Reason: "server working directory used to resolve operator-supplied paths in the mirror child"},'
        p.edit(hid, declaration, "classify the mirror child's working directory", anchor,
               anchor + "\n\t\t" + identifier, identifier)
    if p.slug == "superops":
        # This connector also holds every unclassified SUPEROPS_* value at startup.
        # The child receives its server directory from anchorOperatorPathEnv.
        holder = "cli/internal/cliutil/superops_credential_holder.go"
        old = '"SUPEROPS_MCP_READ_ONLY": true,'
        p.edit(hid, holder, "identify the server directory in the connector holder", old,
               "MCPServerCWDEnvVar: true, " + old, "MCPServerCWDEnvVar: true,")
    name = "operator_path_value_test.go"
    write_template(p, hid, "cli/internal/mcp/cobratree/" + name, render(name + ".tmpl", **{"{{PREFIX}}": prefix}),
                   name + ".tmpl", "operator path environment regression")
    return {}


def r_purge_action(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/local_data.go"
    before = 'map[string]any{"dry_run": !apply, "targets": targets'
    after = 'map[string]any{"action": "local-data purge", "dry_run": !apply, "targets": targets'
    p.edit(hid, rel, "identify purge in machine output", before, after, after)
    return {}


def r_webhook_redirect(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/deliver.go"
    test = "cli/internal/cli/deliver_download_test.go"
    call = "\tresp, err := httpClient.Do(req)"
    scope = "deliverWebhook"
    if "return sendOffHost(" in (p.read(rel) or ""):
        rel, scope = "cli/internal/cli/comet_guard.go", "sendOffHost"
    body = func_text(p.read(rel) or "", scope)
    transport = re.search(r"Transport:\s*(credkit\.Transport\(nil\)|cliutil\.OutboundGuard\(nil\)),", body)
    if not transport and ("Transport:" in body or p.exists("cli/internal/credkit/declare.go")):
        p.hand(hid, f"{rel}: identify the outbound transport before wrapping this client")
        return {}
    inner = "httpClient.Transport" if transport else "http.DefaultTransport"
    guard = f"httpClient.Transport = webhookRedirectTransport{{{inner}}}"
    p.edit(hid, rel, "redact redirect before the HTTP client parses it", call,
           "\t" + guard + "\n" + call, guard, scope=scope)
    name = "webhook_redirect.go.tmpl"
    write_template(p, hid, "cli/internal/cli/webhook_redirect.go", render(name), name, "redirect origin display")
    before = '!strings.Contains(msg, loc) || !strings.Contains(msg, "307")'
    after = 'strings.Contains(msg, "/taken") || !strings.Contains(msg, "http://example.invalid") || !strings.Contains(msg, "307")'
    p.edit(hid, test, "check that only the origin is displayed", before, after, after,
           scope="TestDeliverWebhookRejectsUnvalidatedLocation")
    if p.slug == "apple-business":
        apply_source_patch(p, hid, "cli/internal/cli/credkit_seam_test.go", "webhook-apple-test-transport")
    return {}


def r_short_search(p: Plan, hid: str, entry: dict) -> dict:
    if apply_source_patch(p, hid, "cli/internal/store/store.go", "short-search"):
        name = "short_search_test.go.tmpl"
        write_template(p, hid, "cli/internal/store/short_search_test.go", render(name), name, "short search regression")
    return {}


def r_read_only_learn(p: Plan, hid: str, entry: dict) -> dict:
    prefix = "cli/internal/cli/"
    resolver = func_text(p.read(prefix + "teach.go") or "", "learnDBPath")
    database = re.search(r'return defaultDBPath\("([^"\n]+)"\)', resolver)
    if not database:
        p.hand(hid, "cannot identify this print's learning store path")
        return {}
    # Tenant-scoped resolvers can fail. Keep each resolver call and its error
    # check before the read-only open, including on a missing database.
    scoped = '(string, error)' in resolver.split("{", 1)[0]
    for stem in ("teach", "teach_playbook", "learnings_candidates", "learnings_stats", "learnings_stats_test"):
        apply_source_patch(p, hid, prefix + stem + ".go", "read-only-" + stem,
                           DBNAME=database[1], MODULE=p.module, ERROR_RESULT=", nil" if scoped else "",
                           PREV_LINE="\t\t\t}" if scoped else "", RESOLVED="resolved" if scoped else "learnDBPath(dbPath)",
                           PATH="path" if scoped else "learnDBPath(dbPath)")
    if p.slug == "superops":
        for package in ("cli", "mcp"):
            apply_source_patch(p, hid, f"cli/internal/{package}/superops_tenant_identity_test.go",
                               "read-only-superops-" + package)
    return {}


def r_test_rate(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/root.go"
    root = p.read(rel) or ""
    binding = 'Float64Var(&flags.rateLimit, "rate-limit", '
    m = re.search(re.escape(binding) + r'(client\.RateLimitAuto|[0-9]+(?:\.[0-9]+)?|defaultRateLimit),', root)
    if not m:
        p.hand(hid, f"{rel}: cannot read the production rate-limit default")
        return {}
    if m[1] != "defaultRateLimit":
        anchor = "// RootCmd returns the Cobra command tree"
        p.edit(hid, rel, "retain the configured rate limit outside tests", anchor,
               "var defaultRateLimit float64 = " + m[1] + "\n\n" + anchor, "var defaultRateLimit float64 =")
        p.edit(hid, rel, "bind the testable rate default", binding + m[1] + ",",
               binding + "defaultRateLimit,", binding + "defaultRateLimit,")
    main = "func TestMain(m *testing.M) {"
    p.edit(hid, "cli/internal/cli/root_test.go", "run fixture requests without rate pacing",
           main, main + "\n\tdefaultRateLimit = 0", "defaultRateLimit = 0", scope="TestMain")
    if p.slug == "netsapiens":
        apply_source_patch(p, hid, "cli/internal/cli/netsapiens_fleet_test.go", "test-rate-netsapiens-queue")
    return {}


def r_variadic_positionals(p: Plan, hid: str, entry: dict) -> dict:
    prefix = "cli/internal/mcp/cobratree/"
    rel = prefix + "shellout.go"
    if apply_source_patch(p, hid, rel, "5487-shellout"):
        p.write(rel, add_import(add_import(p.read(rel), "reflect"), "encoding/json"), "variadic positional decoder")
    apply_source_patch(p, hid, prefix + "typemap.go", "5487-typemap")
    name = "variadic_positionals_test.go.tmpl"
    write_template(p, hid, prefix + "variadic_positionals_test.go", render(name), name, "array argument regression")
    return {}


def r_typed_positional_inputs(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/mcp/cobratree/shellout.go"
    apply_source_patch(p, hid, rel, "typed-positional-inputs")
    name = "variadic_positionals_test.go.tmpl"
    write_template(p, hid, "cli/internal/mcp/cobratree/variadic_positionals_test.go",
                   render(name), name, "positional input shape regressions")
    return {}


def r_clear_checkpoint(p: Plan, hid: str, entry: dict) -> dict:
    store = "cli/internal/store/store.go"
    apply_source_patch(p, hid, store, "5234-store")
    rel = "cli/internal/cli/sync.go"
    text = p.read(rel)
    if text is None or "ClearSyncScopeIfCurrent(" not in text:
        return {}
    # Move the existing validation, retaining any connector-specific parser.
    start = text.find("\t\t\t// Resolve --since into an RFC3339 timestamp.")
    if start >= 0:
        end = text.find("\n\t\t\t}\n", start)
        client = text.find("\t\t\tc, err := flags.newClient()")
        if end < 0 or client < 0 or "parseSinceDuration(since)" not in text[start:end]:
            p.hand(hid, f"{rel}: cannot locate the since validator before checkpoint clearing")
            return {}
        end += len("\n\t\t\t}\n")
        if client < start:
            moved = text[start:end]
            text = text[:client] + moved + "\n" + text[client:start] + text[end:]
            p.write(rel, text, "validate --since before opening the store")
    anchor = "\t\t\tstarted := time.Now()"
    p.edit(hid, rel, "honor cancellation before starting the walks", anchor,
           "\t\t\tif err := cmd.Context().Err(); err != nil {\n\t\t\t\treturn err\n\t\t\t}\n\n" + anchor,
           "if err := cmd.Context().Err(); err != nil {", scope="newSyncCmd")
    return {}


def r_auth_test_env(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cliutil/testenv/testenv.go"
    # These literal per-print names are pinned by the ledger. They are also
    # needed when replay runs before a replacement tools-manifest is vendored.
    names = [a["contains"].strip().rstrip(",") for a in entry["asserts"] if a["file"] == rel]
    text = p.read(rel) or ""
    block = re.search(r"(?ms)^var clearedVars = \[\]string\{\n(.*?)^\}", text)
    if not block:
        p.hand(hid, f"{rel}: cannot locate the sandbox's cleared variable list")
        return {}
    existing = set(block[1].split())
    addition = "".join("\t" + n + ",\n" for n in names if n + "," not in existing)
    if addition:
        p.write(rel, text[:block.end(1)] + addition + text[block.end(1):], "clear declared auth inputs in tests")
    test = "cli/internal/cliutil/darwin_acl_live_test.go"
    if p.exists(test):
        apply_source_patch(p, hid, test, "darwin-system-chmod")
    for assertion in entry["asserts"]:
        if assertion["file"].endswith("/eset_mint_fallback_test.go"):
            apply_source_patch(p, hid, assertion["file"], "sandbox-eset-mint-fixture")
    if p.slug == "eset-protect":
        apply_source_patch(p, hid, "cli/internal/cli/eset_local_query_test.go", "sandbox-eset-seed-home")
    return {}


def r_mirror_local_paths(p: Plan, hid: str, entry: dict) -> dict:
    package = "cli/internal/mcp/cobratree/"
    shell = package + "shellout.go"
    client = "cli/internal/client/client.go"
    version_env = "cli/internal/cliutil/verifyenv.go"
    prefix = env_prefix(p)
    if not prefix:
        p.hand(hid, "cannot determine the connector's configuration prefix")
        return {}
    for rel, patch in [(shell, "5481-shellout"), (package + "typemap.go", "5481-typemap"),
                       (version_env, "5481-verifyenv"), (client, "5481-client")]:
        if not apply_source_patch(p, hid, rel, patch, PREFIX=prefix):
            return {}
    text = p.read(shell)
    for lib in ("encoding/csv", "path/filepath", "runtime", "sync"):
        text = add_import(text, lib)
    p.write(shell, text, "imports for local path checks")
    lookup = "positionalWriteSinkIndexes(cmd))"
    p.edit(hid, package + "walker.go", "bind path checks to the registered Cobra command",
           lookup, "positionalWriteSinkIndexes(cmd), cmd)", "positionalWriteSinkIndexes(cmd), cmd)")
    # Keep connector-specific credential handoffs, CLI flags and process launch
    # in the existing runner. Change only the child directory and path bases.
    signature = "func RunCLICommand(ctx context.Context, binPath string, args []string) (CLICommandResult, error) {"
    inner = "func runCLICommandIn(ctx context.Context, binPath string, args []string, dir string) (CLICommandResult, error) {"
    p.edit(hid, shell, "keep RunCLICommand callers on their original working directory", signature,
           signature + '\n\treturn runCLICommandIn(ctx, binPath, args, "")\n}\n\n' + inner +
           '\n\tif dir != "" {\n\t\tbinPath = anchorRelativeCLIPath(binPath)\n\t}', inner)
    before = "\tstdout := newCappedCapture()"
    after = ('\tif dir != "" {\n\t\twd, err := os.Getwd()\n\t\tif err != nil {\n'
             '\t\t\treturn CLICommandResult{}, err\n\t\t}\n\t\tcmd.Dir = dir\n'
             '\t\tcmd.Env = anchorOperatorPathEnv(cmd.Env, wd)\n\t}\n' + before)
    p.edit(hid, shell, "anchor operator settings after the credential handoff", before, after,
           "cmd.Env = anchorOperatorPathEnv(cmd.Env, wd)", scope="runCLICommandIn")
    key_read = "\tkeyJSON, err := os.ReadFile(keyPath)"
    if key_read in (p.read(client) or ""):
        p.edit(hid, client, "anchor operator service-account key file",
               key_read, "\tkeyPath = cliutil.AnchorMCPOperatorPath(keyPath)\n" + key_read,
               "keyPath = cliutil.AnchorMCPOperatorPath(keyPath)", scope="googleServiceAccountAuthHeader")
    for f in sorted((p.skill / package).glob("*_confirm.go")):
        rel = package + f.name
        if "shellOutToCLI(" in (p.read(rel) or ""):
            p.edit(hid, rel, "bind the connector's preview handler to its Cobra command",
                   "false, positionalWriteSinkIndexes(cmd))", "false, positionalWriteSinkIndexes(cmd), cmd)",
                   "false, positionalWriteSinkIndexes(cmd), cmd)")
    test = package + "shellout_test.go"
    fixture = p.read(test) or ""
    spans = func_spans(fixture, "TestWriteSinkFlagsStayOutOfMCPSchemaAndArgv")
    if len(spans) != 1:
        p.hand(hid, f"{test}: cannot find the successful read-only path fixture")
        return {}
    start, end = spans[0]
    cases = fixture[start:end].replace('"/tmp/custom"', '"custom"').replace('"--save-to=/tmp/custom"', '"--save-to=custom"')
    p.write(test, fixture[:start] + cases + fixture[end:], "use relative paths in successful read-only fixtures")
    # Older test fixtures construct this internal handler directly. They have
    # no attached Cobra tree. Production callers above always pass the tree.
    for f in sorted((p.skill / package).glob("*_test.go")):
        rel = package + f.name
        fixture = p.read(rel)
        if not fixture or "shellOutToCLI(" not in fixture:
            continue
        calls = re.compile(r"(?ms)^(\t*)([^\n]*\bshellOutToCLI\(\n.*?)(^\1\))")
        def with_command(m):
            body = m[2]
            if body.rstrip().endswith("// no registered command in this fixture"):
                return m[0]
            return m[1] + body + m[1] + "\tnil, // no registered command in this fixture\n" + m[3]
        p.write(rel, calls.sub(with_command, fixture), "adapt direct handler fixtures")
    return {}


def r_betterstack_analytics(p: Plan, hid: str, entry: dict) -> dict:
    main = "cli/internal/cli/analytics.go"
    if not apply_source_patch(p, hid, main, "5427-betterstack-analytics"):
        return {}
    anchor = "s, err := openAnalyticsStore(cmd, dbPath)"
    for rel in sorted({a["file"] for a in entry["asserts"]} - {main}):
        marker = "flags := analyticsOutputFlags(cmd, flags)"
        p.edit(hid, rel, "select analytics output for the MCP child", anchor, marker + "\n\t\t\t" + anchor, marker)
    return {}


def r_analytics(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/analytics.go"
    sync = p.read("cli/internal/cli/sync.go") or ""
    analytics = p.read(rel) or ""
    resource_names = "knownSyncResourceNames" if "func knownSyncResourceNames()" in sync else "defaultSyncResources"
    types = func_text(sync, resource_names)
    first = re.search(r'^\s*"([^"\n]+)",', types, re.M)
    binary = re.search(r'defaultDBPath\("([^"\n]+)"\)', analytics)
    if not first or not binary:
        p.hand(hid, f"{rel}: cannot determine a compiled store type and the connector binary")
        return {}
    hint = re.search(re.escape(binary[1]) + r" sync(?: --resources [a-zA-Z0-9_,.-]+)?(?=['\"])", analytics)
    if not hint:
        p.hand(hid, f"{rel}: cannot identify the existing sync instruction")
        return {}
    prior_open = "store.OpenWithContext(cmd.Context(), dbPath)"
    if p.slug == "dnsfilter":
        prior_open = "store.OpenReadOnlyContext(cmd.Context(), dbPath) // HAND-FIX(read-commands-open-store-read-only)"
    if not apply_source_patch(p, hid, rel, "5427-analytics", SYNC_COMMAND=hint[0], TYPES=resource_names,
                              PRIOR_OPEN=prior_open):
        return {}
    text = p.read(rel)
    for lib in ("context", "os", "slices", p.module + "/internal/cliutil"):
        text = add_import(text, lib)
    # The old examples also name invented group-by fields. A count needs
    # only the compiled resource name and runs on a newly synced store.
    example = re.compile(r'(?s)(\bExample:\s*)`  # Count records by type\n.*?--limit 10 --json`,')
    text = example.sub(lambda m: m[1] + json.dumps("  " + binary[1] + " analytics --type " + first[1] + " --json") + ",", text)
    p.write(rel, text, "use a compiled store type in the analytics example")
    return {}


PARENT_ANNOTATIONS = re.compile(
    r'(Annotations:\s*map\[string\]string\{)(?![^}\n]*"pp:parent-group")'
    r'([^}\n]*)(\},\s*RunE:\s*parentNoSubcommandRunE\(flags\),)'
)


def r_novel_group_parent(p: Plan, hid: str, entry: dict) -> dict:
    def mark_parent(match):
        fields = match[2]
        if '"pp:typed-exit-codes":' in fields:
            fields = fields.replace('"pp:typed-exit-codes":', '"pp:parent-group": "true", "pp:typed-exit-codes":', 1)
        else:
            fields = '"pp:parent-group": "true", ' + fields
        return match[1] + fields + match[3]

    for assertion in entry["asserts"]:
        rel = assertion["file"]
        if rel == "cli/internal/knowbe4blackbox/blackbox_test.go" and p.slug == "knowbe4":
            apply_source_patch(p, hid, rel, "group-registration-knowbe4")
            continue
        if rel.endswith("_confirm_registered_test.go"):
            name = "group-registration-fixture" if p.slug == "appdirect" else "group-registration-" + p.slug
            apply_source_patch(p, hid, rel, name)
            continue
        text = p.read(rel) or ""
        assignment = 'cmd.Annotations["pp:parent-group"] = "true"'
        if assertion.get("contains") == assignment:
            constructors = [m[1] for m in re.finditer(r"(?m)^func (new\w+Cmd)\(", text)
                            if "parentNoSubcommandRunE(flags)" in func_text(text, m[1])]
            if len(constructors) != 1:
                p.hand(hid, f"{rel}: cannot identify the custom grouping constructor")
                continue
            body = func_text(text, constructors[0])
            init = "" if "Annotations:" in body else "\tcmd.Annotations = make(map[string]string)\n"
            p.edit(hid, rel, "annotate the assembled grouping command", "\treturn cmd",
                   init + "\t" + assignment + "\n\treturn cmd", assignment, scope=constructors[0])
            continue
        fixed = PARENT_ANNOTATIONS.sub(mark_parent, text)
        if fixed != text:
            p.write(rel, fixed, "classify the help-only novel grouping command")
    return {}


def r_display_name(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/root.go"
    text = p.read(rel) or ""
    display = json.loads(p.read("manifest.json") or "{}").get("display_name")
    if not display or any(c in display for c in ('\n', '\r', '`', '"', '\\')):
        p.hand(hid, "the manifest has no display name usable in the root help")
        return {}
    # Change only the generated headline prefix shared by Short and Long.
    field = re.compile(r'(?m)^(\s*(?:Short|Long):\s*`)[^`\n]+? CLI (?:' + EMDASH + r'|-) ')
    updated, count = field.subn(lambda m: m[1] + display + " CLI - ", text)
    if count != 2:
        p.hand(hid, f"{rel}: cannot identify both generated root headlines")
        return {}
    p.write(rel, updated, "use the published connector display name in both root headlines")
    return {}


def r_mcp_http_listener(p: Plan, hid: str, entry: dict) -> dict:
    main = next(a["file"] for a in entry["asserts"] if a["file"].endswith("/main.go"))
    src = p.read(main) or ""
    name = re.search(r'httpTokenEnvVar\s*= "([A-Z0-9_]+)_MCP_HTTP_TOKEN"', src)
    if not name:
        p.hand(hid, f"{main}: cannot identify the listener credential variable")
        return {}
    composed = any(a["file"].endswith("/listener_origin.go") for a in entry["asserts"])
    if composed:
        # Place the origin check outside the connector's existing auth, body
        # limits, and custom credential middleware. Preserve the entire chain.
        anchor = "bindAddr, loopback := classifyHTTPBind(*addr)"
        gate = re.search(r"token, err := requireHTTPCallerToken\(\).*?(\n\t\tif err != nil \{.*?\n\t\t\})", src, re.S)
        if not gate:
            p.hand(hid, f"{main}: cannot preserve the connector's startup error handling")
            return {}
        p.edit(hid, main, "load the operator's origin allowlist", anchor,
               "allowedOrigins, err := loadAllowedHTTPOrigins()" + gate[1] + "\n\t\t" + anchor,
               "allowedOrigins, err := loadAllowedHTTPOrigins()")
        before = "newMCPHTTPServer(bindAddr, requireBearerAuth(token, "
        after = "newMCPHTTPServer(bindAddr, requireBearerAuthWithOrigins(token, allowedOrigins, "
        p.edit(hid, main, "pass allowed origins through the protected HTTP handler", before, after, after)
        variant = "preflight" if "func mcpHTTPPreflight(" in src else "refusal"
        if not apply_source_patch(p, hid, main, "5210-" + variant):
            return {}
        name_template = "listener_origin.go.tmpl"
        write_template(p, hid, main.removesuffix("main.go") + "listener_origin.go",
                       render(name_template, **{"{{PREFIX}}": name[1]}), name_template, "listener origin policy")
        origin_test = "listener_origin_test.go"
        write_template(p, hid, main.removesuffix("main.go") + origin_test, render(origin_test + ".tmpl"),
                       origin_test + ".tmpl", "benign configured listener origin regression")
    if composed or "requestOriginPermitted(r, allowed)" in src:
        # Some connectors already carry the origin gate with custom settings.
        # Preserve the existing handler and require the native token length.
        old = 'if token == "" {\n\t\treturn "", fmt.Errorf("%s must be set to a non-empty bearer token before starting --transport http", httpTokenEnvVar)'
        new = 'const mcpHTTPTokenMinLength = 32\n\tif len(token) < mcpHTTPTokenMinLength {\n\t\treturn "", fmt.Errorf("%s must contain at least %d characters", httpTokenEnvVar, mcpHTTPTokenMinLength)'
        if "err = requireUnguessableHTTPCallerToken(token)" not in src:
            p.edit(hid, main, "require a full-length listener token", old, new, "len(token) < mcpHTTPTokenMinLength",
                   scope="requireHTTPCallerToken")
    elif not apply_source_patch(p, hid, main, "5210-main", PREFIX=name[1], BINARY=Path(main).parent.name):
        return {}
    shell = "cli/internal/mcp/cobratree/shellout.go"
    anchor = "\tfor _, entry := range base {"
    test_key = f'strings.EqualFold(key, "{name[1]}_MCP_HTTP_TOKEN")'
    p.edit(hid, shell, "keep the listener credential out of mirror children", anchor,
           anchor + '\n\t\tif key, _, ok := strings.Cut(entry, "="); ok && ' + test_key + ' {\n\t\t\tcontinue\n\t\t}', test_key, scope="mcpChildEnviron")
    test = main.removesuffix("main.go") + "http_auth_test.go"
    txt = p.read(test) or ""
    # Direct handler fixtures use an explicit empty origin allowlist.
    if not composed:
        txt = txt.replace('requireBearerAuthWithLimits("secret", http.HandlerFunc(',
                      'requireBearerAuthWithLimits("secret", nil, http.HandlerFunc(')
    spans = func_spans(txt, "TestRequireHTTPCallerToken")
    if len(spans) != 1:
        p.hand(hid, f"{test}: cannot identify the listener token fixture")
        return {}
    start, end = spans[0]
    txt = txt[:start] + txt[start:end].replace('"shared-secret"', '"test-fixture-listener-token-32-characters"') + txt[end:]
    p.write(test, txt, "adapt valid listener-token fixtures")
    return {}


def r_live_which(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/which.go"
    example = re.search(r"(?m)^  ([\w.-]+) which --limit 1 ", p.read(rel) or "")
    if not example:
        p.hand(hid, f"{rel}: cannot identify the executable in the which example")
        return {}
    text = p.read(rel)
    queries = re.search(r'capability query \(for example, ("[^"\n]+" or "[^"\n]+")\)', text)
    limit = re.search(r'(?m)^  [\w.-]+ which --limit 1 ("[^"\n]+")$', text)
    if not queries or not limit:
        p.hand(hid, f"{rel}: cannot identify the command examples")
        return {}
    if apply_source_patch(p, hid, rel, "5489-which", BINARY=example[1], QUERIES=queries[1], LIMIT_QUERY=limit[1]):
        name = "which_live_tree_test.go"
        write_template(p, hid, "cli/internal/cli/" + name, render(name + ".tmpl"), name + ".tmpl", "live tree ranking")
    return {}


def r_runtime_exit_codes(p: Plan, hid: str, entry: dict) -> dict:
    root = "cli/internal/cli/root.go"
    client = "cli/internal/client/client.go"
    root_context = next((line for line in (p.read(root) or "").splitlines()
                         if line.startswith("\tbuiltRootCmd = rootCmd")), "")
    if not apply_source_patch(p, hid, root, "5490-root", ROOT_CONTEXT=root_context):
        return {}
    text = p.read(client) or ""
    # Some OAuth transports initialize their one-refresh budget here. Preserve it.
    after = re.search(r"(?m)^\tvar lastErr error\n(?:\trateLimitRefills := 0\n)?([^\n]*)", text)
    if not after:
        p.hand(hid, f"{client}: cannot locate the request retry state")
        return {}
    trace = "phaseTrace.AddRateLimitWait(time.Since(refillWaitStart))"
    traced = trace in text
    if apply_source_patch(p, hid, client, "5490-client", AFTER_LAST_ERR=after[1],
                          TRACE_NEW="+\t\t\t\t\t" + trace + "\n" if traced else "",
                          TRACE_OLD="-\t\t\t\t" + trace + "\n" if traced else ""):
        name = "positional_validation_class_test.go"
        write_template(p, hid, "cli/internal/cli/" + name, render(name + ".tmpl"), name + ".tmpl", "positional exit code")
    return {}


def r_nested_next_cursor(p: Plan, hid: str, entry: dict) -> dict:
    rel = "cli/internal/cli/sync.go"
    before = """			if c := findCursorInMap(inner, cursorKeys); c != "" {
				nextCursor = c
				break
			}"""
    nested = before.replace("findCursorInMap(inner, cursorKeys)", "cursorFromNextObject(inner, cursorParam, cursorKeys)")
    after = before + "\n" + nested
    p.edit(hid, rel, "read next object after the scalar wrapper cursor", before, after,
           "cursorFromNextObject(inner, cursorParam, cursorKeys)", scope="extractPaginationFromEnvelope")
    for name in ("nested_next_cursor", "nested_next_cursor_test"):
        file = name + ".go"
        write_template(p, hid, "cli/internal/cli/" + file, render(file + ".tmpl"), file + ".tmpl", "nested cursor")
    return {}


def replay_support_file(p: Plan, hid: str, directory: str, name: str) -> None:
    rel = "cli/internal/" + directory + "/" + name + ".go"
    tmpl = name + ".go.tmpl"
    if write_template(p, hid, rel, render(tmpl, MODULE=p.module), tmpl, name):
        p.add_tests_from(rel)


def r_doctor_blocked(p: Plan, hid: str, entry: dict) -> dict:
    doctor = "cli/internal/cli/doctor.go"
    client = "cli/internal/client/client.go"
    # Preserve each vendor's ordinary HTML / HTTP verdict and error masking.
    source = p.read(doctor) or ""
    branches = re.findall(r'^\s*report\["api"\] = (?:fmt\.Sprintf\("blocked by %s interstitial|doctorBlockedSection\()[^\n]*\n(\s*} else[^\n]*)', source, re.M)
    body = re.search(r'apiErr := &APIError\{[^}]*?\n\s*Body:\s+([^\n]+),', p.read(client) or "")
    if len(branches) != 2 or not body:
        p.hand(hid, "cannot identify both blocked reachability verdicts and the existing API error body")
        return {}
    if apply_source_patch(p, hid, client, "5491-client", MASKED_BODY=body[1]) and apply_source_patch(
            p, hid, doctor, "5491-doctor", SUCCESS_ELSE=branches[0], ERROR_ELSE=branches[1]):
        replay_support_file(p, hid, "cliutil", "doctor_interstitial")
        replay_support_file(p, hid, "cli", "doctor_blocked_test")
    return {}


def replay_custom_tail(p: Plan, hid: str, rel: str) -> bool:
    # Single-poll JSON uses the existing reader so it retains paging, delivery,
    # redaction and any terminal notice. Streaming keeps the same JSON encoder.
    text = p.read(rel) or ""
    call = re.search(r"if err := (fetchAndEmit\(cmd.Context\(\), [^\n]+, )enc\); err != nil", text)
    if not call:
        p.hand(hid, f"{rel}: identify the custom poll before wiring its JSON output")
        return False
    annotation = '"mcp:hidden": "true"' if p.slug == "watchguard" else '"pp:no-error-path-probe": "true"'
    p.edit(hid, rel, "mark tail as a live command", annotation, annotation + ', "pp:data-source": "live"',
           '"pp:data-source": "live"', scope="newTailCmd")
    client = "c, err := flags.newClient()"
    preview = 'return writeDryRun(cmd.OutOrStdout(), flags, "tail "+resource)'
    p.edit(hid, rel, "preview before polling", client, "if dryRunOK(flags) {\n\t\t\t\t" + preview
           + "\n\t\t\t}\n\t\t\t" + client, preview, scope="newTailCmd")
    p.edit(hid, rel, "write streamed events through Cobra", "json.NewEncoder(os.Stdout)",
           "json.NewEncoder(cmd.OutOrStdout())", "json.NewEncoder(cmd.OutOrStdout())", scope="newTailCmd")
    signal = "sig := make(chan os.Signal, 1)"
    once = ("if !follow && flags.asJSON {\n\t\t\t\tevents := tailPollEvents{}"
            "\n\t\t\t\tif err := " + call[1] + "&events); err != nil {"
            "\n\t\t\t\t\treturn classifyAPIError(cmd.OutOrStdout(), err, flags)"
            "\n\t\t\t\t}\n\t\t\t\treturn printJSONFiltered(cmd.OutOrStdout(), events, flags)"
            "\n\t\t\t}\n\n\t\t\t")
    p.edit(hid, rel, "collect one poll as one JSON array", signal, once + signal, "events := tailPollEvents{}",
           scope="newTailCmd")
    notify = "signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)"
    p.edit(hid, rel, "release the follow signal subscription", notify, notify + "\n\t\t\tdefer signal.Stop(sig)",
           "defer signal.Stop(sig)", scope="newTailCmd")
    for target in [rel] + (["cli/internal/cli/ninja_paging.go"] if p.slug == "ninjaone" else []):
        source = p.read(target) or ""
        source = re.sub(r'(func (?:fetchAndEmit(?:Page|Rendered)?|emitTailPage)\([^{]*(?:interface \{[^}]+\}[^)]*)?)enc \*json.Encoder', r"\1enc tailEventWriter", source)
        p.write(target, source, "allow the poll to write either streamed or collected events")
    replay_support_file(p, hid, "cli", "tail_poll_events")
    return True


def r_learning_output(p: Plan, hid: str, entry: dict) -> dict:
    folder = "cli/internal/cli/"
    for filename, patch in (("teach", "5353-teach"), ("teach_playbook", "5353-playbook"), ("tail", "5353-tail")):
        rel = folder + filename + ".go"
        if filename == "tail":
            text = p.read(rel)
            if text is None:
                continue
            # A vendor-specific poll may walk more pages or scrub fields before
            # emission. Never add a competing single GET around that logic.
            if any(a.get("contains") == "events := tailPollEvents{}" for a in entry["asserts"]):
                if not replay_custom_tail(p, hid, rel):
                    return {}
                continue
            if func_text(text, "fetchAndEmit").rstrip() != render("5353-tail-fetch.go.tmpl").rstrip():
                p.hand(hid, f"{rel}: reconcile the custom tail reader before adding single-value JSON")
                return {}
        if not apply_source_patch(p, hid, rel, patch):
            return {}
    replay_support_file(p, hid, "cli", "learning_output_test")
    return {}


def r_preview_store(p: Plan, hid: str, entry: dict) -> dict:
    folder = "cli/internal/cli/"
    for filename in ("profile", "export", "sync"):
        rel = folder + filename + ".go"
        if filename != "profile" and p.read(rel) is None:
            continue
        variant = f"5398-{p.slug}-{filename}"
        if (CANON / (variant + ".patch")).is_file():
            if not apply_source_patch(p, hid, rel, variant):
                return {}
            continue
        if filename == "export" and "withExportListDefaults(resource, params)" in (p.read(rel) or ""):
            p.hand(hid, f"{rel}: reconcile the vendor's additional export parameters")
            return {}
        stdin = '"stdin": true, ' if '"stdin": true, "description": true' in (p.read(rel) or "") else ""
        substitutions = {"STDIN": stdin}
        if filename == "export":
            source = p.read(rel) or ""
            live = re.search(r"data, err := (c\.Get|readResourcePage|GetCollection)\(cmd.Context\(\), ([^)]*)\)", source)
            if not live:
                p.hand(hid, f"{rel}: cannot identify the live export reader")
                return {}
            graph = live[1] == "GetCollection"
            substitutions.update(
                FIRST_LIMIT="0" if graph else "limit",
                DROP_CURSOR="+\t\t\t\t\tdelete(params, config.cursorParam)\n" if graph else "",
                READ=f"{live[1]}(cmd.Context(), {live[2]})",
            )
        if not apply_source_patch(p, hid, rel, "5398-" + filename, **substitutions):
            return {}
    if p.slug == "dnsfilter":
        replay_support_file(p, hid, "store", "sync_preview")
        replay_support_file(p, hid, "store", "sync_preview_test")
        replay_support_file(p, hid, "cli", "dnsfilter_sync_preview_test")
    elif p.slug == "rewst":
        replay_support_file(p, hid, "rewstblackbox", "rewst_sync_preview_test")
    search = folder + "search.go"
    variant = f"5398-{p.slug}-search"
    if (CANON / (variant + ".patch")).is_file():
        if not apply_source_patch(p, hid, search, variant):
            return {}
    elif p.read(search) is not None:
        query = "query := args[0]"
        limit = 'return usageErr(fmt.Errorf("--limit must be 0 or greater, got %d", limit))'
        p.edit(hid, search, "validate the search limit", query,
               query + "\n\t\t\tif limit < 0 {\n\t\t\t\t" + limit + "\n\t\t\t}", limit, scope="newSearchCmd")
        preview = 'return writeDryRun(cmd.OutOrStdout(), flags, "search")'
        local = "// Local FTS search"
        p.edit(hid, search, "preview before opening the local search index", local,
               "if dryRunOK(flags) {\n\t\t\t\t" + preview + "\n\t\t\t}\n\n\t\t\t" + local,
               preview, scope="newSearchCmd")
    root = folder + "root.go"
    if "func dryRunActive(" not in (p.read(root) or ""):
        root_edits = (
            ("type rootFlags struct {", "type rootFlags struct {\n\tpreviewFlagsParsed bool\n"),
            ("rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {",
             "rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {\n\t\tflags.previewFlagsParsed = true"),
            ("if !noLearnActive(flags) && !shouldSkipLearnHook(", "if !noLearnActive(flags) && !dryRunActive(flags, cmd.Root()) && !shouldSkipLearnHook("),
            ("if noLearnActive(flags) || argsDisableLearn(os.Args[1:]) || isLocalDataInvocation(",
             "if noLearnActive(flags) || dryRunActive(flags, rootCmd) || argsDisableLearn(os.Args[1:]) || isLocalDataInvocation("),
            ("if noLearnActive(flags) || argsDisableLearn(os.Args[1:]) || learn.JournalCaptureDisabled()",
             "if noLearnActive(flags) || dryRunActive(flags, rootCmd) || argsDisableLearn(os.Args[1:]) || learn.JournalCaptureDisabled()"),
        )
        for old, new in root_edits:
            p.edit(hid, root, "suppress preview learning hooks", old, new, new)
        anchor = "// argsDisableLearn reports"
        p.edit(hid, root, "recognize previews before flag parsing", anchor, render("5398-preview-args.go.tmpl") + "\n" + anchor,
               "func argsRequestDryRun(")
    if any(a["file"].endswith("/preview_process_test.go") for a in entry["asserts"]):
        replay_support_file(p, hid, "cli", "preview_process_test")
    replay_support_file(p, hid, "cli", "preview_store_test")
    return {}


def r_live_list_page(p: Plan, hid: str, entry: dict) -> dict:
    directory = "cli/internal/cli/"
    if p.slug in ("warranty", "apple-business"):
        file = directory + "data_source.go"
        anchor = 'if strategy == "local" {'
        reader = 'if cursorParam == "cursor" && nextCursorPath == "" {\n\t\tnextCursorPath = "meta.paging.nextCursor"\n\t}\n\t'
        p.edit(hid, file, "Apple collection cursor path", anchor, reader + anchor, 'nextCursorPath = "meta.paging.nextCursor"',
               scope="resolvePaginatedReadWithStrategyAndJSONGuard")
    if p.slug == "zoom-phone":
        file = directory + "reports_get-psoperation-logs.go"
        p.edit(hid, file, "Zoom operation log token", '"page_size", 0, "nextPageToken", "", ""',
               '"page_size", 0, "next_page_token", "", ""', '"page_size", 0, "next_page_token", "", ""')
    if p.slug == "backup-radar":
        if not apply_source_patch(p, hid, directory + "helpers.go", "5430-radar-walk"):
            return {}
        p.restore(hid, "cli/internal/radarpage/window.go")
    if p.slug == "veeam":
        if not apply_source_patch(p, hid, directory + "helpers.go", "5430-vspc-walk"):
            return {}
        p.restore(hid, "cli/internal/vspcpage/window.go")
    if p.slug == "td-synnex":
        for name in ("subscriptions", "carts"):
            if not apply_source_patch(p, hid, directory + name + "_list.go", "5430-ion-" + name):
                return {}
        if not apply_source_patch(p, hid, directory + "helpers.go", "5430-ion-walk"):
            return {}
        p.restore(hid, "cli/internal/ionpage/subscriptions.go")
        p.restore(hid, directory + "ion_subscription_page_test.go")
    anchor = 'if strategy == "local" {'
    reader = "reader := &liveListPageReader{Client: c, single: !fetchAll, cursorParam: cursorParam, nextPath: nextCursorPath}"
    if p.slug == "td-synnex":
        reader = reader[:-1] + ", collection: responsePath}"
    p.edit(hid, directory + "data_source.go", "request-scoped continuation reader", anchor,
           reader + "\n\t" + anchor, reader, scope="resolvePaginatedReadWithStrategyAndJSONGuard")
    for stem in ("data_source", "helpers"):
        if not apply_source_patch(p, hid, directory + stem + ".go", "5430-" + stem):
            return {}
    if p.slug == "eset-protect":
        for name in ("scans", "vulnerable-devices", "device-vulnerabilities", "device-os-vulnerabilities"):
            file = directory + "promoted_" + name + ".go"
            if not apply_source_patch(p, hid, file, "5430-eset-" + name):
                return {}
    wire = {
        "afi": "page_token", "apple-business": "cursor", "backup-radar": "cursor",
        "eset-protect": "pageToken", "hook-security": "cursor", "jamf-pro": "page",
        "td-synnex": "pageToken", "warranty": "cursor", "zoom-phone": "next_page_token",
    }.get(p.slug)
    if wire:
        old = 'if k == cursorParam && paginationType != "offset" && v == "0" {'
        marker = f'cursorParam != "{wire}" && v == "0"'
        p.edit(hid, directory + "helpers.go", "preserve the explicit vendor cursor", old,
               old.replace('v == "0"', marker), marker, scope="paginatedGet")
    if p.slug == "jamf-pro":
        anchor = "pageSize := 0"
        select_size = 'if paginationType == "page" && limitParam == "pagesize" && clean[limitParam] == "" {\n\t\tfor _, alias := range []string{"page-size", "size"} {\n\t\t\tif clean[alias] != "" {\n\t\t\t\tlimitParam = alias\n\t\t\t\tbreak\n\t\t\t}\n\t\t}\n\t}\n\t'
        p.edit(hid, directory + "helpers.go", "keep the requested Jamf size alias", anchor,
               select_size + anchor, 'limitParam = alias', scope="paginatedGet")
    tmpl = "live_list_page.go.tmpl"
    want = render(tmpl, MODULE=p.module)
    if p.slug == "td-synnex":
        want = want.replace("nextPath    string", "nextPath    string\n\tcollection  string")
    write_template(p, hid, directory + "live_list_page.go", want, tmpl, "capture upstream list continuation")
    tokens = {"afi": ("page_token", "next_page_token", "page-token"),
              "hook-security": ("cursor", "next_cursor", "cursor"),
              "eset-protect": ("pageToken", "nextPageToken", "page-token")}
    tokens["zoom-phone"] = ("next_page_token", "next_page_token", "page-token")
    if p.slug in tokens:
        wire, path, flag = tokens[p.slug]
        tmpl = "live_list_token.go.tmpl"
        required = 'if raw == nil {\n\t\treturn nil\n\t}\n\t' if p.slug == "hook-security" else ""
        want = render(tmpl, **{"{{WIRE}}": wire, "{{NEXT}}": path, "{{FLAG}}": flag, "{{REQUIRE_TOKEN}}": required})
        write_template(p, hid, directory + "live_list_contract.go", want, tmpl, "read declared token")
    else:
        p.restore(hid, directory + "live_list_contract.go")
    if p.slug == "jamf-pro":
        p.restore(hid, "cli/internal/jamfpage/window.go")
        p.restore(hid, "cli/internal/jamfblackbox/pagination_alias_test.go")
    p.restore(hid, directory + "live_list_page_test.go")
    return {}


def r_cursor_sync_count(p: Plan, hid: str, entry: dict) -> dict:
    if apply_source_patch(p, hid, "cli/internal/cli/sync.go", "5393-" + p.slug):
        replay_support_file(p, hid, "cli", "sync_page_count")
        for name in ("sync_count_contract", "sync_page_count_test"):
            p.restore(hid, "cli/internal/cli/" + name + ".go")
    return {}


def r_afi_list_items(p: Plan, hid: str, entry: dict) -> dict:
    for file in ("helpers", "sync"):
        if not apply_source_patch(p, hid, "cli/internal/cli/" + file + ".go", "5527-afi-" + file):
            return {}
    for name in ("afi_list_items", "afi_list_items_test"):
        p.restore(hid, "cli/internal/cli/" + name + ".go")
    return {}


def r_radar_page_total(p: Plan, hid: str, entry: dict) -> dict:
    if not apply_source_patch(p, hid, "cli/internal/mcp/tools.go", "5503-radar-tools"):
        return {}
    for file in ("radarpage/window", "mcp/radar_list_window", "mcp/radar_list_window_test"):
        p.restore(hid, "cli/internal/" + file + ".go")
    return {}


def r_ion_page_total(p: Plan, hid: str, entry: dict) -> dict:
    if not apply_source_patch(p, hid, "cli/internal/mcp/tools.go", "5503-ion-tools"):
        return {}
    for file in ("ionpage/subscriptions", "mcp/ion_list_window", "mcp/ion_list_window_test"):
        p.restore(hid, "cli/internal/" + file + ".go")
    return {}


def r_vspc_page_total(p: Plan, hid: str, entry: dict) -> dict:
    if not apply_source_patch(p, hid, "cli/internal/mcp/code_orch.go", "5503-vspc-read"):
        return {}
    for file in ("vspcpage/window", "mcp/vspc_list_window", "mcp/vspc_list_window_test"):
        p.restore(hid, "cli/internal/" + file + ".go")
    return {}


def r_jamf_page_total(p: Plan, hid: str, entry: dict) -> dict:
    if not apply_source_patch(p, hid, "cli/internal/mcp/code_orch.go", "5503-jamf-read"):
        return {}
    for file in ("jamfpage/window", "mcp/jamf_list_window", "mcp/jamf_list_window_test"):
        p.restore(hid, "cli/internal/" + file + ".go")
    return {}


def r_pax8_page_total(p: Plan, hid: str, entry: dict) -> dict:
    files = (("mcp/bound/bound", "5503-pax8-page"), ("cli/helpers", "5503-pax8-cli-helpers"),
             ("cli/data_source", "5503-pax8-cli-data-source"),
             ("cli/usage-summaries_usage-lines_find", "5503-pax8-usage-lines"),
             ("pax8blackbox/paging_test", "5503-pax8-wire-query"))
    for rel, patch in files:
        if not apply_source_patch(p, hid, "cli/internal/" + rel + ".go", patch):
            return {}
    replay_support_file(p, hid, "mcp/bound", "pax8_page_total_test")
    replay_support_file(p, hid, "cli", "pax8_page_output_test")
    replay_support_file(p, hid, "pax8blackbox", "cli_page_continuation_test")
    return {}


def r_promoted_delete(p: Plan, hid: str, entry: dict) -> dict:
    for rel in sorted({a["file"] for a in entry["asserts"]}):
        text = p.read(rel) or ""
        if '"pp:method": "DELETE"' not in text:
            p.hand(hid, f"{rel}: cannot verify this is a promoted DELETE")
            continue
        p.edit(hid, rel, "retain the DELETE response status", "data, _, err := c.Delete",
               "data, deleteStatus, err := c.Delete", "data, deleteStatus, err := c.Delete")
        old = "return classifyAPIError(cmd.OutOrStdout(), err, flags)"
        new = "if deleteStatus == 404 {\n\t\t\t\t\treturn classifyDeleteError(cmd.OutOrStdout(), err, flags)\n\t\t\t\t}\n\t\t\t\t" + old
        p.edit(hid, rel, "use the missing-target classifier on HTTP 404", old, new, "if deleteStatus == 404 {")
    return {}


def r_boolean_examples(p: Plan, hid: str, entry: dict) -> dict:
    for rel in sorted({a["file"] for a in entry["asserts"]}):
        text = p.read(rel) or ""
        # Only touch the generated example literal in this command constructor.
        examples = list(re.finditer(r'(?m)^\s*Example:\s*("(?:[^"\\]|\\.)*"|`[^`]*`),', text))
        if len(examples) != 1:
            p.hand(hid, f"{rel}: expected one generated Cobra example")
            continue
        match = examples[0]
        example = match[1]
        for fl, value in re.findall(r"--([\w-]+) (true|false)\b", example):
            flag = re.escape(fl)
            if re.search(r'\.BoolVarP?\(&\w+, "' + flag + '"', text):
                replacement = "--" + fl if value == "true" else "--" + fl + "=false"
            else:
                string_var = re.search(r'\.StringVarP?\(&(\w+), "' + flag + '"', text)
                if not string_var:
                    continue
                replacement = "--" + fl + "=" + value
            example = re.sub(r"--" + flag + " " + value + r"\b", lambda _: replacement, example)
        p.write(rel, text[:match.start(1)] + example + text[match.end(1):], "use the registered Boolean flag syntax")
    return {}


def r_path_body_identity(p: Plan, hid: str, entry: dict) -> dict:
    for assertion in entry["asserts"]:
        rel = assertion["file"]
        text = p.read(rel) or ""
        assignment = assertion["contains"]
        # Optional nested objects get their default only when another field
        # already caused the caller to send that object.
        nested = re.fullmatch(r'(nested\w+)\["([^"]+)"\] = args\[(\d+)\]', assignment)
        binding = re.fullmatch(r"(body\w+) = args\[(\d+)\]", assignment)
        if nested:
            obj, key, index = nested.groups()
            var = re.search(re.escape(obj + '["' + key + '"] = ') + r'(body\w+)\b', text)
            if not var:
                p.hand(hid, f"{rel}: cannot identify the nested body field")
                continue
            var, start = var[1], f"if len({obj}) > 0 {{"
        elif binding:
            var, index = binding.groups()
            start = "if !stdinBody {"
        else:
            p.hand(hid, f"{rel}: expected the recorded positional body assignment")
            continue
        wire = re.search(r'(?:bodyMap|nested\w+)\["([^"]+)"\] = ' + var + r'\b', text)
        flag = re.search(r'cmd\.Flags\(\)\.StringVar\(&' + var + r', "([^"]+)"', text)
        positional = re.findall(r'path = replacePathParam\(path, "([^"]+)", args\[' + index + r'\]\)', text)
        if not wire or not flag or len(positional) != 1 or re.sub(r"[-_]", "", wire[1]).lower() != re.sub(r"[-_]", "", positional[0]).lower():
            p.hand(hid, f"{rel}: path position, body wire name or string flag changed")
            continue
        anchor = re.search(r"^(\t*)" + re.escape(start), text, re.M)
        if not anchor:
            p.hand(hid, f"{rel}: cannot locate the selected body block")
            continue
        indent = anchor[1] + "\t"
        guard = f'if len(args) > {index} && args[{index}] != "" && !cmd.Flags().Changed("{flag[1]}") {{'
        p.edit(hid, rel, "default the selected request body identifier", start,
               start + "\n" + indent + guard + "\n" + indent + "\t" + assignment + "\n" + indent + "}", assignment)
    return {}


def atomic_replay(recipe):
    """Keep this fix's planned edits together when a connector has diverged."""
    def apply(p: Plan, hid: str, entry: dict) -> dict:
        before = p.texts.copy()
        made = len(p.made)
        failures = len(p.needs_hand)
        result = recipe(p, hid, entry)
        if len(p.needs_hand) > failures:
            p.texts = before
            del p.made[made:]
        return result
    return apply


RECIPES = {
    "radar-page-total": atomic_replay(r_radar_page_total),
    "vspc-page-total": atomic_replay(r_vspc_page_total),
    "ion-subscription-total": atomic_replay(r_ion_page_total),
    "live-list-continuation": atomic_replay(r_live_list_page),
    "cursor-sync-declared-total": atomic_replay(r_cursor_sync_count),
    "afi-empty-list-items": atomic_replay(r_afi_list_items),
    "jamf-page-total-continuation": atomic_replay(r_jamf_page_total),
    "typed-positional-inputs": r_typed_positional_inputs,
    "metadata-page-budget": r_metadata_page,
    "operator-path-env-names": r_operator_path_env,
    "betterstack-analytics-read-only": atomic_replay(r_betterstack_analytics),
    "path-body-identity": atomic_replay(r_path_body_identity),
    "cobra-boolean-examples": atomic_replay(r_boolean_examples),
    "promoted-delete-ignore-missing": atomic_replay(r_promoted_delete),
    "pax8-page-total-continuation": atomic_replay(r_pax8_page_total),
    "doctor-blocked-health": atomic_replay(r_doctor_blocked),
    "framework-json-output": atomic_replay(r_learning_output),
    "preview-before-store": atomic_replay(r_preview_store),
    "mcp-listener-origin-token": atomic_replay(r_mcp_http_listener),
    "novel-group-parent": atomic_replay(r_novel_group_parent),
    "root-help-display-name": atomic_replay(r_display_name),
    "which-live-command-tree": atomic_replay(r_live_which),
    "runtime-exit-codes": atomic_replay(r_runtime_exit_codes),
    "nested-sync-next-cursor": atomic_replay(r_nested_next_cursor),
    "analytics-read-only": atomic_replay(r_analytics),
    "mcp-mirror-local-paths": atomic_replay(r_mirror_local_paths),
    "mcp-variadic-positionals": atomic_replay(r_variadic_positionals),
    "clear-sync-incomplete": atomic_replay(r_clear_checkpoint),
    "sandbox-auth-inputs": atomic_replay(r_auth_test_env),
    "short-store-search": atomic_replay(r_short_search),
    "read-only-learn-store": atomic_replay(r_read_only_learn),
    "test-rate-default": atomic_replay(r_test_rate),
    "webhook-redirect-origin": atomic_replay(r_webhook_redirect),
    "unpaged-mcp-read": atomic_replay(r_unpaged_mcp),
    "purge-json-action": atomic_replay(r_purge_action),
    "derive-lock-canonical": r_derive_lock,
    "skill-md-untrusted-data": r_skill_md_untrusted,
    "loose-profile-store": r_loose_profile_store,
    "datagate-module": r_datagate_module,
    "legacy-profile-store": r_legacy_profile_store,
    "token-host-compare": r_token_host,
    "auth-dry-run": r_auth_dry_run,
    "doctor-verdict": r_doctor,
    "create-alias-removal": r_create_alias,
    "no-config-write": r_no_config_write,
    "mcp-read-only-preset": r_mcp_read_only_preset,
    "manifest-env-union": r_manifest_env,
    "sync-event-writer-serialized": r_sync_event_writer,
    "withheld-rows": r_withheld_rows,
    "limiter-paced": r_limiter_paced,
    "sync-measured-rate": r_sync_measured_rate,
    "sync-forbidden": r_sync_forbidden,
    "sync-progress-throttled": r_sync_progress_throttled,
    "mcp-search-desc-resources": r_search_desc,
    "mcp-write-tools-destructive": r_write_tools_destructive,
    "mcp-read-only-switch": r_mcp_read_only_switch,
}

# Recipes that are run even when their entry's markers all hold: they check
# the shape around the markers and change nothing where it is right.
SHAPE_CHECKED = {"sync-event-writer-serialized": r_sync_event_writer,
                 "skill-md-untrusted-data": r_skill_md_untrusted,
                 "sync-forbidden": r_sync_forbidden_dependent,
                 "datagate-module": r_datagate_module,
                 "legacy-profile-store": r_legacy_profile_store}

# Runs on every apply so a partly reverted guide (one config back to "0", a
# dropped -e flag) is repaired and its per-connector pins are kept current.
SHAPE_CHECKED["mcp-read-only-preset"] = r_mcp_read_only_preset


# --------------------------------------------------------------------------- #
# Floors.
# --------------------------------------------------------------------------- #

def go_env(writable: bool = False) -> dict:
    """Go's environment. Read-only module mode unless `writable` (only a floor
    raise, whose go.mod and go.sum --list-outputs names, may change them)."""
    env = gate_env()
    env["GOFLAGS"] = "-mod=mod" if writable else "-mod=readonly"
    return env


def gate_env() -> dict:
    """The environment of every subprocess that may run Go (the gate scripts
    too): workspace mode off, because in workspace mode even a read-only go
    list may write go.work.sum at the workspace root, outside the connector."""
    env = dict(os.environ)
    env["GOWORK"] = "off"
    return env


class GoListError(Exception):
    pass


def effective_version(listing: str, module: str) -> tuple[str, bool]:
    """(the version whose code the build uses, whether a replace directive set
    it) from `go list -m -json <module>`. A replace by another module path or by
    a local directory cannot be checked against a floor, so it is refused."""
    try:
        info = json.loads(listing)
    except json.JSONDecodeError as e:
        raise GoListError(f"go list -m -json printed no JSON ({e})") from None
    rep = info.get("Replace") if isinstance(info, dict) else None
    if isinstance(rep, dict):
        if rep.get("Path") != module or not str(rep.get("Version", "")).startswith("v"):
            raise GoListError(f"{module} is replaced by {rep.get('Path')} {rep.get('Version') or '(a local directory)'}, "
                              "which a floor cannot verify")
        return rep["Version"], True
    v = str((info or {}).get("Version", ""))
    if not v.startswith("v"):
        raise GoListError(f"go list reports no version for {module}")
    return v, False


def resolved_version(cli: Path, module: str) -> tuple[str | None, bool]:
    """(the effective version, replaced) this module graph selects, or
    (None, False) when the module is not in it."""
    try:
        p = subprocess.run(["go", "list", "-m", "-json", module], cwd=cli,
                           capture_output=True, text=True, env=go_env(), timeout=600)
    except FileNotFoundError:
        raise GoListError("go is not on PATH") from None
    if p.returncode == 0:
        return effective_version(p.stdout, module)
    err = (p.stderr or "").strip()
    if "not a known dependency" in err or "no required module provides" in err:
        return None, False
    raise GoListError(err.splitlines()[-1] if err else f"go list exited {p.returncode}")


def base_required(p: Plan, module: str) -> str | None:
    old = p.at_base("cli/go.mod") or ""
    m = re.search(r"(?m)^\s*(?:require\s+)?%s\s+(v\S+)" % re.escape(module), old)
    return m.group(1) if m else None


# Files a Go command this tool runs with writes allowed (go get, go mod tidy)
# may write. They pass Plan.safe() before any such command runs, like every
# in-process write, so a symlink cannot carry a write out of the connector.
GO_WRITES = ("cli", "cli/go.mod", "cli/go.sum")


def plan_floors(p: Plan) -> None:
    if not all([p.safe(rel) for rel in GO_WRITES]):
        return  # named as [path]; no Go command runs on this module
    for f in p.registry.get("floors") or []:
        module, floor = f["module"], f["min"]
        if p.version is None:
            p.notes.append(f"floor {module} {floor}: skipped, {p.version_why}")
            continue
        vk = chf.press_version_key(p.version)
        if f.get("retire_at") and vk >= chf.press_version_key(f["retire_at"]):
            continue
        try:
            have, replaced = resolved_version(p.cli, module)
        except GoListError as e:
            p.hand(f"floor:{module}", f"cli/go.mod: cannot read the resolved {module} version ({e})")
            continue
        if have is None:
            continue  # not in this module graph
        want = max(floor, base_required(p, module) or floor, key=semver)
        if vk < chf.press_version_key(f["applies_from"]):
            if semver(have) < semver(floor):
                p.notes.append(f"note: {module} {have} is below the {floor} floor; floors apply to prints at "
                               f"{f['applies_from']} and later, so this print is left as it is")
            continue
        if semver(have) < semver(want) and replaced:
            p.hand(f"floor:{module}", f"cli/go.mod: a replace directive pins {module} {have}, below the {want} "
                                      f"floor; go get cannot raise it, so raise the replace by hand")
        elif semver(have) < semver(want):
            p.floor_raises.append((module, have, want))
        else:
            p.notes.append(f"floor {module}: {have} meets {want}")


# --------------------------------------------------------------------------- #
# The run.
# --------------------------------------------------------------------------- #

def load_ledger(p: Plan) -> tuple[dict | None, str | None]:
    raw = p.read("handfixes.json")
    if raw is None:
        return None, None
    try:
        return json.loads(raw), raw
    except json.JSONDecodeError as e:
        p.hand("ledger", f"handfixes.json: not JSON ({e})")
        return None, raw


def plan_connector(root: Path, slug: str, base: str, registry: dict) -> Plan:
    p = Plan(root, slug, base, registry)
    data, raw = load_ledger(p)
    shape = data
    data = adopt(p, data, raw, registry)
    entries_out = []
    retired_records = list((data or {}).get("retired") or [])
    known = {r.get("id") for r in retired_records if isinstance(r, dict)}
    # The manifest's env declarations come back first: two recipes' asserts
    # (and onboard's mcp-install.md and server.json) read them.
    if any(((registry.get("handfixes") or {}).get(e.get("id")) or {}).get("recipe") in ("manifest-env-union", "no-config-write")
           and slug not in (((registry.get("handfixes") or {}).get(e.get("id")) or {}).get("keep_manual") or {})
           and failing_asserts(p, e.get("asserts", []))
           for e in (data or {}).get("handfixes") or []):
        manifest_env_union(p)
    for e in migrate_legacy_profile_store(p, (data or {}).get("handfixes") or []):
        hid = e.get("id")
        r = (registry.get("handfixes") or {}).get(hid)
        if not isinstance(r, dict):
            entries_out.append(e)
            continue
        verdict = r.get("verdict")
        if verdict == "retire" and r.get("recipe") and chf.retirement(registry, hid, slug, p.version) is None:
            # Below retire_at the press does not generate it yet: replay it.
            verdict = "replay"
        if slug in (r.get("keep_manual") or {}):
            p.notes.append(f"manual [{hid}]: {r['keep_manual'][slug]}")
            entries_out.append(e)
            continue
        if verdict == "delegated":
            p.notes.append(f"delegated [{hid}]: {r.get('tool')}")
            entries_out.append(e)
            continue
        if verdict == "retire":
            if chf.retirement(registry, hid, slug, p.version) is None:
                why = p.version_why or f"press {p.version} < {r['retire_at']}"
                p.notes.append(f"kept [{hid}]: not retired here ({why})")
                entries_out.append(e)
                continue
            p.made.append(f"handfixes.json: retire {hid} (press {p.version} >= {r['retire_at']})")
            p.retired_files.update(a.get("file", "") for a in e.get("asserts", []))
            if hid not in known:
                retired_records.append({"id": hid, "retired_at": r["retire_at"],
                                        "reason": "tools/maintainer/fleet_handfixes.json: " + r["reason"]})
                known.add(hid)
            p.gates += [(hid, g) for g in r.get("gates") or []]
            continue
        if verdict == "replay":
            p.gates += [(hid, g) for g in r.get("gates") or []]
            if r.get("recipe") == "metadata-page-budget" and not check_metadata_topology(p, hid, e):
                entries_out.append(e)
                continue
            if not failing_asserts(p, e.get("asserts", [])) and r.get("recipe") in SHAPE_CHECKED:
                # Markers can hold while the code around them is wrong (a
                # second assignment after the wrap), so this recipe checks its
                # shape on every run; it writes nothing where it is applied.
                # Its edits are pinned like a recipe's, and an assert it made
                # obsolete is dropped once it no longer holds.
                obsolete = SHAPE_CHECKED[r["recipe"]](p, hid, e) or {}
                kept = [a for a in e.get("asserts", []) if not (failing_asserts(p, [a]) and any(
                    k in (a.get("contains") or a.get("not_contains") or "") for k in obsolete))]
                have = {json.dumps(a, sort_keys=True) for a in kept}
                for a in p.pins.get(hid, []):
                    if json.dumps(a, sort_keys=True) not in have and not failing_asserts(p, [a]):
                        kept.append(a)
                        have.add(json.dumps(a, sort_keys=True))
                if kept != e.get("asserts"):
                    e = dict(e, asserts=kept)
            if not failing_asserts(p, e.get("asserts", [])):
                for a in e.get("asserts", []):
                    if p.exists(a.get("file", "")):
                        p.add_tests_from(a["file"])
                entries_out.append(e)
                continue
            recipe = RECIPES.get(r.get("recipe"))
            if recipe is None:
                p.hand(f"recipe:{hid}", f"fleet_handfixes.json names recipe {r.get('recipe')!r}, which this tool lacks")
                entries_out.append(e)
                continue
            obsolete = recipe(p, hid, e) or {}
            relocated = p.relocated
            new_asserts = []
            for a in e.get("asserts", []):
                if a.get("file") in p.relocated_files:
                    a = dict(a, file=p.relocated_files[a["file"]])
                if not failing_asserts(p, [a]):
                    new_asserts.append(a)
                    continue
                needle = a.get("contains") or a.get("not_contains") or ""
                why = next((w for k, w in obsolete.items() if k in needle), None)
                moved = next((home for name, home in relocated.items()
                              if a.get("file") and needle.startswith(f"func {name.split('.')[-1]}(")), None)
                if moved and not failing_asserts(p, [dict(a, file=moved)]):
                    new_asserts.append(dict(a, file=moved))
                    p.notes.append(f"[{hid}] assert `{needle[:60]}` now pins {moved} (the press generates it)")
                elif why:
                    p.notes.append(f"[{hid}] drops assert `{needle[:60]}`: {why}")
                else:
                    new_asserts.append(a)
                    p.hand(f"assert:{hid}", f"{a.get('file')}: `{needle[:90]}` does not hold after the replay")
            have = {json.dumps(a, sort_keys=True) for a in new_asserts}
            for a in p.pins.get(hid, []):
                if json.dumps(a, sort_keys=True) not in have and not failing_asserts(p, [a]):
                    new_asserts.append(a)
                    have.add(json.dumps(a, sort_keys=True))
            entries_out.append(dict(e, asserts=new_asserts) if new_asserts != e.get("asserts") else e)
            continue
        entries_out.append(e)
    for rec in retired_records:  # a retirement stays proven by execution on every apply
        hid = rec.get("id") if isinstance(rec, dict) else None
        if hid and not any(h == hid for h, _ in p.gates):
            p.gates += [(hid, g) for g in ((registry.get("handfixes") or {}).get(hid) or {}).get("gates") or []]
    # A hand-written file only a retired entry pinned tests the hand-fix's own
    # API, which the press replaced; a reprint that carried it in would not
    # build. Remove it, unless an entry that stays asserts on it.
    still = {a.get("file", "") for e in entries_out for a in e.get("asserts", [])}
    for rel in sorted(p.retired_files - still):
        text = p.read(rel) if rel.startswith("cli/") and rel.endswith(".go") else None
        if text is not None and GENERATED not in text[:600]:
            p.delete(rel, "a retired hand-fix's own file")
    if data is not None:
        new = dict(data)
        new["handfixes"] = entries_out
        if retired_records:
            new["retired"] = retired_records
        ind, ea = detect_format(raw, shape) if raw is not None else (1, True)
        if ind is None:
            p.hand("ledger", "handfixes.json does not round-trip as JSON with 1, 2 or 4-space indent; fix its "
                             "formatting first so this tool cannot rewrite unrelated lines")
        else:
            text = json.dumps(new, indent=ind, ensure_ascii=ea) + "\n"
            if text != raw:
                p.write("handfixes.json", text, "ledger updated" if raw is not None else "ledger created")
    if (p.cli / "go.mod").is_file():
        plan_floors(p)
    return p


NEW_LEDGER_COMMENT = ("Connector-specific edits a cli-printing-press reprint must NOT clobber. check_handfixes.py "
                      "asserts every marker below is still present (and every banned anti-pattern still absent) and "
                      "fails CI if a reprint dropped one.")


def adopt(p: Plan, data: dict | None, raw: str | None, registry: dict) -> dict | None:
    """Add the entry of every replay id whose `adopt` shape this connector
    carries and whose ledger lacks it (no entry, no retired record, not
    keep_manual), so the recipe wires it below like any other replay. This is
    how a fleet-wide fix reaches a fresh print, which has no entry yet; the
    same predicate is the one check_handfixes.py demands. A connector without a
    ledger gets one, in the shape apply_secret_funnel.py creates."""
    if raw is not None and data is None:
        return None  # unreadable ledger, already named by load_ledger
    ids = chf.missing_adoptions(registry, p.slug, data, p.read, p.version)
    if not ids:
        return data
    new = dict(data) if data is not None else {"slug": p.slug, "doc": "docs/reprint-survival.md",
                                                "_comment": NEW_LEDGER_COMMENT, "handfixes": []}
    entries = list(new.get("handfixes") or [])
    for hid in ids:
        entries.append(dict({"id": hid}, **json.loads(json.dumps(registry["handfixes"][hid]["adopt"]["entry"]))))
        p.notes.append(f"adopt [{hid}]: this print carries the shape fleet_handfixes.json adopts "
                       f"({registry['handfixes'][hid]['adopt']['file']}), so its entry is added")
    new["handfixes"] = entries
    return new


def owned_ids(registry: dict) -> list[str]:
    """Registry ids this tool retires or replays (delegated ids belong to another tool)."""
    return sorted(h for h, r in (registry.get("handfixes") or {}).items() if r.get("verdict") in ("retire", "replay"))


def run_slug(root: Path, slug: str, check: bool, base: str = "HEAD", out=print, prove=None,
             registry: dict | None = None) -> int:
    if not SLUG.fullmatch(slug):
        out(f"{slug}: FAIL: not a connector slug (lowercase letters, digits and hyphens)")
        return 1
    skill = root / "skills" / slug
    if not skill.is_dir() or skill.is_symlink():
        out(f"{slug}: no skills/{slug}")
        return 1
    if registry is None:
        registry, err = chf.load_registry(REGISTRY)
        if err:
            out(f"{slug}: FAIL: {err}")
            return 1
    p = plan_connector(root, slug, base, registry)
    changes = [r for r in p.texts if r not in p.deleted and p.texts[r] != (p.orig.get(r) if (skill / r).exists() else None)]
    for n in p.notes:
        out(f"{slug}: {n}")
    if check:
        for rel in changes:
            n = sum(1 for ln in difflib.unified_diff((p.orig.get(rel) or "").splitlines(), p.texts[rel].splitlines(),
                                                     lineterm="", n=0) if ln[:1] in "+-" and ln[:3] not in ("+++", "---"))
            out(f"{slug}: would change {rel} ({n} changed lines)")
        for rel in sorted(p.deleted):
            out(f"{slug}: would remove {rel}")
        for module, have, want in p.floor_raises:
            out(f"{slug}: would raise {module} {have} -> {want}")
    else:
        for rel in changes:
            dest = skill / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_text(p.texts[rel], encoding="utf-8")
        for rel in sorted(p.deleted):
            (skill / rel).unlink()
        gofmt([skill / r for r in changes if r.endswith(".go") and p.safe(r)])
        for m in p.made:
            out(f"{slug}: {m}")
        for module, have, want in p.floor_raises:
            if not all([p.safe(rel) for rel in GO_WRITES]):
                break
            got = raise_floor(p.cli, module, want)
            if got is None or semver(got) < semver(want):
                p.hand(f"floor:{module}", f"cli/go.mod: {module} is {got or 'unresolved'} after go get {module}@{want}")
            else:
                out(f"{slug}: raised {module} {have} -> {got}")
    for site, msg in p.needs_hand:
        out(f"{slug}: NEEDS HAND WIRING [{site}]: {msg}")
    if p.needs_hand:
        out(f"{slug}: FAIL: {len(p.needs_hand)} site(s) need a person. Wire each one, keep or update its "
            f"handfixes.json asserts, then re-run with --check")
        return 1
    if check and (changes or p.floor_raises or p.deleted):
        out(f"{slug}: FAIL: not applied; run without --check")
        return 1
    prove = prove or _PROVER[0]
    pkgs = sorted({os.path.dirname(r[len("cli/"):]) for r in changes if r.startswith("cli/") and r.endswith(".go")})
    failed = prove(root, slug, not check, p, pkgs)
    if failed:
        for f in failed:
            out(f"{slug}: PROOF FAILED: {f}")
        out(f"{slug}: FAIL: not proven; sites this run touched: {'; '.join(p.made) or '(no edit this run)'}")
        return 1
    if not changes and not p.floor_raises and not p.deleted:
        out(f"{slug}: already applied, nothing to change" + (" (proven)" if not check else ""))
    else:
        out(f"{slug}: {'applied and proven' if not check else 'would apply'}")
    return 0


def gofmt(paths: list[Path]) -> None:
    if paths and shutil.which("gofmt"):
        subprocess.run(["gofmt", "-w", *map(str, paths)], capture_output=True)


def raise_floor(cli: Path, module: str, want: str) -> str | None:
    for argv in (["go", "get", f"{module}@{want}"], ["go", "mod", "tidy"]):
        try:
            r = subprocess.run(argv, cwd=cli, capture_output=True, text=True, env=go_env(writable=True), timeout=1200)
        except FileNotFoundError:
            return None
        if r.returncode != 0:
            return None
    try:
        got, replaced = resolved_version(cli, module)
    except GoListError:
        return None
    return None if replaced else got


# --------------------------------------------------------------------------- #
# Proofs, by execution.
# --------------------------------------------------------------------------- #

def _tail(p: subprocess.CompletedProcess, n: int = 6) -> str:
    lines = ((p.stdout or "") + (p.stderr or "")).strip().splitlines()
    return " | ".join(lines[-n:]) if lines else f"exit {p.returncode}"


def run_proofs(root: Path, slug: str, full: bool, p: Plan, pkgs: list[str]) -> list[str]:
    failed: list[str] = []
    tools = root / "tools" / "maintainer"
    argv = [sys.executable, "-I", str(tools / "check_handfixes.py"), "--slug", slug]
    owned = owned_ids(p.registry)
    for hid in owned:
        argv += ["--only-id", hid]
    r = subprocess.run(argv, cwd=root, capture_output=True, text=True, timeout=600)
    if r.returncode != 0:
        failed.append(f"check_handfixes.py --slug {slug} (the {len(owned)} ids this tool owns): {_tail(r)}")
    if not full:
        return failed
    cli = p.cli
    if shutil.which("go") is None:
        return failed + ["go is not on PATH, so nothing could be built"]
    for name, cmd in (("go build ./...", ["go", "build", "./..."]), ("go vet ./...", ["go", "vet", "./..."])):
        r = subprocess.run(cmd, cwd=cli, capture_output=True, text=True, timeout=1800, env=go_env())
        if r.returncode != 0:
            return failed + [f"{name}: {_tail(r)}"]
    # The host compiles only its own platform's files. A name declared twice
    # where only another release OS builds (a _windows.go file, a //go:build
    # windows line) passes the host build, so vet every release OS: Go rejects
    # the duplicate there.
    for goos, goarch in cross_vet_targets():
        r = subprocess.run(["go", "vet", "./..."], cwd=cli, capture_output=True, text=True, timeout=1800,
                           env=dict(go_env(), GOOS=goos, GOARCH=goarch, CGO_ENABLED="0"))
        if r.returncode != 0:
            return failed + [f"GOOS={goos} GOARCH={goarch} CGO_ENABLED=0 go vet ./...: {_tail(r)}"]
    test_pkgs = sorted(set(pkgs) | set(p.tests))
    if p.floor_raises:
        r = subprocess.run(["go", "test", "./...", "-count=1"], cwd=cli, capture_output=True, text=True,
                           timeout=3600, env=go_env())
        if r.returncode != 0:
            failed.append(f"go test ./... (after raising a floor): {_tail(r)}")
    elif test_pkgs:
        r = subprocess.run(["go", "test", *[f"./{d}/" for d in test_pkgs], "-count=1"], cwd=cli,
                           capture_output=True, text=True, timeout=3600, env=go_env())
        if r.returncode != 0:
            failed.append(f"go test of the packages this run wrote or restored ({', '.join(test_pkgs)}): {_tail(r)}")
    for hid, gate in p.gates:
        bad = run_gate(root, slug, p, gate)
        if bad:
            failed.append(f"gate for {hid}: {bad}")
    if p.floor_raises:
        r = subprocess.run([sys.executable, "-I", str(tools / "check_security_gate.py"), "--slug", slug,
                            "--base", p.base, "--require-scanners"], cwd=root, capture_output=True, text=True,
                           timeout=3600, env=gate_env())
        if r.returncode != 0:
            failed.append(f"check_security_gate.py --slug {slug} --require-scanners (after raising "
                          f"{', '.join(m for m, _, _ in p.floor_raises)}): {_tail(r)}")
    return failed


def cross_vet_targets() -> list[tuple[str, str]]:
    """One release target per release OS (registry.TARGETS order)."""
    seen: dict[str, str] = {}
    for t in registry.TARGETS:
        seen.setdefault(t["goos"], t["goarch"])
    return list(seen.items())


CLASS_SUMMARY = re.compile(r"== class ([\w-]+): (\d+) failing / (\d+) checked")


def run_gate(root: Path, slug: str, p: Plan, gate: dict) -> str | None:
    kind = gate.get("kind")
    tools = root / "tools" / "maintainer"
    if kind == "check":
        argv = [a.replace("{slug}", slug) for a in gate["argv"]]
        r = subprocess.run([sys.executable, "-I", str(tools / argv[0]), *argv[1:]], cwd=root,
                           capture_output=True, text=True, timeout=3600, env=gate_env())
        return None if r.returncode == 0 else f"{' '.join(argv)}: {_tail(r)}"
    if kind == "class":
        r = subprocess.run([sys.executable, "-I", str(tools / "class_harness.py"), "--slug", slug,
                            "--class", gate["class"]], cwd=root, capture_output=True, text=True, timeout=3600, env=gate_env())
        m = CLASS_SUMMARY.search(r.stdout)
        if r.returncode != 0 or not m or m.group(2) != "0" or m.group(3) != "1":
            return f"class_harness.py --class {gate['class']}: {_tail(r)}"
        return None
    if kind in ("go_test", "proof_test"):
        names = gate["tests"]
        overlay_args: list[str] = []
        tmp = None
        if kind == "proof_test":
            prefix = env_prefix(p)
            if prefix is None:
                return "cannot read this connector's environment prefix from internal/config/config.go"
            tmp = Path(tempfile.mkdtemp(prefix="replay-proof-"))
            src = tmp / "proof_test.go"
            src.write_text(render(gate["template"], PREFIX_=prefix + "_", MODULE=p.module), encoding="utf-8")
            ov = tmp / "overlay.json"
            target = p.cli / gate["pkg"] / "zz_replay_handfixes_proof_test.go"
            ov.write_text(json.dumps({"Replace": {str(target): str(src)}}), encoding="utf-8")
            overlay_args = [f"-overlay={ov}"]
            pkg = "./" + gate["pkg"] + "/"
        else:
            pkg = gate["pkg"]
        try:
            r = subprocess.run(["go", "test", *overlay_args, pkg, "-run", "^(" + "|".join(names) + ")$",
                                "-count=1", "-v"], cwd=p.cli, capture_output=True, text=True, timeout=1800,
                               env=go_env())
        finally:
            if tmp:
                shutil.rmtree(tmp, ignore_errors=True)
        missing = [n for n in names if f"--- PASS: {n} " not in r.stdout]
        if r.returncode != 0 or missing:
            return f"go test {pkg} {', '.join(missing) or ''} did not pass: {_tail(r)}"
        return None
    return f"unknown gate kind {kind!r}"


def env_prefix(p: Plan) -> str | None:
    s = p.read("cli/internal/config/config.go") or ""
    m = re.search(r'os\.Getenv\("([A-Z0-9_]+)_CLIENT_SECRET"\)', s) or re.search(r'"([A-Z0-9_]+)_CONFIG"', s)
    return m.group(1) if m else None


_PROVER = [run_proofs]


def list_outputs(root: Path, slug: str, base: str = "HEAD") -> list[str]:
    if not SLUG.fullmatch(slug):
        raise SystemExit(f"replay_handfixes: {slug!r} is not a connector slug")
    registry, err = chf.load_registry(REGISTRY)
    if err:
        raise SystemExit(f"replay_handfixes: {err}")
    p = plan_connector(root, slug, base, registry)
    skill = root / "skills" / slug
    out = {f"skills/{slug}/{r}" for r in p.texts if p.texts[r] != (p.orig.get(r) if (skill / r).exists() else None)}
    out |= {f"skills/{slug}/{r}" for r in p.deleted}
    if p.floor_raises:
        out |= {f"skills/{slug}/cli/go.mod", f"skills/{slug}/cli/go.sum"}
    return sorted(out)


# --------------------------------------------------------------------------- #
# Self-test (fixtures; no build, no network).
# --------------------------------------------------------------------------- #

def self_test() -> int:
    from replay_handfixes_selftest import run  # noqa: E402  kept apart: it is long
    return run(sys.modules[__name__])


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description="Retire or re-apply the fleet-wide hand-fixes after a reprint.")
    ap.add_argument("--slug", action="append", help="connector to process (repeatable)")
    ap.add_argument("--check", action="store_true", help="report what an apply would change; change nothing")
    ap.add_argument("--list-outputs", action="store_true",
                    help="print every repo path an apply would write for --slug (one per line); change nothing")
    ap.add_argument("--base", default="HEAD",
                    help="revision the pre-reprint hand-written files are restored from (default HEAD)")
    ap.add_argument("--self-test", action="store_true", help="prove the tool both ways on fixtures")
    ap.add_argument("--root", default=str(ROOT), help=argparse.SUPPRESS)
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if not args.slug:
        ap.error("pass --slug <slug> or --self-test")
    root = Path(args.root)
    rc = 0
    for slug in args.slug:
        if args.list_outputs:
            for path in list_outputs(root, slug, args.base):
                print(path)
            continue
        rc |= run_slug(root, slug, args.check, args.base)
    return rc


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
