#!/usr/bin/env python3
"""Which git ref the one-line installers are fetched from, per connector.

Every connector's install one-liner is a `curl | bash` (or `iwr | iex`) of
`https://raw.githubusercontent.com/<owner>/<repo>/<ref>/skills/<dir>/install.sh`.
With `<ref>` = `main`, the script a user executes is whatever main holds at that
second: any commit that reaches main runs on every machine that installs next,
with no release, no seal and no attestation in between. With `<ref>` = the
connector's newest COMPLETE PUBLISHED release tag, the script is the one that
release sealed: under immutable releases that tag can no longer be moved or
deleted.

The tag per slug lives in ONE tree file, docs/_data/install_refs.json, and every
renderer reads it from there, so a pull request regenerates the same bytes on
any machine. The file stores only the version (`"halopsa": "v0.2.26"`); the tag
is `<slug>-<version>`. A whole tag next to its slug reads to a secret scanner
as an API key whenever the slug contains "api" (the netsapiens entry tripped
gitleaks' generic-api-key rule), and a semver alone is too short to. Only `build-catalog.py --released-tags FILE` writes it, and
catalog.yml passes FILE as the API's list of complete published releases
(check_release_assets.py --admit-published), after every Release run that
succeeded, on a release deleted or unpublished, and weekly. So the ref advances
with each sealed release, exactly like the README `.mcpb` pins, and a tag that
fronts a stranded draft or an incomplete release is never written.

A connector with no complete published release has no entry, and its URLs stay
on `main`. There is no tag to point at, and its installer cannot install
anything yet: install.sh resolves the connector's newest release at run time and
stops when there is none. The entry appears with the first sealed release.

check_pinned_artifacts.py is the gate: every installer URL must carry exactly the
ref this file names (or `main` when it names none), every named tag must exist,
and, with the network, must be a published release with its complete asset set.
"""

from __future__ import annotations

import json
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import registry  # noqa: E402  (local tools/ module)

ROOT = registry.ROOT
REFS_FILE = ROOT / "docs" / "_data" / "install_refs.json"
REFS_REL = "docs/_data/install_refs.json"

# An installer URL for a connector in this repo. The ref is a tag or branch name
# (or the refs/heads|tags/ long form); a templated one carries a $ or { and is
# not matched. Scheme and host match in any case: `RAW.GitHubUserContent.com`
# reaches the same file, so it must not slip past the gate.
URL_RE = re.compile(
    r"(?i:https?://raw\.githubusercontent\.com)/(?P<owner>[A-Za-z0-9._-]+)/(?P<repo>[A-Za-z0-9._-]+)/"
    r"(?P<ref>(?:refs/(?:heads|tags)/)?[A-Za-z0-9._-]+)/skills/(?P<dir>[A-Za-z0-9._-]+)/"
    r"(?P<script>install\.(?:sh|ps1))\b"
)
TAG_RE = re.compile(r"\A(?P<slug>[a-z0-9][a-z0-9.-]*)-v(?P<version>\d+\.\d+\.\d+)\Z")
DEFAULT_REF = "main"


def from_file(data: object) -> dict[str, str]:
    """File form {slug: "v<x.y.z>"} -> {slug: tag}, built exactly as the Liquid
    include builds it. Any other value (a whole tag, `latest`) therefore yields
    a non-tag the gate refuses, never a tag that renders differently."""
    if not isinstance(data, dict) or not all(
            isinstance(k, str) and isinstance(v, str) for k, v in data.items()):
        raise ValueError(f"{REFS_REL} must be a JSON object of slug -> version")
    return {k: f"{k}-{v}" for k, v in data.items()}


def load(path: Path = REFS_FILE) -> dict[str, str]:
    """{slug: tag}. A missing file is an empty map (every URL stays on main)."""
    if not path.exists():
        return {}
    return from_file(json.loads(path.read_text(encoding="utf-8")))


def newest(released: list[str], slugs: set[str]) -> dict[str, str]:
    """{slug: highest `<slug>-v<x.y.z>` in `released`} for the given slugs."""
    best: dict[str, tuple[tuple[int, ...], str]] = {}
    for tag in released:
        m = TAG_RE.match(tag)
        if not m or m.group("slug") not in slugs:
            continue
        ver = tuple(int(n) for n in m.group("version").split("."))
        slug = m.group("slug")
        if slug not in best or ver > best[slug][0]:
            best[slug] = (ver, tag)
    return {slug: tag for slug, (_v, tag) in sorted(best.items())}


def write(refs: dict[str, str], path: Path = REFS_FILE) -> None:
    """Store {slug: tag} as {slug: version}."""
    out = {}
    for slug, tag in sorted(refs.items()):
        m = TAG_RE.match(tag)
        if not m or m.group("slug") != slug:
            raise ValueError(f"install_refs: {slug} -> {tag!r} is not a {slug}-v<x.y.z> tag")
        out[slug] = "v" + m.group("version")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(out, indent=2) + "\n", encoding="utf-8")


def ref_for(slug: str, refs: dict[str, str] | None = None) -> str:
    return (load() if refs is None else refs).get(slug, DEFAULT_REF)


def rewrite(text: str, refs: dict[str, str], owner: str, repo: str) -> str:
    """Repoint the ref of every installer URL for THIS repo in `text` at the ref
    `refs` names for its connector. Owner casing and everything else are left as
    authored; a directory no registry entry owns gets `main`."""
    def sub(m: re.Match) -> str:
        if m.group("owner").lower() != owner.lower() or m.group("repo").lower() != repo.lower():
            return m.group(0)
        want = refs.get(registry.slug_for_dir(m.group("dir")), DEFAULT_REF)
        start, end = m.span("ref")
        base = m.start()
        whole = m.group(0)
        return whole[:start - base] + want + whole[end - base:]
    return URL_RE.sub(sub, text)


def files_with_urls() -> list[str]:
    """Every tracked text file carrying an installer URL (repo-relative)."""
    p = subprocess.run(["git", "-C", str(ROOT), "ls-files", "-z"], capture_output=True, text=True)
    if p.returncode != 0:
        raise SystemExit(f"install_refs: cannot list tracked files: {p.stderr.strip()}")
    out = []
    for rel in p.stdout.split("\0"):
        if not rel:
            continue
        try:
            text = (ROOT / rel).read_text(encoding="utf-8")
        except (OSError, UnicodeDecodeError):
            continue
        if "raw.githubusercontent.com" in text.lower() and URL_RE.search(text):
            out.append(rel)
    return out


def sync_tree(refs: dict[str, str]) -> list[str]:
    """Rewrite every tracked file's installer URLs; return the files changed."""
    owner, repo = registry.owner_repo()
    changed = []
    for rel in files_with_urls():
        f = ROOT / rel
        text = f.read_text(encoding="utf-8")
        new = rewrite(text, refs, owner, repo)
        if new != text:
            f.write_text(new, encoding="utf-8")
            changed.append(rel)
    return changed


if __name__ == "__main__":
    # `--list-files`: catalog.yml adds these to the files its bot commits.
    if sys.argv[1:] == ["--list-files"]:
        print("\n".join([REFS_REL, *files_with_urls()]))
        sys.exit(0)
    print("usage: install_refs.py --list-files", file=sys.stderr)
    sys.exit(2)
