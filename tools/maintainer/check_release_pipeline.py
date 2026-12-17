#!/usr/bin/env python3
"""Refuse to endorse a release tag at a commit whose release.yml still seals first.

Why this gate exists
--------------------
A tag push runs `.github/workflows/release.yml` **as it exists at the tagged
commit**, not as it exists on the default branch. That single fact makes a
printed `git tag <tag> <sha>` command dangerous in a way no amount of prose in
the operator's terminal can fix: paste a tag command that names a commit from
before the draft-then-seal pipeline landed and GitHub runs the OLD publish-first
workflow. Under the repository's immutable releases that means

  * the release is published before any asset exists, so it is sealed empty;
  * all six build jobs then fail with
    `HTTP 422: Cannot upload assets to an immutable release`;
  * the release object is unrepairable, and the version number is spent.

Twenty staged tags pasted at a pre-fix SHA is twenty sealed empty releases. So
the check has to be MECHANICAL and it has to run at the moment the tag command
is produced. `tools/maintainer/release_batch.sh` calls this before it stamps
anything and again before it prints a single tag line, and refuses to print tag
commands for a SHA this script rejects.

Why a content probe and not `git merge-base --is-ancestor <fix-sha> <target>`
-----------------------------------------------------------------------------
Ancestry against a hardcoded "the commit that fixed it" SHA is the obvious
mechanical check, and it was rejected for three reasons:

  1. It measures a proxy, not the property. Ancestry answers "did this history
     pass through that commit", not "does THIS commit's release.yml assemble
     into a draft and seal last". A later commit that REVERTS the pipeline is
     still a descendant, so ancestry would endorse it. This script reads the
     very bytes GitHub will execute at that SHA.
  2. A pinned SHA does not survive the merge. A squash merge (or a rebase, or a
     re-cut branch) gives main a commit that is not a descendant of the branch
     SHA anyone would have hardcoded, so the pin would false-RED every release
     until somebody edited it, and the natural fix under time pressure is to
     delete the check.
  3. A marker file rots silently. A `.release-pipeline-v2` marker copied forward
     while the workflow regresses is a green light over a broken pipeline.

How this probe cannot silently rot
----------------------------------
Two directions, both mechanical:

  * It cannot pass a regressed pipeline, because the requirements below are read
    out of the workflow text at the SHA being tagged. There is no cached verdict,
    no marker, and no second source to drift from.
  * It cannot quietly stop matching the pipeline, because `--self-test` asserts
    the repository's OWN `.github/workflows/release.yml` satisfies every
    requirement, and ci.yml runs that self-test on every pull request. Rename the
    `publish` job, drop the completeness gate, restructure the graph: CI goes red
    on the same PR that did it, and the probe and the pipeline get updated
    together or not at all. The requirements are matched structurally (the job
    that seals, the jobs it transitively needs) rather than by job NAME, so
    ordinary refactoring does not trip it.

What "contains the draft-then-seal pipeline" means, mechanically
----------------------------------------------------------------
Seven requirements, all read from the workflow at the target commit:

  R1 CREATE-IS-DRAFT   every `gh release create` carries `--draft`, and there is
                       at least one. This is the requirement the old
                       publish-first workflow fails.
  R2 ONE-SEAL          exactly one job seals the release
                       (`gh release edit ... --draft=false`).
  R3 SEAL-NEEDS-UPLOADS
                       every job that runs `gh release upload` is a transitive
                       `needs:` ancestor of the sealing job, so no asset can
                       still be in flight when the release goes immutable.
  R4 GATE-BEFORE-SEAL  the sealing job runs check_release_assets.py --with-mcpb,
                       and runs it BEFORE the line that seals.
  R5 BUNDLE-IN-CONTRACT
                       one of those uploaders attaches the MCPB bundle, matched
                       on the registry-owned MCPB_ASSET variable or the .mcpb
                       extension, so the bundle is inside the sealing contract
                       rather than chasing a release that is already immutable.
  R6 WINDOWS-SMOKE-BEFORE-SEAL
                       a job in the sealing job's `needs:` closure runs the
                       release's Windows binaries on a Windows runner, so a
                       connector that compiles for Windows but cannot run there
                       is caught while the release is still a mutable draft.
                       Either the job calls .github/workflows/windows-smoke.yml
                       with `source: draft` and THAT file, read at the same
                       commit, has a windows runner job that invokes
                       windows_smoke.ps1; or the job is itself such a windows
                       runner job. Neither may carry `continue-on-error: true`,
                       which would let a failed smoke count as a pass. Most
                       MSPs run these connectors on Windows; before this
                       nothing executed a Windows binary before the seal.
  R7 ATTEST-BEFORE-SEAL
                       a job in the sealing job's `needs:` closure (or the
                       sealing job itself, before the seal line) runs
                       actions/attest-build-provenance (or actions/attest) with
                       job-level `id-token: write` and `attestations: write`;
                       the step has no `if:` and nothing tolerates its failure;
                       it attests `<dir>/*` where the job downloaded the draft
                       unfiltered into <dir> and removed only .sha256 sidecars;
                       and every uploader is that job or one it transitively
                       needs, so the attestation covers the final bytes of
                       every asset. A release sealed
                       without it fails `gh attestation verify` for every user,
                       forever, because the release can no longer change.

Reaching the HAND-TAGGING path, which is where the damage happens
----------------------------------------------------------------
Wiring this into `release_batch.sh` is not enough, and the reason is concrete.
`release_batch.sh` runs `release.py`, which BUMPS. Once a wave's version stamps
are already on main - as the staged 20-connector wave's are - that script will
never run for them again, so its endorsement never reaches the operator who is
about to type `git tag`. That is not hypothetical: `xero-v0.1.3` was hand-tagged
twice in one day at two commits this probe refuses.

So the probe is also callable AT the tagging moment, and the tagging moment is
the only place it can help:

    python3 tools/maintainer/check_release_pipeline.py --tag <tag> --sha <sha>

Three surfaces carry that form, deliberately layered rather than relying on any
one of them:

  1. It is COMPOSABLE, so every printed tag command is self-gating. Everything
     that hands an operator something to paste - `release_batch.sh`'s epilogue,
     `check_pinned_artifacts.py`'s reminders - now prints

         python3 .../check_release_pipeline.py --tag T --sha S && git tag T S && git push origin T

     The `&&` is the point: the probe runs at PASTE time, not at print time, so
     a command pulled out of a week-old scrollback still refuses a bad SHA.
     `release.py`, which cannot know a SHA because nothing is pushed when it
     runs, no longer prints a runnable tag command at all.
  2. A `pre-push` hook sample (`tools/maintainer/hooks/pre-push`) refuses any
     `refs/tags/<slug>-v<x.y.z>` push whose target commit this probe refuses.
     Belt, not braces: an uninstalled hook protects nobody, which is exactly why
     it is the second layer and not the first.
  3. It is documented where someone about to tag is already reading
     (`tools/maintainer/README.md`, "Cutting a release tag").

What `--tag` adds on top of the workflow probe
----------------------------------------------
  TAG-SHAPE      the tag parses as `<slug>-v<major>.<minor>.<patch>`.
  TAG-BURNED     the version number is not RETIRED in
                 `tools/maintainer/burned_versions.json`. A destroyed release
                 frees its git tag but not its release NAME, so re-cutting a
                 burned number is untested at best (this is why xero shipped as
                 0.1.4, not a second 0.1.3).
  TAG-EXISTS     the tag is not already cut, locally or on origin.
  VERSION-AT-SHA `skills/<slug>/manifest.json` AT THAT COMMIT carries exactly
                 the version the tag names. This is what catches tagging a
                 staged wave at a commit that predates - or postdates - its own
                 version stamp, where the release's binaries, manifest and tag
                 would disagree.

Usage
-----
    python3 tools/maintainer/check_release_pipeline.py --sha <rev> [--repo <path>]
    python3 tools/maintainer/check_release_pipeline.py --tag <tag> --sha <rev>
    python3 tools/maintainer/check_release_pipeline.py --file <path>
    python3 tools/maintainer/check_release_pipeline.py --self-test

Exit 0 when the commit is safe to tag, 1 when it is not (with the failing
requirement named and the consequence spelled out). `--sha` reads no network;
`--tag` consults `git ls-remote` for tag existence and degrades to a NOTE when
the network is unavailable, never to a refusal.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

WORKFLOW = ".github/workflows/release.yml"
REGISTRY = "tools/maintainer/skills.json"
BURNED_LEDGER = Path(__file__).resolve().parent / "burned_versions.json"

# A release tag: "<slug>-v<major>.<minor>.<patch>". The slug alphabet matches
# registry.py's SLUG_RE and check_pinned_artifacts.py's TAG_RE, and it is
# anchored with \Z rather than $ so a trailing newline cannot smuggle a second
# line past it (the anchor lesson registry.py's self-test records).
TAG_RE = re.compile(r"\A(?P<slug>[a-z0-9][a-z0-9.-]*)-v(?P<version>\d+\.\d+\.\d+)\Z")

# The literal command fragments the requirements are expressed in. Each is text
# GitHub itself will run, so there is no second definition to drift from.
CREATE = "gh release create"
UPLOAD = "gh release upload"
SEAL = "--draft=false"
SEAL_CMD = "gh release edit"
GATE = "check_release_assets.py"
GATE_FLAG = "--with-mcpb"
# Either the registry-owned variable that carries the bundle filename, or the
# extension itself. Matching only the variable name would refuse a pipeline that
# is correct but spells the name differently - which is exactly what the first
# commit of this very branch did (it uploaded "mcpb-build/${slug}-mcp.mcpb"),
# and refusing that would have been a false-RED.
BUNDLE_MARKERS = ("MCPB_ASSET", ".mcpb")
# The Windows smoke, either as the reusable workflow (matched on the `uses:`
# line that calls it) or as an inline job that runs the script on a Windows
# runner. The script alone is not enough: on a Linux runner it would execute
# nothing Windows-shaped, so the inline form also needs a windows `runs-on`.
WINDOWS_SMOKE_WORKFLOW = ".github/workflows/windows-smoke.yml"
WINDOWS_SMOKE_SCRIPT = "windows_smoke.ps1"
# An INVOCATION of the script (powershell -File <path> or & <path>), not a
# line that merely names it, such as `echo windows_smoke.ps1`.
_SMOKE_INVOCATION = re.compile(
    r"(?:-File\s+|&\s*)['\"]?[^\s'\"]*" + re.escape(WINDOWS_SMOKE_SCRIPT), re.IGNORECASE)
# A step that runs GitHub's attestation action (the build-provenance wrapper or
# the action it wraps), pinned by tag or SHA. Matched on the `uses:` key, so a
# `run: echo actions/attest-build-provenance` names it without running it.
_ATTEST_STEP = re.compile(
    r"^\s*(?:-\s+)?uses:\s*['\"]?actions/attest(?:-build-provenance)?@", re.IGNORECASE)
ATTEST_PERMISSIONS = ("id-token", "attestations")
# GitHub's status functions, matched case-insensitively as GitHub does.
_STATUS_FN = re.compile(r"\b(?:always|failure|cancelled|success)\s*\(", re.IGNORECASE)


def _top_level_conjuncts(expr: str) -> list[str]:
    """Split an expression at the && outside any parentheses or 'string'.

    A success() inside a group (`!(a && success())`) stays part of that group,
    so it is never mistaken for a standalone conjunct. Unbalanced parentheses
    or an unclosed string return the whole expression, which nothing exempts.
    """
    out, depth, quote, start, i = [], 0, False, 0, 0
    while i < len(expr):
        ch = expr[i]
        if quote:
            if ch == "'":
                if expr[i + 1:i + 2] == "'":
                    i += 1  # '' is an escaped quote inside a string literal
                else:
                    quote = False
        elif ch == "'":
            quote = True
        elif ch == "(":
            depth += 1
        elif ch == ")":
            depth -= 1
            if depth < 0:
                return [expr]
        elif depth == 0 and expr.startswith("&&", i):
            out.append(expr[start:i].strip())
            start = i + 2
            i += 1
        i += 1
    if quote or depth:
        return [expr]
    return out + [expr[start:].strip()]


# GitHub's skip instructions. A push whose head commit carries one runs no
# `on: push` workflow, and a tag push is a push: the catalog bot marks its
# derived-files commits [skip ci], so a tag on one may never run release.yml.
SKIP_CI_RE = re.compile(
    r"\[(?:skip ci|ci skip|no ci|skip actions|actions skip)\]|^skip-checks: ?true\s*$",
    re.IGNORECASE | re.MULTILINE)


class ProbeError(Exception):
    """The workflow could not be read at all - refuse, never assume."""


# --------------------------------------------------------------------------
# A dependency-free reader for the one thing this probe needs out of the YAML:
# the top-level `jobs:` mapping, each job's `needs:`, and each job's executable
# text with comment-only lines removed. PyYAML is deliberately not imported -
# this script has to run on a maintainer's bare system python3 during a release,
# and a missing third-party module at that moment is a worse failure than the
# one it would prevent.
# --------------------------------------------------------------------------
def _code_lines(block: str) -> list[str]:
    """The block's lines with comment-only lines dropped.

    Comments in release.yml quote the very commands this probe matches on
    ("Cannot upload assets to an immutable release", and so on), so matching raw
    text would let a comment satisfy a requirement. Only lines GitHub actually
    executes count.
    """
    return [_KEY_SPACING.sub(r"\1\2:", ln) for ln in block.splitlines()
            if ln.strip() and not ln.lstrip().startswith("#")]


# `if :`, `"if":` and `'if' :` are the same YAML key as `if:`. Every requirement
# matches keys as `key:`, so the other spellings are rewritten to it first;
# otherwise a respaced or quoted key would hide from the probe while GitHub
# still obeys it.
_KEY_SPACING = re.compile(r"""^(\s*(?:-\s+)?)["']?([A-Za-z_][A-Za-z0-9_-]*)["']?\s*:(?=\s|$)""")


def workflow_jobs(text: str) -> dict[str, str]:
    """{job id: job body} for the top-level `jobs:` mapping."""
    lines = text.splitlines()
    start = None
    for i, ln in enumerate(lines):
        if re.match(r"^jobs:\s*(#.*)?$", ln):
            start = i + 1
            break
    if start is None:
        return {}
    jobs: dict[str, str] = {}
    current: str | None = None
    buf: list[str] = []
    for ln in lines[start:]:
        if not ln.strip():
            if current is not None:
                buf.append(ln)
            continue
        indent = len(ln) - len(ln.lstrip())
        if indent == 0:
            break  # a new top-level key ends the jobs mapping
        m = re.match(r"^  ([A-Za-z0-9_-]+):\s*(#.*)?$", ln)
        if m and indent == 2:
            if current is not None:
                jobs[current] = "\n".join(buf)
            current, buf = m.group(1), []
            continue
        if current is not None:
            buf.append(ln)
    if current is not None:
        jobs[current] = "\n".join(buf)
    return jobs


def job_needs(body: str) -> set[str]:
    """The `needs:` of one job, in either the inline-list or scalar form."""
    out: set[str] = set()
    for ln in _code_lines(body):
        m = re.match(r"^\s{4}needs:\s*(.+?)\s*$", ln)
        if not m:
            continue
        value = m.group(1)
        if value.startswith("["):
            value = value.strip("[]")
            out.update(v.strip().strip("'\"") for v in value.split(",") if v.strip())
        else:
            out.add(value.strip().strip("'\""))
    return {n for n in out if n}


def transitive_needs(job: str, jobs: dict[str, str]) -> set[str]:
    """Every job that must finish before `job` starts."""
    seen: set[str] = set()
    stack = list(job_needs(jobs.get(job, "")))
    while stack:
        nxt = stack.pop()
        if nxt in seen or nxt not in jobs:
            continue
        seen.add(nxt)
        stack.extend(job_needs(jobs[nxt]))
    return seen


# --------------------------------------------------------------------------
# The requirements.
# --------------------------------------------------------------------------
def _swallows(line: str) -> bool:
    """A `continue-on-error:` that is not literally false. An expression such
    as `${{ true }}` cannot be evaluated here, so it counts as swallowing."""
    m = re.match(r"^\s*(?:-\s+)?continue-on-error:\s*(.*?)\s*$", line, re.IGNORECASE)
    return bool(m) and m.group(1).strip("'\"").lower() != "false"


def smoke_job_runs_on_windows(lines: list[str]) -> bool:
    """One job's code lines: a windows runner that invokes the smoke script,
    with no `continue-on-error: true` to turn a failure into a pass."""
    on_windows = any(re.match(r"^\s{4}runs-on:.*windows", ln, re.IGNORECASE) for ln in lines)
    invokes = any(_SMOKE_INVOCATION.search(ln) for ln in lines)
    swallows = any(_swallows(ln) for ln in lines)
    return on_windows and invokes and not swallows


def job_grants_write(lines: list[str], scope: str) -> bool:
    """The job's own `permissions:` sets `scope: write`, in block form, inline
    `{a: write, b: write}` form, or as `write-all`."""
    in_block = False
    for ln in lines:
        m = re.match(r"^\s{4}permissions:\s*(.*?)\s*$", ln)
        if m:
            value = m.group(1).strip("'\"")
            if value == "write-all":
                return True
            if value.startswith("{"):
                pairs = dict(re.findall(r"([A-Za-z-]+)\s*:\s*['\"]?(\w+)", value))
                return pairs.get(scope) == "write"
            in_block = not value
            continue
        if in_block:
            if not re.match(r"^\s{6}", ln):
                in_block = False
                continue
            m = re.match(r"^\s{6}([A-Za-z-]+):\s*['\"]?(\w+)", ln)
            if m and m.group(1) == scope and m.group(2) == "write":
                return True
    return False


def job_steps(lines: list[str]) -> list[tuple[int, list[str]]]:
    """[(index of the step's first line in `lines`, the step's lines)] for the
    job's `steps:` list. A step starts at a `      - ` item."""
    steps: list[tuple[int, list[str]]] = []
    in_steps = False
    for i, ln in enumerate(lines):
        if re.match(r"^\s{4}steps:\s*$", ln):
            in_steps = True
            continue
        if in_steps and re.match(r"^\s{4}\S", ln):
            in_steps = False
        if not in_steps:
            continue
        if re.match(r"^\s{6}-\s", ln):
            steps.append((i, [ln]))
        elif steps:
            steps[-1][1].append(ln)
    return steps


def _step_key(step: list[str], key: str) -> str | None:
    """The value of a step-level key (`- key:` or the step's own indent)."""
    for ln in step:
        m = re.match(r"^\s{6}(?:-\s+|\s\s)" + re.escape(key) + r":\s*(.*?)\s*$", ln)
        if m:
            return m.group(1)
    return None


def _spans_lines(step: list[str], key: str) -> bool:
    """The step-level `key` has a plain value that YAML continues onto the next,
    deeper line (`run: download` then `  --pattern x`). A line reader sees only
    the first line, so such a value is refused, never read."""
    for i, ln in enumerate(step):
        m = re.match(r"^(\s{6}(?:-\s+|\s\s))" + re.escape(key) + r":\s*(.*?)\s*$", ln)
        if not m:
            continue
        if m.group(2)[:1] in ("|", ">"):
            return False  # block scalars are handled by their own rule
        nxt = step[i + 1] if i + 1 < len(step) else ""
        return bool(nxt) and len(nxt) - len(nxt.lstrip()) > len(m.group(1)) and not _STEP_KEY.match(nxt)
    return False


def _step_commands(step: list[str]) -> list[str]:
    """The shell commands a step's `run:` executes, one per entry: block
    scalars unfolded, backslash continuations joined, split on `;` only,
    whitespace collapsed. `&&`, `||` and `&` are NOT separators: each changes
    whether a failure stops the step (`download || true`, or `download && x`
    followed by more lines under `bash -e`), so a fragment carrying one matches
    no allowed shape and is refused. Naive about quoting on purpose: a split
    inside a quoted string yields a fragment no allowed shape matches."""
    script: list[str] = []
    for i, ln in enumerate(step):
        m = re.match(r"^(\s{6}(?:-\s+|\s\s))run:\s*(.*?)\s*$", ln)
        if not m:
            continue
        value = m.group(2)
        if _spans_lines(step, "run"):
            return [f"<multi-line plain run: {value}>"]
        if value[:1] == ">":
            # A folded scalar joins its lines into ONE command, so per-line
            # reading would see commands bash never runs. Refused.
            return [f"<folded run: {value}>"]
        if value[:1] == "|":
            key_indent = len(m.group(1))
            for body in step[i + 1:]:
                if len(body) - len(body.lstrip()) <= key_indent:
                    break
                script.append(body.strip())
        else:
            script.append(value)
        break
    logical, buf = [], ""
    for ln in script:
        if ln.endswith("\\"):
            buf += ln[:-1] + " "
            continue
        logical.append(buf + ln)
        buf = ""
    if buf:
        logical.append(buf)
    out = []
    for ln in logical:
        for part in ln.split(";"):
            part = " ".join(part.split())
            if part:
                out.append(part)
    return out


_STEP_KEY = re.compile(r"^\s{6}(?:-\s+|\s\s)([^\s:#][^:\s]*):(?:\s|$)")


def _step_shape(step: list[str], keys: set[str], with_keys: set[str]) -> str | None:
    """Why a step is not a plain block-form step using only `keys` (and, under
    `with:`, only `with_keys`, one scalar each), or None. Every key outside the
    list is refused rather than read: `if:`, `continue-on-error:`, `env:`,
    `path:` on a checkout, a custom `predicate*` on the attest action, and any
    key added later all change what the step does in ways R7 cannot vouch for."""
    if not re.match(r"^\s{6}-\s+[A-Za-z_][A-Za-z0-9_-]*:(?:\s|$)", step[0]):
        return "is not a plain block-form step"
    if any("<<:" in ln or re.search(r"(?:^|\s)[&*][A-Za-z0-9_-]+(?:\s|$)", ln) for ln in step):
        return "uses a YAML anchor, alias or merge key"
    found = [m.group(1) for ln in step if (m := _STEP_KEY.match(ln))]
    extra = sorted(set(found) - keys)
    if extra or len(found) != len(set(found)):
        return f"sets {', '.join(extra) or 'a key twice'}, outside the keys R7 accepts ({', '.join(sorted(keys))})"
    if "with" not in found:
        return None
    if _step_key(step, "with"):
        return "uses an inline `with:` mapping"
    under = False
    for ln in step:
        if _STEP_KEY.match(ln):
            under = _STEP_KEY.match(ln).group(1) == "with"
            continue
        if not under:
            continue
        m = re.match(r"^\s{10}([A-Za-z_][A-Za-z0-9_-]*):\s*(.*?)\s*$", ln)
        if not m or m.group(1) not in with_keys or m.group(2)[:1] in ("|", ">", "{", "["):
            return f"passes `with:` input {ln.strip()!r}, outside the inputs R7 accepts ({', '.join(sorted(with_keys))})"
    return None


def _download_shape(subject_dir: str) -> re.Pattern:
    """The one draft download R7 accepts: every asset of THIS tag into the
    attested directory, no filter."""
    return re.compile(r'gh release download "\$TAG" (?:--dir|-D) ' + re.escape(subject_dir)
                      + r"(?: --clobber)?")


def _allowed_before_attest(subject_dir: str) -> list[re.Pattern]:
    d = re.escape(subject_dir)
    return [
        re.compile(r"set -[eux]+(?: -o pipefail)?|set -[eux]*o pipefail"),
        re.compile(rf"mkdir -p {d}"),
        re.compile(rf"cd {d}"),
        _download_shape(subject_dir),
        re.compile(r'gh release view "\$TAG" --json assets \| python3 '
                   r'tools/maintainer/check_release_assets\.py --tag "\$TAG" --with-mcpb'),
        re.compile(r"shasum -a 256 -c(?: --)? \*\.sha256"),
        re.compile(r"rm -f(?: --)? \*\.sha256"),
        re.compile(r"ls(?: -[A-Za-z]+)?"),
    ]


def attest_problem(lines: list[str], steps: list[tuple[int, list[str]]],
                   attest_index: int, top_env: dict[str, str]) -> str | None:
    """Why the attest step `steps[attest_index]` does not attest exactly the
    release this run seals, or None.

    R7 accepts ONE canonical shape and nothing else, because every looser
    reading of it was bypassable (codex rounds 1-2: a skipped step, a narrowed
    glob, a respaced `if :`, a filter on a continuation line, the whole download
    moved after the attestation). The shape: before the attest step, the job
    runs only actions/checkout and shell commands from a short allow-list, one
    of which downloads every asset of "$TAG" into <dir>, unfiltered, before any
    `cd` in its step; the only removal is of .sha256 sidecars; the attest step
    attests `<dir>/*`, has no `if:` and no anchors, and neither it nor the job
    tolerates failure; TAG is the pushed tag and nothing retargets the repo,
    shell or working directory; the job uploads nothing. A correct pipeline in
    another shape is refused: the gate stays satisfiable (release.yml is
    exactly this shape, and the self-test pins it), it just is not lenient.

    Threat model: an honest edit to release.yml that would stop attesting
    every shipped byte before the seal. Not a writer crafting YAML to fool a
    line reader: anyone who can do that can also edit this probe, push a tag,
    or replace a draft asset, and no static check closes that. Unknown shapes
    are refused, which keeps an honest edit from passing by accident.
    """
    step = steps[attest_index][1]
    if any("<<:" in ln or re.search(r"(?:^|\s)[&*][A-Za-z0-9_-]+(?:\s|$)", ln) for ln in step):
        return "the attest step uses a YAML anchor, alias or merge key, which the probe cannot read"
    shape = _step_shape(step, {"name", "uses", "with"}, {"subject-path"})
    if shape:
        return f"the attest step {shape}"
    if _step_key(step, "if") is not None:
        return "the attest step carries an `if:`, so it can be skipped while the job succeeds"
    coe = _step_key(step, "continue-on-error")
    if coe is not None and _swallows(f"continue-on-error: {coe}"):
        return "the attest step carries `continue-on-error`, so a failed attestation still seals"
    if any(re.match(r"^\s{4}continue-on-error:", ln) and _swallows(ln) for ln in lines):
        return "the attesting job carries `continue-on-error`, so a failed attestation still seals"
    if any(UPLOAD in ln for ln in lines):
        return "the attesting job also uploads, so an asset can change after it was attested"
    if any(re.match(r"^\s{4}defaults:", ln) or re.search(r"^\s+(?:-\s+)?(?:working-directory|shell):", ln)
           for ln in lines):
        return "the attesting job overrides the shell or working directory, which moves what it downloads"
    if any(re.match(r"^\s+(?:-\s+)?env:\s*\S", ln) for ln in lines):
        return "the attesting job uses an inline `env:` mapping, which the probe cannot read for TAG or GH_REPO"
    if any(re.match(r"^\s+(?:-\s+)?(?:GH_REPO|GH_HOST):", ln) for ln in lines):
        return "the attesting job sets GH_REPO or GH_HOST, so it could download another repository's release"
    if top_env.get("<inline>") or top_env.get("GH_REPO", "${{ github.repository }}") != "${{ github.repository }}" \
            or "GH_HOST" in top_env or "TAG" in top_env:
        return "the workflow env retargets GH_REPO or GH_HOST, so the download may not be this repository's"
    job_tag = [ln for ln in lines if re.match(r"^\s{6}TAG:", ln)]
    if [ln.split(":", 1)[1].strip() for ln in job_tag] != ["${{ github.ref_name }}"]:
        return "the attesting job's env does not set TAG to ${{ github.ref_name }}, the tag being sealed"
    if any(re.match(r"^\s{10}TAG:", ln) for _at, st in steps for ln in st):
        return "a step overrides TAG, so it could download a different release"

    subject = None
    for ln in step:
        m = re.match(r"^\s{10}subject-path:\s*['\"]?([^'\"\s]*)['\"]?\s*$", ln)
        if m:
            subject = m.group(1)
    m = re.match(r"^([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*)/\*$", subject or "")
    if not m:
        return (f"the attest step's subject-path is {subject!r}, not `<dir>/*`, so it cannot "
                "be shown to cover every asset")
    subject_dir = m.group(1)
    allowed = _allowed_before_attest(subject_dir)
    download = _download_shape(subject_dir)
    downloaded = False
    for _at, st in steps[:attest_index]:
        uses = _step_key(st, "uses")
        if uses is not None:
            if not re.match(r"['\"]?actions/checkout@", uses):
                return f"a step before the attestation runs {uses!r}, which could change the subjects"
            shape = _step_shape(st, {"name", "uses", "with"}, {"persist-credentials"})
            if shape:
                return f"a checkout before the attestation {shape}"
            if downloaded:
                return "a checkout runs after the download, and a checkout can clean the downloaded subjects"
            continue
        shape = _step_shape(st, {"name", "run"}, set())
        if shape:
            return f"a step before the attestation {shape}"
        cd_seen = False
        for cmd in _step_commands(st):
            if not any(a.fullmatch(cmd) for a in allowed):
                return f"a step before the attestation runs {cmd!r}, outside the shapes R7 can vouch for"
            if download.fullmatch(cmd) and not cd_seen:
                downloaded = True
            cd_seen = cd_seen or cmd.startswith("cd ")
    if not downloaded:
        return (f"no step before the attestation runs `gh release download \"$TAG\" --dir "
                f"{subject_dir}` (unfiltered, before any `cd`), so the attested directory is not "
                "shown to hold the whole release")
    return None


def top_level_env(text: str) -> dict[str, str]:
    """The workflow-level `env:` mapping (2-space keys under a column-0 env:),
    read through the same key normalisation as the jobs, so `"env":`,
    `env :` and a quoted `"GH_REPO":` are the keys GitHub sees. A flow mapping,
    a merge key or any other line it cannot read as `KEY: value` is recorded
    under "<inline>", which R7 refuses rather than guesses at."""
    env: dict[str, str] = {}
    inside = block = False
    for ln in _code_lines(text):
        if re.match(r"^env:\s*$", ln):
            inside = True
            continue
        if re.match(r"^env:\s*\S", ln):
            env["<inline>"] = ln  # a flow mapping: refused, never parsed
            continue
        if re.match(r"^defaults:", ln):
            env["<inline>"] = ln  # a workflow-level shell or directory: refused
            continue
        if inside:
            if not ln.startswith(" "):
                inside = False
                continue
            m = re.match(r"^  ([A-Za-z_][A-Za-z0-9_]*):\s*(.*?)\s*$", ln)
            if m:
                env[m.group(1)] = m.group(2).strip("'\"")
                block = m.group(2)[:1] in ("|", ">")
            elif not (block and ln.startswith("   ")):
                env["<inline>"] = ln  # 4-space keys, merge keys: refused, not guessed
    return env


def evaluate(text: str, smoke_text: str | None = None) -> list[tuple[str, str]]:
    """[(requirement id, why it failed)] - empty means safe to tag.

    `smoke_text` is .github/workflows/windows-smoke.yml as it exists beside
    `text` (at the same commit), or None when that file does not exist there.
    """
    jobs = workflow_jobs(text)
    failures: list[tuple[str, str]] = []
    if not jobs:
        return [("PARSE", f"no top-level `jobs:` mapping found in {WORKFLOW}")]

    code = {name: _code_lines(body) for name, body in jobs.items()}

    # R1 - every release creation is a DRAFT creation.
    creates = [ln for lns in code.values() for ln in lns if CREATE in ln]
    if not creates:
        failures.append(("CREATE-IS-DRAFT", f"no `{CREATE}` anywhere in {WORKFLOW}"))
    else:
        undrafted = [ln.strip() for ln in creates if "--draft" not in ln]
        if undrafted:
            failures.append((
                "CREATE-IS-DRAFT",
                f"`{CREATE}` without --draft: {undrafted[0]!r}. This publishes the "
                "release before any asset is uploaded, and an immutable release "
                "rejects every upload after that (HTTP 422)",
            ))

    # R2 - exactly one job seals.
    sealers = [n for n, lns in code.items()
               if any(SEAL in ln and SEAL_CMD in ln for ln in lns)]
    if len(sealers) != 1:
        failures.append((
            "ONE-SEAL",
            f"expected exactly one job running `{SEAL_CMD} ... {SEAL}`, found "
            f"{len(sealers)}: {sorted(sealers) or 'none'}. Without a separate "
            "sealing job the release is public from the moment it is created",
        ))
        # R3/R4/R5 are all statements ABOUT the sealing job.
        return failures
    seal_job = sealers[0]

    # R3 - nothing uploads outside the sealing job's dependency closure.
    uploaders = {n for n, lns in code.items() if any(UPLOAD in ln for ln in lns)}
    closure = transitive_needs(seal_job, jobs) | {seal_job}
    stragglers = sorted(uploaders - closure)
    if not uploaders:
        failures.append(("SEAL-NEEDS-UPLOADS", f"no job runs `{UPLOAD}`"))
    elif stragglers:
        failures.append((
            "SEAL-NEEDS-UPLOADS",
            f"job(s) {stragglers} upload assets but are not in the `needs:` "
            f"closure of the sealing job {seal_job!r}, so the release can be "
            "sealed while their uploads are still in flight",
        ))

    # R4 - the completeness gate runs, in the sealing job, BEFORE the seal.
    seal_lines = code[seal_job]
    gate_at = next((i for i, ln in enumerate(seal_lines)
                    if GATE in ln and GATE_FLAG in ln), None)
    seal_at = next((i for i, ln in enumerate(seal_lines)
                    if SEAL in ln and SEAL_CMD in ln), None)
    if gate_at is None:
        failures.append((
            "GATE-BEFORE-SEAL",
            f"the sealing job {seal_job!r} never runs `{GATE} {GATE_FLAG}`, so it "
            "would seal whatever happens to be attached",
        ))
    elif seal_at is not None and gate_at > seal_at:
        failures.append((
            "GATE-BEFORE-SEAL",
            f"the sealing job {seal_job!r} runs `{GATE}` AFTER it seals; the "
            "verdict arrives too late to stop anything",
        ))

    # R5 - the MCPB bundle is attached before the seal, not chasing it after.
    bundlers = {n for n, lns in code.items()
                if any(UPLOAD in ln and any(b in ln for b in BUNDLE_MARKERS)
                       for ln in lns)}
    if not bundlers & closure:
        failures.append((
            "BUNDLE-IN-CONTRACT",
            "no job in the sealing job's `needs:` closure uploads the MCPB "
            f"bundle (`{UPLOAD}` naming one of {list(BUNDLE_MARKERS)}); the "
            "bundle would have to be attached after the release is immutable, "
            "which cannot succeed",
        ))

    # R6 - the Windows binaries run on Windows before the release is sealed.
    callee_jobs = workflow_jobs(smoke_text) if smoke_text else {}
    callee_ok = any(smoke_job_runs_on_windows(_code_lines(body)) for body in callee_jobs.values())
    smokers: set[str] = set()
    near_misses: list[str] = []
    for name in sorted(closure - {seal_job}):
        lines = code[name]
        calls = any(re.match(r"^\s{4}uses:\s*['\"]?\./" + re.escape(WINDOWS_SMOKE_WORKFLOW)
                             + r"['\"]?\s*$", ln) for ln in lines)
        remote = any(re.match(r"^\s{4}uses:\s*\S*" + re.escape(WINDOWS_SMOKE_WORKFLOW), ln)
                     for ln in lines) and not calls
        if remote:
            near_misses.append(f"{name!r} calls a windows-smoke.yml that is not this commit's "
                               f"./{WINDOWS_SMOKE_WORKFLOW}, so what it runs cannot be checked here")
            continue
        if calls:
            draft = any(re.match(r"^\s{6}source:\s*['\"]?draft['\"]?\s*$", ln) for ln in lines)
            swallows = any(_swallows(ln)
                           for ln in lines)
            if not draft:
                near_misses.append(f"{name!r} calls {WINDOWS_SMOKE_WORKFLOW} without `source: draft`, "
                                   "so it would not test the binaries this release is about to seal")
            elif swallows:
                near_misses.append(f"{name!r} carries `continue-on-error: true`, so a failed smoke "
                                   "would still let the seal run")
            elif smoke_text is None:
                near_misses.append(f"{name!r} calls {WINDOWS_SMOKE_WORKFLOW}, which does not exist at "
                                   "this commit")
            elif not callee_ok:
                near_misses.append(f"{WINDOWS_SMOKE_WORKFLOW} has no windows runner job that invokes "
                                   f"{WINDOWS_SMOKE_SCRIPT} (or it carries `continue-on-error: true`)")
            else:
                smokers.add(name)
        elif smoke_job_runs_on_windows(lines):
            smokers.add(name)
    if not smokers:
        detail = "; ".join(near_misses) if near_misses else (
            f"none calls ./{WINDOWS_SMOKE_WORKFLOW} or is a windows runner job invoking "
            f"{WINDOWS_SMOKE_SCRIPT}")
        failures.append((
            "WINDOWS-SMOKE-BEFORE-SEAL",
            f"no job in the `needs:` closure of the sealing job {seal_job!r} runs the "
            f"Windows binaries on Windows ({detail}), so a connector that compiles for "
            "Windows but cannot start there would be sealed that way, permanently",
        ))

    # R7 - build provenance for the final bytes of every asset, before the seal.
    attesters: set[str] = set()
    attest_misses: list[str] = []
    top_env = top_level_env(text)
    # The whole `if:` scalar, folded or literal continuation lines included.
    seal_if, in_if = "", False
    for ln in seal_lines:
        if re.match(r"^\s{4}if:", ln):
            seal_if, in_if = ln, True
        elif in_if and len(ln) - len(ln.lstrip()) > 4:
            seal_if += " " + ln.strip()
        else:
            in_if = False
    # Any status function replaces GitHub's implicit success() guard, and
    # `!success()` is as bad as always(), so none is accepted, except a plain
    # standalone top-level success() conjunct of an &&-only expression, which only
    # restates the implicit guard. Anything else that mentions success() stays
    # refused: `success() == false`, `! success()`, `!(success() && x)`, and
    # any `||` (`success() && a || b` runs b after a failure).
    seal_expr = (seal_if.split(":", 1)[1] if ":" in seal_if else "").strip()
    inner = re.fullmatch(r"\$\{\{(.*)\}\}", seal_expr, re.S)
    seal_expr = (inner.group(1) if inner else seal_expr).strip()
    restated = seal_expr
    # Plain scalars only: a quoted YAML scalar decodes escapes, so it can spell
    # `||` as "\u007c\u007c"; one keeps the strict refusal. (A plain scalar
    # decodes nothing, and 'x' inside it is an expression string literal.)
    quoted = (seal_if.split(":", 1)[1] if ":" in seal_if else "").lstrip()[:1] in ("\"", "'")
    if "||" not in seal_expr and not quoted:
        restated = " && ".join(c for c in _top_level_conjuncts(seal_expr)
                               if not re.fullmatch(r"success\s*\(\s*\)", c, re.IGNORECASE))
    if _STATUS_FN.search(restated):
        attest_misses.append(f"the sealing job's `if:` ({' '.join(seal_if.split())}) can run it "
                             "after a needed job failed or was skipped")
        closure_for_attest: set[str] = set()
    else:
        closure_for_attest = closure
    for name in sorted(closure_for_attest):
        lines = code[name]
        steps = job_steps(lines)
        for index, (at, step) in enumerate(steps):
            if not _ATTEST_STEP.match("uses: " + (_step_key(step, "uses") or "")):
                continue
            missing = [p for p in ATTEST_PERMISSIONS if not job_grants_write(lines, p)]
            problem = attest_problem(lines, steps, index, top_env)
            # Nothing after the attestation may change an asset it attested. The
            # job-wide upload check covers `gh release upload`; an action after
            # the attestation is refused in any job (actions/github-script can
            # replace a release asset through the API with the job's
            # contents: write), so only `run:` steps may follow it.
            later = steps[index + 1:]
            if not problem and any(_step_key(st, "uses") is not None for _a, st in later):
                problem = ("an action runs after the attestation, so it could replace an asset "
                           "after it was attested")
            if missing:
                attest_misses.append(f"{name!r} attests without job-level "
                                     f"{', '.join(p + ': write' for p in missing)}, so it cannot sign")
            elif problem:
                attest_misses.append(f"{name!r}: {problem}")
            elif name == seal_job and (seal_at is None or at > seal_at):
                attest_misses.append(f"{name!r} attests AFTER it seals")
            elif name == seal_job and any(
                    (_step_key(st, "if") or "")[:1] in ("|", ">")  # block scalar: not read, refused
                    or _spans_lines(st, "if")
                    or _STATUS_FN.search(_step_key(st, "if") or "")
                    for _a, st in steps[index + 1:]):
                attest_misses.append(f"{name!r} attests inside the sealing job, and a later step's "
                                     "`if:` uses a status function, so the seal can run after a failed attestation")
            elif name != seal_job and name not in job_needs(jobs[seal_job]):
                # Only a DIRECT need makes the seal's own `if:` decide whether a
                # failed attestation stops it; a job in between could carry
                # `if: always()` and succeed regardless.
                attest_misses.append(f"{name!r} is not a direct `needs:` of the sealing job {seal_job!r}")
            else:
                attesters.add(name)
    covered = set(attesters)
    for name in attesters:
        covered |= transitive_needs(name, jobs)
    uncovered = sorted(uploaders - covered)
    if not attesters:
        detail = "; ".join(attest_misses) if attest_misses else (
            "none runs actions/attest-build-provenance")
        failures.append((
            "ATTEST-BEFORE-SEAL",
            f"no job in the `needs:` closure of the sealing job {seal_job!r} attests the "
            f"release's assets ({detail}), so the release would seal without build "
            "provenance and `gh attestation verify` would refuse every file in it, permanently",
        ))
    elif uncovered:
        failures.append((
            "ATTEST-BEFORE-SEAL",
            f"uploader job(s) {uncovered} are neither an attesting job nor needed by one, so "
            "their assets can be uploaded (or replaced) after the attestation was made and "
            "would ship without provenance",
        ))

    return failures


# --------------------------------------------------------------------------
# Sources.
# --------------------------------------------------------------------------
def workflow_at(rev: str, repo: Path) -> str:
    """release.yml as it exists at `rev` - the copy GitHub would execute."""
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo), "show", f"{rev}:{WORKFLOW}"],
            capture_output=True, text=True, check=False,
        )
    except OSError as exc:  # pragma: no cover - a missing git is not a scenario here
        raise ProbeError(f"could not run git: {exc}") from exc
    if proc.returncode != 0:
        raise ProbeError(
            f"could not read {WORKFLOW} at {rev!r} "
            f"({proc.stderr.strip() or 'unknown git error'}). "
            "A commit whose release workflow cannot be read must never be tagged."
        )
    return proc.stdout


