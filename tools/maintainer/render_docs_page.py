#!/usr/bin/env python3
"""Render docs/skills/<slug>.md (the Jekyll site page) from page.json + the
registry entry in tools/maintainer/skills.json.

This is the single, repo-side renderer for skill pages. It was ported verbatim
from msp-skills-publish's onboard.py (render_docs_skill_page) so that EVERY
regeneration path - the publish skill's scaffold, a live-verified badge flip,
the catalog CI job - produces the same bytes from the same inputs. Before this
module existed, a verify_live.py flip updated the catalog + README badge but
left the docs page badge stale, because only onboard.py knew how to render it.

Fully deterministic and re-renderable: ALL prose lives in page.json; this
module owns only structure. TODOs in page.json flow into the page and are
blocked by check_no_todos until the agent fills them.

Usage:
    python3 tools/maintainer/render_docs_page.py             # all connector skills
    python3 tools/maintainer/render_docs_page.py halopsa     # one slug

Pure stdlib. Invoked automatically by build-catalog.py.
"""

from __future__ import annotations

import html
import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import registry  # noqa: E402  (local tools/ module)
import install_refs  # noqa: E402  (local tools/ module)
import backup_vendor_note  # noqa: E402  (local tools/ module)

ROOT = registry.ROOT

# Owner/repo come from the registry so generated pages stay correct on a fork.
# OWNER_TITLE is the GitHub org's canonical display case (Servosity).
OWNER, REPO = registry.owner_repo()
OWNER_TITLE = OWNER[:1].upper() + OWNER[1:]

# The 60-second receipt form every "awaiting" badge invites MSPs to. ONE
# constant so the real form URL can be swapped in a single edit when it ships.
RECEIPT_FORM_URL = "https://msp-skills.compoundingteams.com/verified/#receipt"


def verified_code(entry: dict) -> tuple[str | None, str | None]:
    """(state, version) of a live-verified badge against the shipped code:
    'current' when the code it verified (live_verified.verified_cli_hash) is
    the code of the newest cut (cli_hash_at_release), 'changed' when the
    release carries different code, 'unknown' when no version was recorded.
    (None, None) for a skill that is not live-verified. Registry-only, so the
    catalog drift gate reproduces it on any checkout."""
    lv = entry.get("live_verified") or {}
    if not isinstance(lv, dict) or lv.get("status") != "live-verified":
        return None, None
    version, h = lv.get("verified_version"), lv.get("verified_cli_hash")
    if not (version and h):
        return "unknown", None
    return ("current" if h == entry.get("cli_hash_at_release") else "changed"), version


def attribution(lv: dict) -> str:
    """Who confirmed a live-verified badge: the recorded name, else the
    wording docs/_includes/verification-badge.html derives from the receipt's
    source, so an external MSP's receipt is never credited to the maintainer
    and a maintainer receipt is never presented as an outside MSP's."""
    if lv.get("verified_by"):
        return lv["verified_by"]
    return {"self": "Servosity (maintainer)", "github": "an MSP via GitHub report",
            "circle": "an MSP in the Compounding Teams community"}.get(lv.get("source"), "a real MSP")


def verified_note(entry: dict) -> str:
    """The sentence a badge carries when it does not cover the shipped code."""
    state, version = verified_code(entry)
    if state == "changed":
        return f" Verified on v{version}; the current release has changed since."
    if state == "unknown":
        return " The version it verified was not recorded."
    return ""


def banner(vendor: str, owner: str, first_party: bool) -> str:
    if first_party:
        return (
            f"> Published by {vendor} Inc. for MSP partners. {vendor} is a trademark of\n"
            f"> {owner}. Apache-2.0 licensed."
        )
    return (
        "> Independent, open source, inspectable. Every line of code is on GitHub\n"
        "> under Apache-2.0 - built for the MSP community, vendor-neutral by design.\n"
        f"> Not affiliated with, endorsed by, or sponsored by {owner}."
    )


