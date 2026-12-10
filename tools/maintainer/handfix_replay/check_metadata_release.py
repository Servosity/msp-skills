#!/usr/bin/env python3
"""Generate the offline read fixture with a released press binary, replay and test it."""
import argparse
import json
import re
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
import replay_handfixes as replay


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("press", type=Path)
    parser.add_argument("version", choices=("4.35.6", "4.36.2"))
    parser.add_argument("--typed-only", action="store_true", help="exercise the endpoint-mirror print without orchestration")
    parser.add_argument("--ordinary", action="store_true", help="check an endpoint mirror without pagination declarations")
    args = parser.parse_args()
    if args.ordinary and not args.typed_only:
        parser.error("--ordinary requires --typed-only")
    with tempfile.TemporaryDirectory(prefix="press-metadata-") as tmp:
        root = Path(tmp)
        skill = root / "skills/probe"
        cli = skill / "cli"
        skill.mkdir(parents=True)
        spec = HERE / "metadata_page_fixture.yaml"
        if args.ordinary:
            spec = root / "ordinary.yaml"
            spec.write_text(re.sub(r"^        pagination:.*\n", "", (HERE / "metadata_page_fixture.yaml").read_text(), flags=re.M))
        subprocess.run([str(args.press.resolve()), "generate", "--name", "probe", "--spec",
                        str(spec), "--output", str(cli), "--owner", "Fixture",
                        "--mcp-orchestration", "endpoint-mirror" if args.typed_only else "code", "--validate=false"], check=True)
        meta = json.loads((cli / ".printing-press.json").read_text())
        assert meta["printing_press_version"] == args.version
        (skill / "press").mkdir()
        (skill / "press/.printing-press.json").write_text(json.dumps(meta))
        (skill / "manifest.json").write_text(json.dumps({"slug": "probe", "printing_press_version": args.version,
                                                        "press_provenance": {"printing_press_version": args.version}}))
        ids = {"metadata-page-budget"} if args.typed_only else {"metadata-page-budget", "unpaged-mcp-read"}
        reference = json.loads((HERE.parents[2] / "skills/rewst/handfixes.json").read_text())
        entries = [e for e in reference["handfixes"] if e["id"] in ids]
        for entry in entries:
            entry["asserts"] = [a for a in entry["asserts"] if not a["file"].endswith("/metadata_dispatch_test.go")]
            if args.typed_only:
                entry["asserts"] = [a for a in entry["asserts"] if not a["file"].endswith(("/code_orch.go", "/post_page_query_test.go"))]
        ledger = skill / "handfixes.json"
        ledger.write_text(json.dumps({"slug": "probe", "handfixes": entries}, indent=2) + "\n")
        registry = json.loads((HERE.parent / "fleet_handfixes.json").read_text())
        registry["handfixes"] = {i: registry["handfixes"][i] for i in ids}
        registry["floors"] = {}
        replay.chf.SKILLS = root / "skills"
        def without_paged_get(source):
            # Keep the other GET and the POST registrations live.
            pattern = r"^\ts\.AddTool\(\n.*?^\t\)\n"
            return re.sub(pattern, lambda m: "" if 'makeAPIHandler("GET", "/records"' in m[0] else m[0],
                          source, flags=re.M | re.S)

        def missing_inventory_cases():
            tools_file = cli / "internal/mcp/tools.go"
            inventory = cli / "tools-manifest.json"
            previous_source, previous_inventory = tools_file.read_text(), inventory.read_text()
            try:
                for name, route in (("records_list", "/records"), ("inboxes_entries_list", "/shared")):
                    desc = json.loads(previous_inventory)
                    assert any(row["name"] == name and row["path"] == route for row in desc["tools"])
                    desc["tools"] = [row for row in desc["tools"] if row["name"] != name]
                    inventory.write_text(json.dumps(desc))
                    missing = re.sub(r"^\ts\.AddTool\(\n.*?^\t\)\n",
                                     lambda m: "" if f'mcplib.NewTool("{name}"' in m[0] else m[0],
                                     previous_source, flags=re.M | re.S)
                    assert missing != previous_source and 'mcplib.NewTool("outboxes_entries_list"' in missing
                    for source in (previous_source, missing):
                        tools_file.write_text(source)
                        yield route
            finally:
                tools_file.write_text(previous_source)
                inventory.write_text(previous_inventory)

        # Expected-site damage must never be mistaken for a typed-only print.
        dispatcher = "cli/internal/mcp/code_orch.go"
        entry = next(e for e in entries if e["id"] == "metadata-page-budget")
        assert (skill / dispatcher).exists() != args.typed_only
        for missing, expected in ((dispatcher, {"asserts": [{"file": dispatcher}]}),
                                  ("cli/internal/mcp/tools.go", entry)):
            damaged = replay.Plan(root, "probe", "HEAD", {})
            damaged.texts[missing] = None
            replay.r_metadata_page(damaged, "metadata-page-budget", expected)
            assert damaged.needs_hand, missing
        damaged = replay.Plan(root, "probe", "HEAD", {})
        damaged.texts[dispatcher] = "package mcp\n"
        replay.r_metadata_page(damaged, "metadata-page-budget", entry)
        assert damaged.needs_hand, "partial dispatcher"
        if args.typed_only:
            for route in missing_inventory_cases():
                damaged = replay.Plan(root, "probe", "HEAD", {})
                replay.r_metadata_page(damaged, "metadata-page-budget", entry)
                assert any(route in reason for _, reason in damaged.needs_hand), damaged.needs_hand
                assert not damaged.made
                gate = replay.chf.check_skill("probe", registry, only_ids={"metadata-page-budget"})
                assert any(route in reason and "GET" in reason for reason in gate), gate
            # Older endpoint mirrors had no generic _read note in bound.go.
            older = replay.Plan(root, "probe", "HEAD", {})
            rel = "cli/internal/mcp/bound/bound.go"
            older.texts[rel] = older.read(rel).replace("localPageListNote", "fixtureNativeNote")
            replay.r_metadata_page(older, "metadata-page-budget", entry)
            assert not older.needs_hand, older.needs_hand
            helper = older.read("cli/internal/mcp/bound/metadata_page.go")
            assert "localPageListNote" not in helper and "back to the same read" in helper
            damaged = replay.Plan(root, "probe", "HEAD", {})
            rel = "cli/internal/mcp/tools.go"
            damaged.texts[rel] = without_paged_get(damaged.read(rel))
            replay.r_metadata_page(damaged, "metadata-page-budget", entry)
            assert any("records_list" in reason for _, reason in damaged.needs_hand), damaged.needs_hand
        else:
            damaged = replay.Plan(root, "probe", "HEAD", {})
            rel = "cli/internal/mcp/tools.go"
            damaged.texts[rel] = damaged.read(rel).replace("\n\tRegisterCodeOrchestrationTools(s)\n", "\n")
            replay.r_metadata_page(damaged, "metadata-page-budget", entry)
            assert damaged.needs_hand, "disconnected fresh dispatcher"
        plan = replay.plan_connector(root, "probe", "HEAD", registry)
        assert not plan.needs_hand, plan.needs_hand
        for rel, content in plan.texts.items():
            if content != plan.orig.get(rel):
                dest = skill / rel
                dest.parent.mkdir(parents=True, exist_ok=True)
                dest.write_text(content)
                if dest.suffix == ".go":
                    subprocess.run(["gofmt", "-w", str(dest)], check=True)
        actual = json.loads(ledger.read_text())
        assert [e["id"] for e in actual.get("retired", [])] == ([] if args.typed_only else ["unpaged-mcp-read"])
        assert [e["id"] for e in actual["handfixes"]] == ["metadata-page-budget"]
        again = replay.plan_connector(root, "probe", "HEAD", registry)
        assert not again.needs_hand and not again.made, (again.needs_hand, again.made)
        assert not replay.failing_asserts(again, actual["handfixes"][0]["asserts"])
        if not args.typed_only:
            assert not replay.failing_asserts(again, registry["handfixes"]["unpaged-mcp-read"]["native_asserts"])
        # Exercise the installed marker fast path, including the independent
        # handfix gate. Each mutation exists only within this disposable print.
        def verify_installed(expected_good):
            checked = replay.plan_connector(root, "probe", "HEAD", registry)
            gate = replay.chf.check_skill("probe", registry, only_ids={"metadata-page-budget"})
            assert bool(checked.needs_hand) != expected_good, checked.needs_hand
            assert bool(gate) != expected_good, gate
            assert not checked.made, checked.made

        verify_installed(True)
        tools_file = cli / "internal/mcp/tools.go"
        original = tools_file.read_text()
        if args.typed_only:
            tools_file.write_text(original.replace("\n\t\tmakeAPIHandler(", "\n\t\tmissingRegisteredHandler("))
        else:
            tools_file.write_text(original.replace("\n\tRegisterCodeOrchestrationTools(s)\n", "\n"))
        verify_installed(False)
        tools_file.write_text(original)
        if args.typed_only:
            for _ in missing_inventory_cases():
                verify_installed(False)
            tools_file.write_text(without_paged_get(original))
            verify_installed(False)
            inventory = cli / "tools-manifest.json"
            original_inventory = inventory.read_text()
            for invalid in ([], {}, [None], [{"name": "records_list", "path": "/records"}],
                            [{"method": "GET", "path": "/records", "name": ""}],
                            [{"method": "read", "path": "/records", "name": "records_list"}]):
                inventory.write_text(json.dumps({"tools": invalid}))
                verify_installed(False)
                fresh = replay.Plan(root, "probe", "HEAD", {})
                assert not replay.check_metadata_topology(fresh, "metadata-page-budget", entry)
                assert not fresh.made
            inventory.write_text(original_inventory)
            tools_file.write_text(original)
            missing = skill / dispatcher
            missing.write_text("package mcp\n")
            verify_installed(False)
            missing.unlink()
        verify_installed(True)
        mcp = cli / "internal/mcp"
        if args.typed_only:
            test = replay.render("metadata_typed_dispatch_test.go.tmpl", **{"{{MODULE}}": "probe-pp-cli", "{{TOOL}}": "records_list",
                                                                         "{{PREFIX}}": "PROBE", "{{PATH}}": "/records"})
        else:
            test = (HERE / "metadata_release_dispatch_test.go.tmpl").read_text()
        if not args.ordinary:
            (mcp / "metadata_release_test.go").write_text(test)
            (mcp / "availability_test.go").write_text((HERE / "metadata_availability_dispatch_test.go.tmpl").read_text())
        modern = args.version == "4.36.2"
        (mcp / "metadata_version_test.go").write_text("package mcp\nconst releaseCarriesTotals = " + str(modern).lower() +
                                                       "\nconst releaseMirror = " + str(args.typed_only).lower() + "\n")
        # The fixture installs a budget for each synthetic endpoint in this throwaway module.
        (cli / "internal/cli/metadata_fixture.go").write_text('''package cli
import ("time"; "probe-pp-cli/internal/client"; "probe-pp-cli/internal/platform")
func init() {
    registerClientHook(func(c *client.Client) error {
        for _, class := range []string{"GET /local", "GET /records", "GET /records/nested", "POST /lookup", "POST /jobs/list", "POST /jobs/list/continue"} {
            if err := c.SetPlatformEndpointBudget(platform.EndpointBudget{Class:class, Steady:600, Interval:time.Minute,
                Burst:20, MaxAttempts:1, RetryBudget:time.Second}); err != nil { return err }
        }
        return nil
    })
}
''')
        (cli / "internal/platform/metadata_fixture.go").write_text('''package platform
import "strings"
func MetadataPageFixtureSession(cacheDir string) *Session {
    s := MetadataPageCleanSession(cacheDir)
    s.MarkOutputTruncated(TruncationReason{Kind:"fixture",Observed:strings.Repeat("v",27000)})
    return s
}
func MetadataPageCleanSession(cacheDir string) *Session {
    return &Session{GateOutcome:GateVerified, ObservedIdentity:map[string]string{"tenant":"fixture"},
        Paths:Paths{CacheDir:cacheDir}, outputMetadata:newOutputMetadataRecorder()}
}
''')
        subprocess.run(["go", "test", "-mod=mod", "-p", "2", "-count=1", "-v", "./internal/mcp/bound",
                        "./internal/mcp", "-run", "^Test(MetadataPage|ReleaseMetadataDispatch|TypedOnlyReleaseDispatch|ReadPostPageBudgetIdentity)"], cwd=cli, check=True)


if __name__ == "__main__":
    main()