def _git(args: list[str], repo: Path) -> tuple[int, str]:
    """(returncode, stdout) for a git command; a missing git is a non-zero rc."""
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo), *args],
            capture_output=True, text=True, check=False, timeout=20,
        )
    except (OSError, subprocess.SubprocessError) as exc:  # pragma: no cover
        return 1, str(exc)
    return proc.returncode, proc.stdout


def blob_at(rev: str, path: str, repo: Path) -> str | None:
    """One tracked file's contents at `rev`, or None if it is not there."""
    rc, out = _git(["show", f"{rev}:{path}"], repo)
    return out if rc == 0 else None


def commit_message_at(rev: str, repo: Path) -> str | None:
    """The full commit message at `rev`, or None if it cannot be read."""
    rc, out = _git(["log", "-1", "--format=%B", rev], repo)
    return out if rc == 0 else None


def manifest_version_at(rev: str, slug: str, repo: Path) -> str | None:
    """The version `skills/<slug>/manifest.json` carries AT `rev`, or None.

    The slug-to-directory mapping is read from the registry AT THE SAME COMMIT,
    not from the working tree: the question being answered is "what does the
    commit a tag would name actually stamp", so every input has to come from
    that commit or the answer is about some other tree.
    """
    directory = slug
    registry_text = blob_at(rev, REGISTRY, repo)
    if registry_text:
        try:
            entry = json.loads(registry_text).get("skills", {}).get(slug, {})
        except (json.JSONDecodeError, AttributeError):
            entry = {}
        if isinstance(entry, dict) and isinstance(entry.get("source_dir"), str):
            directory = entry["source_dir"]
    manifest = blob_at(rev, f"skills/{directory}/manifest.json", repo)
    if manifest is None:
        return None
    try:
        version = json.loads(manifest).get("version")
    except (json.JSONDecodeError, AttributeError):
        return None
    return version if isinstance(version, str) else None