def feedback_env_vars(skill_dir: Path) -> tuple[str, str] | None:
    """This connector's (AUTO_SEND, ENDPOINT) feedback variables, read from source.

    Both are needed to describe the path honestly, because the POST in
    feedback.go is gated on BOTH:

        if endpoint := feedbackEndpoint(); endpoint != "" && (send || feedbackAutoSend())

    AUTO_SEND on its own sends nothing, and the destination is whatever URL the
    operator puts in ENDPOINT - there is no default and no maintainer endpoint
    anywhere in the fleet (feedbackEndpoint() is a bare os.Getenv, and no
    goreleaser ldflags or workflow bakes one in). The prefix is NOT derivable
    from the slug (unifi-network reads UNIFI_*), so the page quotes what
    internal/cli/feedback.go actually calls os.Getenv on.
    """
    src = skill_dir / "cli" / "internal" / "cli" / "feedback.go"
    try:
        text = src.read_text(encoding="utf-8")
    except OSError:
        return None
    auto = re.search(r'os\.Getenv\("([A-Z0-9_]+_FEEDBACK_AUTO_SEND)"\)', text)
    endpoint = re.search(r'os\.Getenv\("([A-Z0-9_]+_FEEDBACK_ENDPOINT)"\)', text)
    if not auto or not endpoint:
        return None
    return auto.group(1), endpoint.group(1)


def serves_http(skill_dir: Path) -> bool:
    """Does this connector's MCP binary parse --transport, and so open a listener?

    6 of 65 do not: their main() calls server.ServeStdio directly, so the flag is
    inert and no listener exists to describe. Read from cmd/<slug>-mcp/main.go
    rather than assumed, because it is spec-driven and varies within one press
    version. See issue #241.
    """
    mains = sorted((skill_dir / "cli" / "cmd").glob("*-mcp/main.go"))
    if not mains:
        return False
    return 'flag.String("transport"' in mains[0].read_text(encoding="utf-8")


def sibling_links_block(slug: str, entry: dict) -> str:
    """Internal-links block: every OTHER connector in this skill's category,
    rendered from the registry so it can never go stale as connectors ship.
    Empty when the skill has no category or no category siblings."""
    cat = entry.get("category")
    if not cat:
        return ""
    sibs = [
        (s, m)
        for s, m in registry.skills().items()  # slug-sorted: deterministic
        if s != slug and not m.get("markdown_only") and m.get("category") == cat
    ]
    if not sibs:
        return ""
    links = " · ".join(
        f"[{m.get('display_name', m.get('vendor', s))}](/skills/{s}/)"
        for s, m in sibs
    )
    return (
        f"\n## More {cat} connectors\n\n"
        f"Run more than one {cat} tool, or comparing options? "
        f"These connectors work the same way: {links}\n"
    )