def local_tag_exists(tag: str, repo: Path) -> bool:
    rc, _ = _git(["rev-parse", "-q", "--verify", f"refs/tags/{tag}"], repo)
    return rc == 0


def remote_tag_exists(tag: str, repo: Path) -> bool | None:
    """True/False if origin could be asked, None if it could not.

    None means "not consulted" and is never treated as a refusal: a DNS blip
    must not stop a release, and a duplicate tag is independently rejected by
    the push itself. The LOCAL check is the one that always runs.
    """
    rc, out = _git(["ls-remote", "--tags", "origin", f"refs/tags/{tag}"], repo)
    if rc != 0:
        return None
    return bool(out.strip())


# --------------------------------------------------------------------------
# Burned version numbers - see tools/maintainer/burned_versions.json.
# --------------------------------------------------------------------------
def load_burned(path: Path = BURNED_LEDGER) -> dict[str, str]:
    """{tag: why} for every version number a destroyed release already spent.

    A missing ledger is an empty ledger (nothing has been burned yet). A
    MALFORMED ledger raises: at tag time the question is "prove this number is
    free", and a file that cannot be parsed proves nothing, so callers fail
    closed rather than reading an unparseable file as "no burns recorded".
    """
    if not path.is_file():
        return {}
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise ProbeError(f"{path} could not be read: {exc}") from exc
    entries = data.get("burned") if isinstance(data, dict) else None
    if not isinstance(entries, list):
        raise ProbeError(f"{path}: expected a top-level 'burned' list")
    out: dict[str, str] = {}
    for i, entry in enumerate(entries):
        if not isinstance(entry, dict):
            raise ProbeError(f"{path}: burned[{i}] is not an object")
        tag, why = entry.get("tag"), entry.get("why")
        if not isinstance(tag, str) or not TAG_RE.match(tag):
            raise ProbeError(f"{path}: burned[{i}] tag {tag!r} is not a <slug>-v<x.y.z> tag")
        if not isinstance(why, str) or not why.strip():
            raise ProbeError(f"{path}: burned[{i}] ({tag}) has no 'why'; a retired "
                             "version number must record what destroyed it")
        if tag in out:
            raise ProbeError(f"{path}: {tag} is listed twice")
        out[tag] = why.strip()
    return out


def burned_versions_for(slug: str, burned: dict[str, str]) -> set[str]:
    """The retired version numbers of one slug, e.g. {'0.1.3'}."""
    out = set()
    for tag in burned:
        m = TAG_RE.match(tag)
        if m and m.group("slug") == slug:
            out.add(m.group("version"))
    return out


# --------------------------------------------------------------------------
# The tag-time requirements. Pure: it takes facts and returns findings, so the
# self-test can drive every branch without a git repository to arrange.
# --------------------------------------------------------------------------
def evaluate_tag(
    tag: str,
    *,
    burned: dict[str, str],
    tag_local: bool,
    tag_remote: bool | None,
    manifest_version: str | None,
    pre_push: bool = False,
    commit_message: str | None = "",
) -> list[tuple[str, str]]:
    """[(requirement id, why it failed)] - empty means this tag is safe to cut."""
    m = TAG_RE.match(tag)
    if not m:
        return [(
            "TAG-SHAPE",
            f"{tag!r} is not a release tag. Release tags are "
            "'<slug>-v<major>.<minor>.<patch>', which is the shape release.yml, "
            "mcp-publish.yml and every pinned download URL parse",
        )]
    slug, version = m.group("slug"), m.group("version")
    failures: list[tuple[str, str]] = []

    why = burned.get(tag)
    if why:
        failures.append((
            "TAG-BURNED",
            f"{tag} is a RETIRED version number, recorded in "
            f"{BURNED_LEDGER.name}: {why} Cutting it again reuses a release name "
            "GitHub does not reliably free. Bump to the next version instead",
        ))

    if tag_local and not pre_push:
        failures.append((
            "TAG-EXISTS",
            f"{tag} already exists in this checkout. Re-pointing a cut tag does "
            "not re-open its release: under immutable releases the published "
            "object is frozen, so the new commit would never be released",
        ))
    if tag_remote:
        failures.append((
            "TAG-EXISTS",
            f"{tag} is already on origin. That release exists (or existed); "
            "publishing a second one at this name is not something this "
            "repository has ever done successfully",
        ))

    if manifest_version is None:
        failures.append((
            "VERSION-AT-SHA",
            f"skills/{slug}/manifest.json cannot be read at that commit, so the "
            f"version {tag} claims cannot be confirmed. A tag naming a skill the "
            "commit does not carry has nothing to build",
        ))
    elif manifest_version != version:
        failures.append((
            "VERSION-AT-SHA",
            f"that commit stamps {slug} at {manifest_version}, but the tag names "
            f"{version}. release.yml reads the version from the tagged tree, so "
            f"the release would be built, named and pinned inconsistently. Tag "
            f"the commit that carries the {version} stamp",
        ))

    if commit_message is None:
        failures.append((
            "TAG-SKIP-CI",
            "the commit message at that SHA cannot be read, so it cannot be shown "
            "free of a skip-ci instruction",
        ))
    elif SKIP_CI_RE.search(commit_message):
        failures.append((
            "TAG-SKIP-CI",
            "that commit's message carries a GitHub skip instruction (such as "
            "[skip ci], which the catalog bot puts on its derived-files commits). "
            "A tag push is a push, so release.yml may never run and the tag would "
            "front no release. Tag the merge or release commit it builds on "
            "instead; the bot never changes a version stamp",
        ))

    return failures