def render_page(slug: str) -> Path:
    """Render one skill's docs page and return the output path."""
    entry = registry.skills().get(slug)
    if entry is None:
        raise SystemExit(f"render_docs_page: unknown slug '{slug}'")
    if entry.get("markdown_only"):
        raise SystemExit(
            f"render_docs_page: '{slug}' is markdown-only and has no docs skill page"
        )
    skill_dir = registry.skill_path(slug)

    page_path = skill_dir / "page.json"
    if not page_path.exists():
        raise SystemExit(
            f"render_docs_page: {page_path} missing - every connector skill "
            "carries a page.json (the publish skill scaffolds a stub)"
        )
    page = json.loads(page_path.read_text(encoding="utf-8"))
    vendor = entry.get("vendor", slug)
    display = entry.get("display_name", vendor)
    # A connector that reaches other vendors' products (cipp -> Defender, Intune...)
    # names them where MSPs search: the page title and H1. MSPs searching
    # "Defender MCP" never type the wrapper's name.
    covers = entry.get("covers") or []
    headline = f"{display} ({', '.join(covers)})" if covers else display
    owner = entry.get("vendor_trademark_owner", vendor)
    first_party = bool(entry.get("first_party"))
    cli_bin = entry.get("cli_binary", f"{slug}-cli")
    # The connector's newest complete published release tag, or main before
    # its first one (install_refs.py).
    install_ref = install_refs.ref_for(slug)
    desc = ""
    mf = skill_dir / "manifest.json"
    if mf.exists():
        desc = json.loads(mf.read_text(encoding="utf-8")).get("description", "")
    lv = entry.get("live_verified") or {}
    if lv.get("status") == "live-verified":
        verified_by = attribution(lv)
        badge = (f"**✓ Live-verified by {verified_by}** against a production "
                 f"tenant · {lv.get('date', '')}")
        if lv.get("issue_url"):
            badge += f" · [receipt →]({lv['issue_url']})"
        badge += "." + verified_note(entry)
    else:
        badge = ("**Passes all 4 mechanical gates** (build · command-surface · "
                 "claims · install). Awaiting its first MSP receipt - "
                 f"[be the first, 60 seconds →]({RECEIPT_FORM_URL}).")
    # Beta and live-verified are mutually exclusive (verify_live.py --check):
    # the Status paragraph follows the badge instead of saying Beta on every page.
    if lv.get("status") == "live-verified":
        receipt = f" ([receipt]({lv['issue_url']}))" if lv.get("issue_url") else ""
        status_md = (f"Live-verified. Confirmed by {attribution(lv)} against their own production "
                     f"tenant{receipt}.{verified_note(entry)} More MSPs run it live in our weekly "
                     "**[Build Sessions](https://compoundingteams.com/build-sessions)**.")
    else:
        status_md = (f"Beta. Validated against the {display} API surface and being validated with "
                     "MSPs running it live against their own production tenants in our weekly "
                     "**[Build Sessions](https://compoundingteams.com/build-sessions)**.")

    # The literal direct answer AI search engines (and skimming MSP owners)
    # reward: the page answers its own title before anything else. Rendered as
    # the FIRST prose paragraph; check_aeo asserts it on every skill page.
    #
    # "never leaves your network" used to be stated here as an absolute. It is
    # not one: every connector ships `--deliver webhook:<url>` (65/65), a
    # <PREFIX>_FEEDBACK_ENDPOINT + <PREFIX>_FEEDBACK_AUTO_SEND pair (65/65), and
    # a `--transport http` listener (59/65). All three are opt-in and
    # operator-driven, which is what the wording now says - the claim is scoped,
    # not dropped.
    #
    # Asked for in the COMMENT THREAD on issue #240, not in that issue's body:
    # the body is three install-doc defects, and the maintainer comment adds a
    # fourth ("your client data never leaves your network", 65 pages) whose
    # suggested wording is "data stays local unless *you* route it somewhere".
    # docs/index.md and docs/why-msp-skills.md carry the same claim in their
    # comparison tables and are scoped to match, so the site states it once.
    direct_answer = (
        f"Yes - there is an MCP server for {display}. It's free, open source, "
        "and runs on your own machine, so your client data stays local unless "
        f"you route it somewhere yourself. It connects {display} to Claude, "
        "ChatGPT, Copilot, or any MCP-capable agent, and installs in about 60 "
        "seconds."
    )

    # The egress paths this connector actually ships, named so the safety FAQ
    # scopes its promise instead of asserting an absolute the binary contradicts.
    # Each is opt-in and operator-driven; none fires on its own.
    egress = ["`--deliver webhook:<url>` posts a command's output to a URL you name"]
    fb_vars = feedback_env_vars(skill_dir)
    if fb_vars:
        auto, endpoint = fb_vars
        egress.append(
            f"`{auto}=true` posts feedback you typed to the URL in `{endpoint}` "
            f"(with no endpoint set, `feedback` only writes a local file)"
        )
    if serves_http(skill_dir):
        egress.append("`--transport http` opens a local MCP listener you then choose "
                      "whether to expose")
    noun, quantifier = {
        1: ("One path", "and it is"),
        2: ("Two paths", "both"),
        3: ("Three paths", "all"),
    }.get(len(egress), (f"{len(egress)} paths", "all"))
    egress_sentence = (f"{noun} can move data off the machine, {quantifier} opt-in: "
                       + "; ".join(egress) + ".")

    # Two generator-level FAQs every skill page carries (AEO: the exact
    # questions MSPs type into AI search), ahead of the page.json FAQs.
    gen_faqs = [
        {
            "q": f"Is there an MCP server for {display}?",
            "a": (
                f"Yes - this one. A free, open source MCP server and Claude Code "
                f"Skill for {display}, built for MSPs. It runs locally on your "
                "machine, works with Claude, ChatGPT, Copilot, and any "
                "MCP-capable agent, and installs in about 60 seconds."
            ),
        },
        {
            "q": f"Is the {display} MCP server safe for client data?",
            "a": (
                "Yes, by design - and the exceptions are ones you switch on "
                "yourself. The CLI, the MCP server, and any local data mirror run "
                "on your own machine, and nothing is sent to MSP Skills or any "
                f"third party unless you ask for it. {egress_sentence} "
                # page.json `credentials_note` replaces the default clause for a
                # connector that caches secrets on disk (connectwise-rmm).
                f"{page.get('credentials_note') or 'Credentials stay in your environment'}, and every command is "
                "safety-tiered (read, write, destructive) so your agent only gets "
                "the permissions you grant. Full policy in the safety model on "
                "this page."
            ),
        },
    ]
    faqs = gen_faqs + page.get("faqs", [])

    fm_faqs = "".join(
        f"  - q: {json.dumps(f['q'])}\n    a: {json.dumps(f['a'])}\n"
        for f in faqs
    )
    fm_howto = (
        f'  - name: "Run the one-line installer"\n'
        f'    text: "macOS/Linux: bash <(curl -fsSL https://raw.githubusercontent.com/{OWNER_TITLE}/{REPO}/{install_ref}/skills/{slug}/install.sh) - Windows PowerShell: iwr -useb https://raw.githubusercontent.com/{OWNER_TITLE}/{REPO}/{install_ref}/skills/{slug}/install.ps1 | iex"\n'
        f'  - name: "Authenticate"\n'
        f'    text: "Enter your {display} credentials once, then run {cli_bin} doctor to check the install."\n'
        f'  - name: "Ask your first question"\n'
        f'    text: "Ask your AI agent a {display} question in plain language; it runs {cli_bin} for you."\n'
    )

    insteads = "\n".join(
        f"**Instead of** {i['instead']}\n"
        f"**just ask:** *\"{i['say']}\"*\n"
        + (f"<sub>Your agent runs: <code>{html.escape(i['cli'], quote=False)}</code></sub>\n" if i.get("cli") else "")
        for i in page.get("instead_of_say", [])
    )
    video_section = ""
    if entry.get("has_video"):
        video_section = f"""
## See it in 30 seconds

<video controls preload="metadata" style="width:100%; max-width:960px; border-radius:12px;" poster="/assets/social/{slug}/wide-1200x630.png" src="/assets/video/{slug}/demo-30s.mp4">Your browser does not support the video tag. <a href="/assets/video/{slug}/demo-30s.mp4">Watch the 30-second demo</a>.</video>

<sub>Demo data is simulated. Every command shown exists in the real CLI.</sub>
"""
    outcomes_rows = "\n".join(
        f"| {o['question']} | `{o['command']}` |" for o in page.get("outcomes", [])
    )
    # Backup/DR connectors point back to Servosity's own first-party connector
    # (Damien 2026-06-08: always name Servosity where backup/DR is discussed).
    # Neutral self-promotion - says nothing about the host vendor. `not
    # first_party` keeps Servosity's own page from pointing at itself.
    first_party_note = ""
    if entry.get("category") == "Backup/DR" and not first_party:
        first_party_note = (
            "\n> **Also from Servosity.** Backup & DR is Servosity's own field - "
            "the first-party [Servosity connector](/skills/servosity/) brings "
            "this same fleet-wide, local-mirror approach (fleet attention, stale "
            "backups, restores, QBR reporting) to Servosity Backup and DR.\n"
        )
    # "Comparing backup vendors?" - one source (backup_vendor_note.json), also
    # written into the README by backup_vendor_note.py. Sits right after the
    # first-party callout; "" for every connector the note does not apply to.
    vendor_note = backup_vendor_note.docs_block(slug, entry)
    pains = "\n".join(f"- {p}" for p in page.get("pain_points", []))
    faq_md = "\n".join(f"### {f['q']}\n\n{f['a']}\n" for f in faqs)
    tiers = "\n".join(
        f"| {t['tier']} | {t['examples']} | {t['policy']} |"
        for t in page.get("safety_tiers", [])
    )
    siblings = sibling_links_block(slug, entry)

    text = f"""---
layout: default
title: "{headline} MCP Server - Free, Open Source, Runs Locally | MSP Skills"
description: {json.dumps(desc or f"Free Claude Code Skill and MCP server for {display}. Built for MSP owners.")}
permalink: /skills/{slug}/
skill_name: "{display} MCP"
image: /assets/social/{slug}/wide-1200x630.png
verification: {lv.get('status', 'awaiting')}
faqs:
{fm_faqs}howto:
{fm_howto}---

# The {headline} MCP Server - free, local, built for MSPs

{banner(vendor, owner, first_party)}

{badge}

{direct_answer}

{page.get('outcome_intro', '')}

<sub>New to the term? An **MCP server** is the same thing ChatGPT calls an app or connector, Claude on the web calls a connector, and Claude Code calls a Skill. [One thing, many names →](/what-is-an-mcp-server/)</sub>

[Install in 60s →](#install){{: .btn .btn-primary}} &nbsp; [View on GitHub →](https://github.com/{OWNER}/{REPO}/tree/main/skills/{slug}){{: .btn}}

## Instead of clicking through {display}, just ask

{insteads}
{video_section}
## What it does

| Question your MSP keeps asking | Command your agent runs |
| --- | --- |
{outcomes_rows}

Full command reference at [github.com/{OWNER}/{REPO}/blob/main/skills/{slug}/guide.md](https://github.com/{OWNER}/{REPO}/blob/main/skills/{slug}/guide.md).

## What makes this one different

{page.get('different_vs_wrappers', '')}

{page.get('different_vs_vendor', '')}
{first_party_note}{vendor_note}
## The pain this closes

{pains}

## Install

Works in any of these agents - pick yours:

| Agent | Quick install |
| --- | --- |
| **Claude Desktop** | [Step-by-step →](/integrations/claude-desktop/) |
| **ChatGPT** (desktop app) | [Step-by-step →](/integrations/chatgpt/) |
| **Claude Code** | [Step-by-step →](/integrations/claude-code/) |
| **Codex CLI** | [Step-by-step →](/integrations/codex/) |
| Cursor, Windsurf, Cline, Continue, Zed, Copilot, Gemini, Hermes, OpenClaw | [Which agent? →](/which-agent/) |

**Quickest path** for everyone else (terminal):

**macOS / Linux:**

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/{OWNER}/{REPO}/{install_ref}/skills/{slug}/install.sh)
```

**Windows (PowerShell):**

```powershell
iwr -useb https://raw.githubusercontent.com/{OWNER}/{REPO}/{install_ref}/skills/{slug}/install.ps1 | iex
```

{page.get('auth_note', f'After install, authenticate once with your {display} credentials, then verify with `{cli_bin} --version`.')}

## Safety model

| Tier | Examples | Recommended agent policy |
| --- | --- | --- |
{tiers}

{page.get('governance_summary', '')} Full details in [governance.md](https://github.com/{OWNER}/{REPO}/blob/main/skills/{slug}/governance.md).

## Frequently asked questions

{faq_md}
{siblings}
## Status

{status_md}

Build Sessions are free and stay free - [The Build Room](https://compoundingteams.com) is where the deep work happens.

---

**Standards.** Conforms to the open [Agent Skills spec](https://agentskills.io) (Anthropic, Dec 2025; 40+ agents). MCP-compatible - works with any MCP-capable agent including [Hermes](https://hermes-agent.nousresearch.com). OpenClaw-ready (frontmatter pre-wired, awaiting OpenClaw launch).

Maintained by [Servosity](https://www.servosity.com) for the MSP community. Apache-2.0 licensed. Built with [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press).
"""
    out = ROOT / "docs" / "skills" / f"{slug}.md"
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(text, encoding="utf-8")
    return out


def connector_slugs() -> list[str]:
    return [s for s, m in registry.skills().items() if not m.get("markdown_only")]


def main(argv: list[str]) -> int:
    slugs = argv or connector_slugs()
    for slug in slugs:
        out = render_page(slug)
        print(f"Rendered {out.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