# --------------------------------------------------------------------------
# Self-test: prove the probe fires on each broken shape AND stays silent on the
# repository's own release.yml. The silent direction is what pins the probe to
# the pipeline: ci.yml runs this on every pull request, so a pipeline change
# that outgrows these requirements goes red in the PR that made it.
# --------------------------------------------------------------------------
_GOOD_SKELETON = """
jobs:
  prepare:
    runs-on: ubuntu-latest
  create-release:
    needs: [prepare]
    steps:
      - run: gh release create "$TAG" --draft --notes-file notes.md
  build:
    needs: [prepare, create-release]
    steps:
      - run: gh release upload "$TAG" "$cli" --clobber
  mcpb:
    needs: [prepare, create-release, build]
    steps:
      - run: gh release upload "$TAG" "mcpb-build/${MCPB_ASSET}" --clobber
  attest:
    needs: [prepare, create-release, build, mcpb]
    permissions:
      contents: write
      id-token: write
      attestations: write
    env:
      TAG: ${{ github.ref_name }}
    steps:
      - run: gh release download "$TAG" --dir attest-subjects
      - uses: actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8 # v4.2.2
        with:
          subject-path: attest-subjects/*
  windows_smoke:
    needs: [build]
    uses: ./.github/workflows/windows-smoke.yml
    with:
      source: draft
  publish:
    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]
    steps:
      - run: |
          gh release view "$TAG" --json assets | python3 tools/maintainer/check_release_assets.py --tag "$TAG" --with-mcpb
          gh release edit "$TAG" --draft=false
"""

# The callee the skeleton's windows_smoke job calls: a windows runner job that
# invokes the script.
_GOOD_SMOKE = """
on:
  workflow_call:
jobs:
  smoke:
    runs-on: windows-latest
    steps:
      - run: powershell -NoProfile -File tools\\maintainer\\windows_smoke.ps1 -BinDir bin
"""

_ATTEST_JOB = '''  attest:
    needs: [prepare, create-release, build, mcpb]
    permissions:
      contents: write
      id-token: write
      attestations: write
    env:
      TAG: ${{ github.ref_name }}
    steps:
      - run: gh release download "$TAG" --dir attest-subjects
      - uses: actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8 # v4.2.2
        with:
          subject-path: attest-subjects/*
'''

_GATE_LINE = ('          gh release view "$TAG" --json assets | python3 '
              'tools/maintainer/check_release_assets.py --tag "$TAG" --with-mcpb\n')
_SEAL_LINE = '          gh release edit "$TAG" --draft=false\n'


def _mutate(skeleton: str, old: str, new: str) -> str:
    assert old in skeleton, old
    return skeleton.replace(old, new)


def _self_test() -> int:
    repo_workflow = Path(__file__).resolve().parents[2] / WORKFLOW
    failures: list[str] = []

    def case(label: str, text: str, want: set[str], smoke: str | None = _GOOD_SMOKE) -> None:
        got = {rid for rid, _why in evaluate(text, smoke)}
        ok = got == want
        print(f"  [{'ok' if ok else 'FAIL'}] {label}")
        if not ok:
            failures.append(f"{label}: wanted {sorted(want)}, got {sorted(got)}")

    # SILENT on the repository's own pipeline. This is the anti-rot pin.
    if not repo_workflow.is_file():
        failures.append(f"{WORKFLOW} not found at {repo_workflow}")
    else:
        repo_smoke = repo_workflow.parent / Path(WINDOWS_SMOKE_WORKFLOW).name
        case("this repository's release.yml is safe to tag",
             repo_workflow.read_text(encoding="utf-8"), set(),
             repo_smoke.read_text(encoding="utf-8") if repo_smoke.is_file() else None)

    # SILENT on the minimal correct shape, so the requirements describe a
    # pipeline rather than this one file.
    case("a minimal draft-then-seal pipeline passes", _GOOD_SKELETON, set())

    # FIRES on the exact shape that burned xero-v0.1.3: create publishes first,
    # and nothing seals afterwards because nothing has to.
    old_shape = """
jobs:
  prepare:
    runs-on: ubuntu-latest
  create-release:
    needs: [prepare]
    steps:
      - run: gh release create "$TAG" --title "$TAG" --notes-file notes.md
  build:
    needs: [prepare, create-release]
    steps:
      - run: gh release upload "$TAG" "$cli" --clobber
"""
    case("the pre-fix publish-first workflow is refused",
         old_shape, {"CREATE-IS-DRAFT", "ONE-SEAL"})

    # FIRES when the draft is created but nothing ever seals it: every release
    # would strand as an invisible draft.
    case("a draft that is never sealed is refused",
         _mutate(_GOOD_SKELETON, _SEAL_LINE, ""), {"ONE-SEAL"})

    # FIRES when two jobs seal: whichever wins can seal a half-assembled set.
    case("two sealing jobs are refused",
         _GOOD_SKELETON + "  publish2:\n    needs: [build]\n    steps:\n"
         '      - run: gh release edit "$TAG" --draft=false\n',
         {"ONE-SEAL"})

    # FIRES when an uploader sits outside the sealing job's needs closure: the
    # seal could land while that job is still uploading. The bundle uploader is
    # the one moved out, so BUNDLE-IN-CONTRACT fires with it, and so does
    # ATTEST-BEFORE-SEAL: the attest job no longer waits for the bundle.
    detached = _mutate(_GOOD_SKELETON,
                       "  mcpb:\n    needs: [prepare, create-release, build]",
                       "  mcpb:\n    needs: [prepare]")
    detached = _mutate(detached,
                       "  attest:\n    needs: [prepare, create-release, build, mcpb]",
                       "  attest:\n    needs: [prepare, create-release, build]")
    detached = _mutate(detached,
                       "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]",
                       "    needs: [prepare, create-release, build, attest, windows_smoke]")
    case("an uploader outside the seal's needs closure is refused",
         detached, {"SEAL-NEEDS-UPLOADS", "BUNDLE-IN-CONTRACT", "ATTEST-BEFORE-SEAL"})

    # FIRES when the completeness gate is gone: the seal would publish whatever
    # happens to be attached.
    case("sealing without the completeness gate is refused",
         _mutate(_GOOD_SKELETON, _GATE_LINE, ""), {"GATE-BEFORE-SEAL"})

    # FIRES when the gate runs but AFTER the seal. A verdict that arrives too
    # late is not a gate.
    case("running the gate after the seal is refused",
         _mutate(_GOOD_SKELETON, _GATE_LINE + _SEAL_LINE, _SEAL_LINE + _GATE_LINE),
         {"GATE-BEFORE-SEAL"})

    # FIRES when the bundle is not attached before the seal: the mcp-publish
    # workflow would then have to upload it to an immutable release.
    case("a pipeline that never attaches the bundle is refused",
         _mutate(_GOOD_SKELETON,
                 '      - run: gh release upload "$TAG" "mcpb-build/${MCPB_ASSET}" --clobber',
                 '      - run: echo "bundle handled elsewhere"'),
         {"BUNDLE-IN-CONTRACT"})

    # FIRES when nothing runs the Windows binaries before the seal - the state
    # of every release before this requirement existed.
    no_smoke = _mutate(_GOOD_SKELETON,
                       "  windows_smoke:\n    needs: [build]\n    uses: ./.github/workflows/windows-smoke.yml\n"
                       "    with:\n      source: draft\n", "")
    no_smoke = _mutate(no_smoke, "mcpb, attest, windows_smoke]", "mcpb, attest]")
    case("a pipeline with no Windows smoke is refused", no_smoke, {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when the smoke exists but the seal does not wait for it: the
    # release could go immutable while (or before) Windows says no.
    case("a Windows smoke outside the seal's needs closure is refused",
         _mutate(_GOOD_SKELETON, "mcpb, attest, windows_smoke]", "mcpb, attest]"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when the smoke is only QUOTED in a comment.
    case("a Windows smoke named only in a comment satisfies nothing",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    # uses: ./.github/workflows/windows-smoke.yml\n    runs-on: ubuntu-latest\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when the call smokes some other release instead of this draft.
    case("a Windows smoke called with source: published is refused",
         _mutate(_GOOD_SKELETON, "      source: draft\n", "      source: published\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when a failed smoke is allowed to count as a pass.
    case("a Windows smoke with continue-on-error is refused",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    continue-on-error: true\n    uses: ./.github/workflows/windows-smoke.yml\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when continue-on-error is an expression: it cannot be proved false.
    case("a Windows smoke with an expression-valued continue-on-error is refused",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    continue-on-error: ${{ true }}\n    uses: ./.github/workflows/windows-smoke.yml\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})
    case("a called windows-smoke.yml whose job continue-on-error is an expression is refused",
         _GOOD_SKELETON, {"WINDOWS-SMOKE-BEFORE-SEAL"},
         smoke=_mutate(_GOOD_SMOKE, "    runs-on: windows-latest\n",
                       "    runs-on: windows-latest\n    continue-on-error: ${{ inputs.lenient }}\n"))
    # SILENT when continue-on-error is literally false.
    case("continue-on-error: false does not count as swallowing",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    continue-on-error: false\n    uses: ./.github/workflows/windows-smoke.yml\n"),
         set())

    # FIRES when the call names someone else's (or an old revision's) workflow:
    # the local file validated here is not what would run.
    case("a remote windows-smoke.yml reference is refused",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    uses: someone/else/.github/workflows/windows-smoke.yml@v1\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when the called workflow does not exist at this commit.
    case("a call to a windows-smoke.yml that does not exist is refused",
         _GOOD_SKELETON, {"WINDOWS-SMOKE-BEFORE-SEAL"}, smoke=None)

    # FIRES when the called workflow is a no-op: it never runs the script on
    # a windows runner (here it only echoes the name on Linux).
    case("a called windows-smoke.yml that never runs the script on Windows is refused",
         _GOOD_SKELETON, {"WINDOWS-SMOKE-BEFORE-SEAL"},
         smoke=_mutate(_GOOD_SMOKE, "windows-latest", "ubuntu-latest"))
    case("a called windows-smoke.yml that only echoes the script name is refused",
         _GOOD_SKELETON, {"WINDOWS-SMOKE-BEFORE-SEAL"},
         smoke=_mutate(_GOOD_SMOKE, "powershell -NoProfile -File", "echo"))
    case("a called windows-smoke.yml whose smoke step swallows failure is refused",
         _GOOD_SKELETON, {"WINDOWS-SMOKE-BEFORE-SEAL"},
         smoke=_mutate(_GOOD_SMOKE, "      - run:", "      - continue-on-error: true\n        run:"))

    # SILENT on the inline shape: a windows runner job running the script.
    inline = ("    runs-on: windows-latest\n    steps:\n"
              "      - run: powershell -File tools/maintainer/windows_smoke.ps1 -BinDir bin\n")
    case("an inline windows-latest job running windows_smoke.ps1 passes",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n", inline), set())

    # FIRES when the script runs on a Linux runner: nothing Windows ran.
    case("windows_smoke.ps1 on a Linux runner does not count",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 inline.replace("windows-latest", "ubuntu-latest")),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # FIRES when the inline job only NAMES the script.
    case("an inline windows job that only echoes the script name does not count",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 inline.replace("powershell -File tools/maintainer/windows_smoke.ps1 -BinDir bin",
                                "echo windows_smoke.ps1")),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})

    # --- R7 ATTEST-BEFORE-SEAL -------------------------------------------
    attest_uses = ("      - uses: actions/attest-build-provenance@"
                   "4d101475d8b20a2381f78447822ac1eab6504dd8 # v4.2.2\n")
    # FIRES with no attestation at all - every release before this requirement.
    no_attest = _mutate(_GOOD_SKELETON, attest_uses, "")
    no_attest = _mutate(no_attest, "        with:\n          subject-path: attest-subjects/*\n", "")
    case("a pipeline that never attests is refused", no_attest, {"ATTEST-BEFORE-SEAL"})
    # FIRES when the attestation exists but the seal does not wait for it.
    case("an attest job outside the seal's needs closure is refused",
         _mutate(_GOOD_SKELETON, "mcpb, attest, windows_smoke]", "mcpb, windows_smoke]"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when the attest job runs before the bundle is uploaded: the .mcpb
    # would ship without provenance.
    case("attesting before the bundle upload finishes is refused",
         _mutate(_GOOD_SKELETON, "  attest:\n    needs: [prepare, create-release, build, mcpb]",
                 "  attest:\n    needs: [prepare, create-release, build]"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when the job cannot sign (no id-token) or cannot store (no
    # attestations: write).
    case("an attest job without id-token: write is refused",
         _mutate(_GOOD_SKELETON, "      id-token: write\n", ""), {"ATTEST-BEFORE-SEAL"})
    case("an attest job with attestations: read is refused",
         _mutate(_GOOD_SKELETON, "      attestations: write\n", "      attestations: read\n"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when a failed attestation is allowed to count as a pass.
    case("an attest step with continue-on-error is refused",
         _mutate(_GOOD_SKELETON, attest_uses,
                 attest_uses + "        continue-on-error: true\n"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when the action is only named, in a comment or an echo.
    case("an attest action named only in a comment or echo satisfies nothing",
         _mutate(_GOOD_SKELETON, attest_uses,
                 "      # - uses: actions/attest-build-provenance@v4\n"
                 "      - run: echo actions/attest-build-provenance@v4\n"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when the attest step can be skipped while its job succeeds.
    case("an attest step with an if: is refused",
         _mutate(_GOOD_SKELETON, attest_uses, attest_uses + "        if: ${{ false }}\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("an attest step whose if: comes first is refused",
         _mutate(_GOOD_SKELETON, attest_uses,
                 "      - if: ${{ false }}\n        uses: actions/attest-build-provenance@v4\n"),
         {"ATTEST-BEFORE-SEAL"})
    # FIRES when the attestation covers less than the release ships: a
    # narrower glob, a filtered download, or a deleted binary.
    case("an attest subject narrower than the whole directory is refused",
         _mutate(_GOOD_SKELETON, "subject-path: attest-subjects/*", "subject-path: attest-subjects/*.mcpb"),
         {"ATTEST-BEFORE-SEAL"})
    case("an attest subject the download never filled is refused",
         _mutate(_GOOD_SKELETON, "subject-path: attest-subjects/*", "subject-path: elsewhere/*"),
         {"ATTEST-BEFORE-SEAL"})
    case("a filtered draft download is refused",
         _mutate(_GOOD_SKELETON, '--dir attest-subjects\n',
                 '--dir attest-subjects --pattern "*.mcpb"\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("deleting a binary before attesting is refused",
         _mutate(_GOOD_SKELETON, '--dir attest-subjects\n',
                 '--dir attest-subjects\n      - run: rm -f attest-subjects/*-cli-*\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("a job-level continue-on-error on the attest job is refused",
         _mutate(_GOOD_SKELETON, "  attest:\n    needs: [prepare, create-release, build, mcpb]\n",
                 "  attest:\n    needs: [prepare, create-release, build, mcpb]\n"
                 "    continue-on-error: true\n"),
         {"ATTEST-BEFORE-SEAL"})
    # SILENT on correct variants: removing only the .sha256 sidecars, an
    # unrelated tolerated step, inline or write-all permissions, and attesting
    # inside the sealing job before the seal line.
    case("removing only .sha256 sidecars passes",
         _mutate(_GOOD_SKELETON, '--dir attest-subjects\n',
                 '--dir attest-subjects\n      - run: |\n          cd attest-subjects\n'
                 '          rm -f -- *.sha256\n'),
         set())
    case("an unrelated step with continue-on-error after the attestation passes",
         _mutate(_GOOD_SKELETON, "          subject-path: attest-subjects/*\n",
                 "          subject-path: attest-subjects/*\n"
                 "      - run: echo diagnostic\n        continue-on-error: true\n"),
         set())
    # FIRES on each way round 2 found to hide a skip or a narrowing: a
    # respaced or quoted `if`, a filter on a continuation line, the only full
    # download after the attestation, a command outside the allow-list, a
    # retargeted repository or tag, an upload after attesting, and a seal that
    # runs even when a needed job did not succeed.
    for spelling in ("if : ${{ false }}", '"if": ${{ false }}', "'if' : false"):
        case(f"an attest step with `{spelling}` is refused",
             _mutate(_GOOD_SKELETON, attest_uses, attest_uses + f"        {spelling}\n"),
             {"ATTEST-BEFORE-SEAL"})
    case("a download filter on a continuation line is refused",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                 '      - run: |\n          gh release download "$TAG" --dir attest-subjects \\\n'
                 '            --pattern "*-cli-*"\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("a multi-line unfiltered download passes",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                 '      - run: |\n          set -euo pipefail\n          mkdir -p attest-subjects\n'
                 '          gh release download "$TAG" \\\n            --dir attest-subjects\n'
                 '          cd attest-subjects\n          shasum -a 256 -c -- *.sha256\n'
                 '          rm -f -- *.sha256\n'),
         set())
    case("the full download only after the attestation is refused",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n', "")
         .replace("          subject-path: attest-subjects/*\n",
                  "          subject-path: attest-subjects/*\n"
                  '      - run: gh release download "$TAG" --dir attest-subjects --clobber\n', 1),
         {"ATTEST-BEFORE-SEAL"})
    case("a download after cd into the directory is refused",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                 '      - run: cd attest-subjects && gh release download "$TAG" --dir attest-subjects\n'),
         {"ATTEST-BEFORE-SEAL"})
    for cmd in ('find attest-subjects -name "*-cli-*" -delete',
                "mv attest-subjects/x /tmp/x",
                'gh release download "$TAG" --dir attest-subjects -p "*.mcpb"'):
        case(f"`{cmd}` before the attestation is refused",
             _mutate(_GOOD_SKELETON, '--dir attest-subjects\n',
                     f'--dir attest-subjects\n      - run: {cmd}\n'),
             {"ATTEST-BEFORE-SEAL"})
    case("a third-party action before the attestation is refused",
         _mutate(_GOOD_SKELETON, attest_uses, "      - uses: someone/prune@v1\n" + attest_uses),
         {"ATTEST-BEFORE-SEAL"})
    case("retargeting GH_REPO in the attest job is refused",
         _mutate(_GOOD_SKELETON, "      TAG: ${{ github.ref_name }}\n",
                 "      TAG: ${{ github.ref_name }}\n      GH_REPO: someone/else\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("a TAG other than the pushed tag is refused",
         _mutate(_GOOD_SKELETON, "      TAG: ${{ github.ref_name }}\n", "      TAG: other-v0.0.1\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("an upload from the attest job is refused",
         _mutate(_GOOD_SKELETON, "          subject-path: attest-subjects/*\n",
                 "          subject-path: attest-subjects/*\n"
                 '      - run: gh release upload "$TAG" late.bin --clobber\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("a seal guarded by always() is refused",
         _mutate(_GOOD_SKELETON, "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n",
                 "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
                 "    if: always()\n"),
         {"ATTEST-BEFORE-SEAL"})
    # Round 3: a folded seal condition, an inline env retargeting the
    # download, and an attest job reached only through an intermediate job.
    case("a seal whose folded if: carries always() is refused",
         _mutate(_GOOD_SKELETON, "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n",
                 "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
                 "    if: >-\n      always() && needs.prepare.outputs.any == 'true'\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("a seal whose folded if: has no status function passes",
         _mutate(_GOOD_SKELETON, "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n",
                 "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
                 "    if: >-\n      needs.prepare.outputs.any == 'true'\n"),
         set())
    for env in ("        env: { TAG: xero-v0.1.13 }\n", "        env: {GH_REPO: someone/else}\n"):
        case(f"an inline step env ({env.strip()}) is refused",
             _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                     '      - run: gh release download "$TAG" --dir attest-subjects\n' + env),
             {"ATTEST-BEFORE-SEAL"})
    case("an inline workflow env is refused",
         "env: { TAG: xero-v0.1.13 }\n" + _GOOD_SKELETON, {"ATTEST-BEFORE-SEAL"})
    case("a workflow-level TAG is refused",
         "env:\n  TAG: xero-v0.1.13\n" + _GOOD_SKELETON, {"ATTEST-BEFORE-SEAL"})
    via = _mutate(_GOOD_SKELETON, "mcpb, attest, windows_smoke]", "mcpb, relay, windows_smoke]")
    via = _mutate(via, "  windows_smoke:\n",
                  "  relay:\n    needs: [attest]\n    if: always()\n    steps:\n"
                  "      - run: echo relay\n  windows_smoke:\n")
    case("an attest job reached only through an always() relay is refused",
         via, {"ATTEST-BEFORE-SEAL"})
    # CodeRabbit on PR #745: a failure-masking operator, a tolerated or
    # skippable download, a checkout that replaces the subjects, a custom
    # predicate, a flow-style step, and workflow env keys in other spellings.
    dl = '      - run: gh release download "$TAG" --dir attest-subjects\n'
    for tail in (" || ls", " && ls", " &"):
        case(f"a download ending `{tail.strip()}` is refused",
             _mutate(_GOOD_SKELETON, dl, dl.rstrip("\n") + tail + "\n"), {"ATTEST-BEFORE-SEAL"})
    for key in ("continue-on-error: true", "if: ${{ false }}", "timeout-minutes: 1"):
        case(f"a download step with `{key}` is refused",
             _mutate(_GOOD_SKELETON, dl, dl + f"        {key}\n"), {"ATTEST-BEFORE-SEAL"})
    for checkout in ("      - uses: actions/checkout@v4\n",
                     "      - uses: actions/checkout@v4\n        with:\n          path: attest-subjects\n"):
        case(f"a checkout after the download is refused ({len(checkout.splitlines())} line(s))",
             _mutate(_GOOD_SKELETON, dl, dl + checkout), {"ATTEST-BEFORE-SEAL"})
    case("a checkout into the subject directory, even first, is refused",
         _mutate(_GOOD_SKELETON, dl, "      - uses: actions/checkout@v4\n        with:\n"
                 "          path: attest-subjects\n" + dl), {"ATTEST-BEFORE-SEAL"})
    case("a checkout with persist-credentials: false before the download passes",
         _mutate(_GOOD_SKELETON, dl, "      - name: Checkout\n        uses: actions/checkout@v4\n"
                 "        with:\n          persist-credentials: false\n" + dl), set())
    for pred in ("predicate-type: https://example.com/custom", "predicate-path: custom.json",
                 "predicate: '{}'"):
        case(f"an attest step with `{pred.split(':')[0]}` is refused",
             _mutate(_GOOD_SKELETON, "          subject-path: attest-subjects/*\n",
                     f"          subject-path: attest-subjects/*\n          {pred}\n"),
             {"ATTEST-BEFORE-SEAL"})
    case("a flow-style step before the attestation is refused",
         _mutate(_GOOD_SKELETON, dl, dl + "      - {uses: someone/prune@v1}\n"), {"ATTEST-BEFORE-SEAL"})
    for env in ('"env":\n  GH_REPO: someone/else\n', 'env :\n  GH_REPO: someone/else\n',
                'env:\n  "GH_REPO": someone/else\n', "env:\n  'GH_HOST' : ghe.example.com\n",
                'env:\n  <<: *shared\n', '"env": {GH_REPO: someone/else}\n'):
        case(f"a workflow env spelled {env.splitlines()[0]!r} / {env.splitlines()[-1].strip()!r} is refused",
             env + _GOOD_SKELETON, {"ATTEST-BEFORE-SEAL"})
    # CodeRabbit round 2 on #745: `set -n` (parse, never run), a mixed-case
    # status function, the action named only inside a step name, a 4-space
    # workflow env key, and a workflow-level shell default.
    case("`set -n` before the download is refused",
         _mutate(_GOOD_SKELETON, dl, "      - run: set -n\n" + dl), {"ATTEST-BEFORE-SEAL"})
    case("a seal guarded by ALWAYS() is refused",
         _mutate(_GOOD_SKELETON, "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n",
                 "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
                 "    if: ALWAYS()\n"), {"ATTEST-BEFORE-SEAL"})
    case("an attest action named only inside a step name is refused",
         _mutate(_GOOD_SKELETON, attest_uses,
                 "      - name: |\n          uses: actions/attest-build-provenance@v4\n"
                 "        uses: actions/checkout@v4\n"), {"ATTEST-BEFORE-SEAL"})
    case("a 4-space workflow env key is refused",
         "env:\n    GH_REPO: someone/else\n" + _GOOD_SKELETON, {"ATTEST-BEFORE-SEAL"})
    case("a workflow-level defaults: is refused",
         "defaults:\n  run:\n    shell: bash {0}\n" + _GOOD_SKELETON, {"ATTEST-BEFORE-SEAL"})
    case("a block-scalar value for an unrelated workflow env key passes",
         "env:\n  NOTE: >-\n    a folded\n    value\n" + _GOOD_SKELETON, set())
    case("an unrelated workflow env key passes",
         "env:\n  FOO: bar\n  GH_REPO: ${{ github.repository }}\n" + _GOOD_SKELETON, set())
    case("a respaced continue-on-error on the Windows smoke is refused",
         _mutate(_GOOD_SKELETON, "    uses: ./.github/workflows/windows-smoke.yml\n",
                 "    continue-on-error : true\n    uses: ./.github/workflows/windows-smoke.yml\n"),
         {"WINDOWS-SMOKE-BEFORE-SEAL"})
    case("inline job-level permissions pass",
         _mutate(_GOOD_SKELETON,
                 "    permissions:\n      contents: write\n      id-token: write\n      attestations: write\n",
                 "    permissions: {contents: write, id-token: write, attestations: write}\n"),
         set())
    case("write-all permissions pass",
         _mutate(_GOOD_SKELETON,
                 "    permissions:\n      contents: write\n      id-token: write\n      attestations: write\n",
                 "    permissions: write-all\n"),
         set())
    in_seal = _mutate(_GOOD_SKELETON,
                      _ATTEST_JOB, "").replace("mcpb, attest, windows_smoke]", "mcpb, windows_smoke]")
    in_seal = _mutate(in_seal, "    needs: [prepare, create-release, build, mcpb, windows_smoke]\n    steps:\n",
                      "    needs: [prepare, create-release, build, mcpb, windows_smoke]\n"
                      "    permissions:\n      id-token: write\n      attestations: write\n"
                      "    env:\n      TAG: ${{ github.ref_name }}\n"
                      "    steps:\n"
                      '      - run: gh release download "$TAG" --dir attest-subjects\n'
                      + attest_uses + "        with:\n          subject-path: attest-subjects/*\n")
    case("attesting inside the sealing job before the seal passes", in_seal, set())
    # CodeRabbit round 3 on #745: a negated success() on the seal, and an
    # always() seal step after an attestation inside the sealing job.
    case("a seal guarded by !success() is refused",
         _mutate(_GOOD_SKELETON, "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n",
                 "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
                 "    if: ${{ !success() }}\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("an in-seal attestation followed by an always() seal step is refused",
         _mutate(in_seal, "      - run: |\n" + _GATE_LINE,
                 "      - if: ${{ always() }}\n        run: |\n" + _GATE_LINE),
         {"ATTEST-BEFORE-SEAL"})
    # Codex final review on #745: a step after the attestation could replace an
    # attested asset; an explicit positive success() only restates the guard.
    seal_needs = "    needs: [prepare, create-release, build, mcpb, attest, windows_smoke]\n"
    for label, cond, want in (
            ("an explicit success() && guard on the seal passes",
             "success() && needs.prepare.outputs.any == 'true'", set()),
            ("a bare ${{ success() }} seal guard passes", "${{ success() }}", set()),
            ("success() || x on the seal is refused", "success() || needs.prepare.outputs.any == 'true'",
             {"ATTEST-BEFORE-SEAL"}),
            ("a spaced ! success() on the seal is refused", "${{ ! success() }}", {"ATTEST-BEFORE-SEAL"}),
            ("!(success() && x) on the seal is refused", "${{ !(success() && true) }}",
             {"ATTEST-BEFORE-SEAL"}),
            ("a success() nested in a negated group is refused", "${{ !(true && success() && true) }}",
             {"ATTEST-BEFORE-SEAL"}),
            ("a success() nested in a group under && is refused",
             "needs.prepare.outputs.any == 'true' && !(true && success())", {"ATTEST-BEFORE-SEAL"}),
            ("an && inside a string literal does not split", "success() && 'a && success()' == 'x' && always()",
             {"ATTEST-BEFORE-SEAL"}),
            ("a grouped positive success() conjunct passes",
             "success() && (needs.prepare.outputs.any == 'true')", set()),
            ("success() && always() on the seal is refused", "success() && always()",
             {"ATTEST-BEFORE-SEAL"}),
            ("success() == false on the seal is refused", "${{ success() == false }}",
             {"ATTEST-BEFORE-SEAL"}),
            ("success() != true on the seal is refused", "${{ success() != true }}",
             {"ATTEST-BEFORE-SEAL"}),
            ("x && success() == false on the seal is refused",
             "needs.prepare.outputs.any == 'true' && success() == false", {"ATTEST-BEFORE-SEAL"}),
            ("a quoted success() seal guard keeps the strict refusal",
             '"true \\u007c\\u007c true && success() && true"', {"ATTEST-BEFORE-SEAL"}),
            ("success() && a || b on the seal is refused",
             "success() && needs.prepare.outputs.any == 'true' || true", {"ATTEST-BEFORE-SEAL"})):
        case(label, _mutate(_GOOD_SKELETON, seal_needs, seal_needs + f"    if: {cond}\n"), want)
    case("an action after the attestation in the attest job is refused",
         _mutate(_GOOD_SKELETON, "          subject-path: attest-subjects/*\n",
                 "          subject-path: attest-subjects/*\n"
                 "      - uses: actions/github-script@60a0d83039c74a4aee543508d2ffcb1c3799cdea # v7.0.1\n"
                 "        with:\n          script: return 1\n"),
         {"ATTEST-BEFORE-SEAL"})
    case("an action after an in-seal attestation is refused",
         _mutate(in_seal, "      - run: |\n" + _GATE_LINE,
                 "      - uses: actions/github-script@60a0d83039c74a4aee543508d2ffcb1c3799cdea # v7.0.1\n"
                 "        with:\n          script: return 1\n      - run: |\n" + _GATE_LINE),
         {"ATTEST-BEFORE-SEAL"})
    # CodeRabbit round 4 on #745: folded scalars hide what bash runs.
    case("a folded run: before the attestation is refused",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                 '      - run: >-\n          set -euo pipefail\n'
                 '          gh release download "$TAG" --dir attest-subjects\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("an in-seal attestation followed by a folded if: on the seal step is refused",
         _mutate(in_seal, "      - run: |\n" + _GATE_LINE,
                 "      - if: >-\n          always()\n        run: |\n" + _GATE_LINE),
         {"ATTEST-BEFORE-SEAL"})
    # CodeRabbit round 5 on #745: plain scalars that continue on a deeper line.
    case("a plain run: continued onto a filter line is refused",
         _mutate(_GOOD_SKELETON, '      - run: gh release download "$TAG" --dir attest-subjects\n',
                 '      - run: gh release download "$TAG" --dir attest-subjects\n'
                 '          --pattern "*.mcpb"\n'),
         {"ATTEST-BEFORE-SEAL"})
    case("an in-seal attestation followed by a plain multi-line if: on the seal step is refused",
         _mutate(in_seal, "      - run: |\n" + _GATE_LINE,
                 "      - if: needs.prepare.outputs.any == 'true' ||\n          always()\n"
                 "        run: |\n" + _GATE_LINE),
         {"ATTEST-BEFORE-SEAL"})
    seal_run = "      - run: |\n" + _GATE_LINE + _SEAL_LINE
    after_seal = _mutate(in_seal, seal_run, "")
    after_seal = _mutate(after_seal, '    steps:\n      - run: gh release download',
                         '    steps:\n' + seal_run + '      - run: gh release download')
    case("attesting inside the sealing job after the seal is refused",
         after_seal, {"ATTEST-BEFORE-SEAL"})

    # FIRES when a comment merely QUOTES the commands. Comments in release.yml
    # quote every one of these strings; a probe that counted them would pass a
    # workflow that does none of it.
    commented = """
jobs:
  create-release:
    steps:
      # gh release create "$TAG" --draft
      # gh release edit "$TAG" --draft=false
      # check_release_assets.py --with-mcpb
      - run: echo nothing
"""
    case("comments quoting the commands satisfy nothing",
         commented, {"CREATE-IS-DRAFT", "ONE-SEAL"})

    # FIRES on a file that is not a workflow at all: refuse, never assume.
    case("a file with no jobs mapping is refused",
         "name: Release\non: push\n", {"PARSE"})

    # ----------------------------------------------------------------------
    # The TAG-time requirements, same discipline: silent on a clean tag, firing
    # on each way a tag goes wrong. `evaluate_tag` is pure, so every branch is
    # driven from hand-built facts with no repository to arrange.
    # ----------------------------------------------------------------------
    LEDGER = {"xero-v0.1.3": "sealed empty by the publish-first pipeline."}
    CLEAN = dict(burned=LEDGER, tag_local=False, tag_remote=False,
                 manifest_version="0.1.4")

    def tag_case(label: str, tag: str, want: set[str], **over) -> None:
        facts = dict(CLEAN)
        facts.update(over)
        got = {rid for rid, _why in evaluate_tag(tag, **facts)}
        ok = got == want
        print(f"  [{'ok' if ok else 'FAIL'}] {label}")
        if not ok:
            failures.append(f"{label}: wanted {sorted(want)}, got {sorted(got)}")

    # SILENT on the tag this very change set exists to make cuttable.
    tag_case("an uncut, unburned tag whose SHA carries its stamp is endorsed",
             "xero-v0.1.4", set())

    # FIRES on the burned number, and ONLY on that. This is the xero-v0.1.3
    # case: its git tag is free (the tag was deleted), the commit really does
    # stamp 0.1.3, so every other requirement is satisfied and the ledger is the
    # single thing standing between an operator and a second burn.
    tag_case("a retired version number is refused even though everything else is fine",
             "xero-v0.1.3", {"TAG-BURNED"}, manifest_version="0.1.3")
    # ...and the ledger must actually be discriminating: an unrelated slug at
    # the same version is untouched by xero's burn.
    tag_case("another skill's 0.1.3 is not burned by xero's",
             "hudu-v0.1.3", set(), manifest_version="0.1.3")

    # FIRES on a tag that already exists, from either side.
    tag_case("a tag that already exists locally is refused",
             "xero-v0.1.4", {"TAG-EXISTS"}, tag_local=True)
    tag_case("a tag that is already on origin is refused",
             "xero-v0.1.4", {"TAG-EXISTS"}, tag_remote=True)
    # An unreachable origin must NOT refuse - a DNS blip is not a bad tag.
    tag_case("an unreachable origin does not refuse the tag",
             "xero-v0.1.4", set(), tag_remote=None)
    # Under --pre-push the tag necessarily exists locally (git created it before
    # the hook ran), so local existence there is not a finding; remote still is.
    tag_case("--pre-push does not object to the tag it is pushing",
             "xero-v0.1.4", set(), tag_local=True, pre_push=True)
    tag_case("--pre-push still refuses a tag origin already has",
             "xero-v0.1.4", {"TAG-EXISTS"}, tag_local=True, tag_remote=True,
             pre_push=True)

    # FIRES when the SHA does not carry the version the tag names - the staged
    # wave's exact hazard, tagging the wrong commit for a real version stamp.
    tag_case("a SHA stamped at another version is refused",
             "xero-v0.1.4", {"VERSION-AT-SHA"}, manifest_version="0.1.3")
    tag_case("a SHA with no manifest for that slug is refused",
             "xero-v0.1.4", {"VERSION-AT-SHA"}, manifest_version=None)

    # FIRES on a commit GitHub would run no push workflow for, and ONLY then:
    # the catalog bot's ordinary [bot] message is endorsed.
    tag_case("a catalog-bot commit without [skip ci] is endorsed", "xero-v0.1.4", set(),
             commit_message="chore: regenerate derived files (catalog/llms/pending) [bot]\n")
    for msg in ("chore: regenerate derived files (catalog/llms/pending) [bot] [skip ci]\n",
                "x [CI SKIP]\n", "x [no ci]", "x [skip actions]", "x [actions skip]",
                "x\n\n\nskip-checks: true\n", "x\n\n\nskip-checks:true"):
        tag_case(f"a commit message carrying {msg.strip().splitlines()[-1]!r} is refused",
                 "xero-v0.1.4", {"TAG-SKIP-CI"}, commit_message=msg)
    tag_case("an unreadable commit message is refused", "xero-v0.1.4", {"TAG-SKIP-CI"},
             commit_message=None)
    tag_case("a message that only mentions skip ci without brackets is endorsed",
             "xero-v0.1.4", set(), commit_message="docs: explain why bot commits skip ci\n")

    # FIRES on anything that is not a release tag, including the trailing
    # newline the \Z anchor exists for.
    for bad in ("xero-0.1.4", "xero-v0.1", "XERO-v0.1.4", "v0.1.4",
                "xero-v0.1.4\nrm -rf /"):
        tag_case(f"{bad!r} is not a release tag", bad, {"TAG-SHAPE"})

    # The LEDGER itself, both directions: the shipped file parses, records the
    # burn this branch is about, and a malformed ledger raises rather than
    # reading as "nothing is burned".
    try:
        shipped = load_burned()
    except ProbeError as exc:
        shipped = {}
        failures.append(f"the shipped burned_versions.json does not load: {exc}")
    print(f"  [{'ok' if 'xero-v0.1.3' in shipped else 'FAIL'}] "
          "the shipped ledger records xero-v0.1.3 as burned")
    if "xero-v0.1.3" not in shipped:
        failures.append("burned_versions.json must record xero-v0.1.3; it was cut, "
                        "sealed empty and deleted on 2026-09-01")
    if burned_versions_for("xero", shipped) != {"0.1.3"}:
        failures.append("burned_versions_for('xero') must be {'0.1.3'}, got "
                        f"{burned_versions_for('xero', shipped)}")

    import tempfile
    for label, body in (
        ("malformed JSON", "{not json"),
        ("no 'burned' list", '{"burned": {}}'),
        ("an entry with no reason", '{"burned": [{"tag": "xero-v0.1.3"}]}'),
        ("an entry whose tag is not a tag", '{"burned": [{"tag": "xero", "why": "x"}]}'),
        ("the same tag twice",
         '{"burned": [{"tag": "a-v1.0.0", "why": "x"}, {"tag": "a-v1.0.0", "why": "y"}]}'),
    ):
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as fh:
            fh.write(body)
            tmp = Path(fh.name)
        try:
            load_burned(tmp)
        except ProbeError:
            print(f"  [ok] a ledger with {label} is refused, not read as empty")
        else:
            print(f"  [FAIL] a ledger with {label} is refused, not read as empty")
            failures.append(f"load_burned accepted a ledger with {label}")
        finally:
            tmp.unlink(missing_ok=True)
    missing = Path(tempfile.gettempdir()) / "check_release_pipeline_no_such_ledger.json"
    if load_burned(missing) != {}:
        failures.append("a MISSING ledger must read as empty (nothing burned yet)")
    else:
        print("  [ok] a missing ledger reads as empty, not as an error")

    if failures:
        print("check_release_pipeline self-test FAILED:", file=sys.stderr)
        for f in failures:
            print(f"  - {f}", file=sys.stderr)
        return 1
    print("check_release_pipeline self-test passed (the repo's own release.yml is "
          "endorsable and a clean tag is endorsable; twenty-three broken pipeline shapes, "
          "nineteen bad tags and five malformed ledgers are refused).")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    src = ap.add_mutually_exclusive_group()
    src.add_argument("--sha", help="commit-ish to probe, e.g. the SHA a tag would name")
    src.add_argument("--file", help="probe a workflow file on disk instead of a commit")
    ap.add_argument("--tag", help="the release tag about to be cut at --sha; adds the "
                                  "tag-time requirements (shape, burned, already cut, "
                                  "version stamped at that commit)")
    ap.add_argument("--repo", default=".", help="repository to read --sha from")
    ap.add_argument("--pre-push", action="store_true",
                    help="the tag has already been created locally (git pre-push hook), "
                         "so local existence is not a conflict")
    ap.add_argument("--no-network", action="store_true",
                    help="skip the `git ls-remote` tag-existence lookup")
    ap.add_argument("--self-test", action="store_true",
                    help="prove this gate fires and stays silent; reads no git history")
    args = ap.parse_args()

    if args.self_test:
        return _self_test()
    if args.tag and not args.sha:
        # The whole defect, refused rather than explained. `git tag <tag>` with
        # no SHA tags the operator's CURRENT HEAD, and a tag push runs
        # release.yml from whatever that happens to be.
        print("check_release_pipeline: REFUSE - --tag needs --sha.", file=sys.stderr)
        print("  A tag with no commit named tags whatever HEAD happens to be, and a "
              "tag push", file=sys.stderr)
        print("  runs .github/workflows/release.yml FROM THE TAGGED COMMIT. Name the "
              "commit:", file=sys.stderr)
        print(f"    python3 {Path(__file__).name} --tag {args.tag} --sha <sha>",
              file=sys.stderr)
        return 1
    if not args.sha and not args.file:
        ap.error("one of --sha, --file or --self-test is required")

    try:
        if args.file:
            where = args.file
            text = Path(args.file).read_text(encoding="utf-8")
            # The reusable smoke workflow is resolved beside the file, the way
            # a `uses: ./.github/workflows/...` line resolves beside release.yml.
            sibling = Path(args.file).resolve().parent / Path(WINDOWS_SMOKE_WORKFLOW).name
            smoke_text = sibling.read_text(encoding="utf-8") if sibling.is_file() else None
        else:
            where = f"{args.sha} ({WORKFLOW})"
            text = workflow_at(args.sha, Path(args.repo))
            smoke_text = blob_at(args.sha, WINDOWS_SMOKE_WORKFLOW, Path(args.repo))
    except (ProbeError, OSError) as exc:
        print(f"check_release_pipeline: REFUSE - {exc}", file=sys.stderr)
        return 1

    failures = evaluate(text, smoke_text)
    notes: list[str] = []

    if args.tag:
        repo = Path(args.repo)
        try:
            burned = load_burned()
        except ProbeError as exc:
            print(f"check_release_pipeline: REFUSE - {exc}", file=sys.stderr)
            print("  The retired-version ledger has to be readable before a tag can be "
                  "endorsed;", file=sys.stderr)
            print("  an unparseable ledger cannot prove this version number is free.",
                  file=sys.stderr)
            return 1
        if args.no_network:
            tag_remote: bool | None = None
            notes.append("--no-network: origin was not asked whether this tag already "
                         "exists (the local check still ran)")
        else:
            tag_remote = remote_tag_exists(args.tag, repo)
            if tag_remote is None:
                notes.append("origin could not be reached, so remote tag existence is "
                             "unknown; the push itself still refuses a duplicate tag")
        slug_match = TAG_RE.match(args.tag)
        manifest_version = (
            manifest_version_at(args.sha, slug_match.group("slug"), repo)
            if slug_match else None
        )
        failures = failures + evaluate_tag(
            args.tag,
            burned=burned,
            tag_local=local_tag_exists(args.tag, repo),
            tag_remote=tag_remote,
            manifest_version=manifest_version,
            pre_push=args.pre_push,
            commit_message=commit_message_at(args.sha, repo),
        )

    for note in notes:
        print(f"check_release_pipeline: NOTE {note}")
    sys.stdout.flush()  # keep NOTEs above the refusal block, not interleaved

    if failures:
        subject = f"{args.tag} at {args.sha}" if args.tag else where
        print(f"check_release_pipeline: REFUSE {subject}", file=sys.stderr)
        print("  This commit's release workflow does NOT assemble into a draft and",
              file=sys.stderr)
        print("  seal last, or this tag must not be cut here. A tag push runs THAT",
              file=sys.stderr)
        print("  workflow, at THAT commit, not the one on main:", file=sys.stderr)
        for rid, why in failures:
            print(f"  - [{rid}] {why}", file=sys.stderr)
        if {rid for rid, _ in failures} == {"WINDOWS-SMOKE-BEFORE-SEAL"}:
            # The draft-then-seal mechanics are intact; only the Windows run is
            # missing. The release would seal complete but never run on Windows.
            print("  The release would seal with its asset set complete, but without its "
                  "Windows", file=sys.stderr)
            print("  binaries ever having run, and a sealed release cannot be repaired. "
                  "Tag a later", file=sys.stderr)
            print("  commit of main that carries the Windows smoke (the version stamp "
                  "carries forward).", file=sys.stderr)
            return 1
        if {rid for rid, _ in failures} == {"ATTEST-BEFORE-SEAL"}:
            # Draft-then-seal is intact; only the provenance is missing.
            print("  The release would seal with its asset set complete, but with no "
                  "build", file=sys.stderr)
            print("  attestation, so `gh attestation verify` refuses every file in it, "
                  "and a sealed", file=sys.stderr)
            print("  release cannot be repaired. Tag a later commit of main that carries "
                  "the attest", file=sys.stderr)
            print("  job (the version stamp carries forward).", file=sys.stderr)
            return 1
        print("  Under immutable releases the result is a permanently sealed, "
              "incomplete", file=sys.stderr)
        print("  release and a spent version number. Tag a commit that carries the "
              "draft-then-seal", file=sys.stderr)
        print("  pipeline instead (re-run tools/maintainer/release_batch.sh against "
              "a main that has it).", file=sys.stderr)
        return 1

    if args.tag:
        # The ONLY endorsed source of a tag command is a passing probe, and the
        # command it prints is pinned to the SHA that was just checked.
        print(f"check_release_pipeline: OK {args.tag} may be cut at {args.sha} - that "
              "commit assembles into a draft, gates the asset set and seals last; the "
              "tag is uncut, its number is not retired, and the commit stamps that "
              "exact version.")
        print(f"  git tag {args.tag} {args.sha} && git push origin {args.tag}")
        return 0

    print(f"check_release_pipeline: OK {where} assembles into a draft, gates the "
          "asset set, and seals last; safe to tag.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
