#!/usr/bin/env python3
"""Refresh the generator identity chain after a Go-pin-only change (0020 MADR S24).

go.mod and tools/versions.json are byte-pinned generator inputs. This is the standing route for a change
that touches only the Go pins and the conformance npm pin: the go and toolchain lines, the tidy moves of a
requirement between the direct and indirect blocks, and the four tool pins in tools/versions.json (go.floor,
go.toolchain, lint.golangci-lint.built-with-go and, since 0027 N5, conformance.npm). It refuses every other
input change, then refreshes the derived identities and publishes through mcpgen generate.

    python3 -B scripts/refresh_generation_pins.py --base <commit> --label <NNNN>

Run publication on the live checkout under its heavy-run queue. Python 3.12 standard library only.
"""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import sys
import tempfile

from gate_common import report, run
from qualify_r4 import go_json
from review_r5_generation import reviewed_api

ROOT = Path(__file__).resolve().parent.parent
PINS = "tools/versions.json"
PROFILE = "schema/generation-profile.json"
SDK_MAP = "schema/sdk-map.json"
PINS_GO = "cmd/mcpgen/internal/profile/pins.go"
MIGRATION = "tools/r2-candidate-migration.json"
# The go.mod fields that are Go pins. Everything else `go mod edit -json` reports is compared,
# GoDebug, Tool and Ignore included (0020 S24, owner QB); a field added later is compared too.
IGNORED = ("Go", "Toolchain")
MASKED_PINS = (("go", "floor"), ("go", "toolchain"), ("lint", "golangci-lint", "built-with-go"),
               ("conformance", "npm"))


def original(root: Path, base: str, name: str) -> bytes:
    result = run(["git", "show", base + ":" + name], root)
    if result.returncode:
        raise ValueError("base file unavailable: " + name)
    return result.stdout.encode()


def module_document(root: Path, body: bytes) -> dict:
    """`go mod edit -json` of the given go.mod bytes, normalised to what a Go-pin change may touch."""
    with tempfile.TemporaryDirectory(prefix="mcp-refresh-mod-") as directory:
        scratch = Path(directory)
        (scratch / "go.mod").write_bytes(body)
        result = run(["go", "mod", "edit", "-json", str(scratch / "go.mod")], scratch)
        if result.returncode:
            raise ValueError("go mod edit -json failed: " + result.stdout + result.stderr)
    document = {key: value for key, value in json.loads(result.stdout).items() if key not in IGNORED}
    document["Require"] = sorted(({key: value for key, value in row.items() if key != "Indirect"}
                                  for row in document.get("Require") or []), key=lambda row: row["Path"])
    return document


def masked_pins(body: bytes) -> dict:
    document = json.loads(body)
    for path in MASKED_PINS:
        node = document
        for key in path[:-1]:
            node = node[key]
        if path[-1] not in node:
            raise ValueError(PINS + " lacks " + ".".join(path))
        node[path[-1]] = None
    return document


def sdk_context(root: Path, baseline: dict, go_mod: bytes, go_sum: bytes) -> str:
    """sha256 of go.mod, go.sum, then each *.go of the SDK mcp package: name, NUL, body (sdkmap/audit.go)."""
    result = run(["go", "list", "-m", "-json", baseline["module"]], root)
    if result.returncode:
        raise ValueError(result.stdout + result.stderr)
    module = json.loads(result.stdout)
    if module.get("Version") != baseline["version-pinned"] or module.get("Sum") != baseline["sdk-module-sum"] or module.get("Replace"):
        raise ValueError("SDK module/version/source checksum changed")
    files = sorted((Path(module["Dir"]) / "mcp").glob("*.go"), key=lambda path: path.name)
    if not files:
        raise ValueError("SDK source inventory is empty")
    digest = hashlib.sha256(go_mod + go_sum)
    for path in files:
        digest.update(path.name.encode() + b"\0" + path.read_bytes())
    return digest.hexdigest()


def serialised(document: dict) -> bytes:
    return (json.dumps(document, indent=2) + "\n").encode()


def plan(root: Path, base: str) -> dict[str, bytes]:
    """Steps 1 to 3 with no write: refuse anything but a Go-pin change, return each derived file's new bytes."""
    base_mod = original(root, base, "go.mod")
    current_mod = (root / "go.mod").read_bytes()
    if module_document(root, base_mod) != module_document(root, current_mod):
        raise ValueError("go.mod changes more than the Go pins and the tidy moves")
    base_sum = original(root, base, "go.sum")
    if (root / "go.sum").read_bytes() != base_sum:
        raise ValueError("go.sum differs from the base")
    if masked_pins((root / PINS).read_bytes()) != masked_pins(original(root, base, PINS)):
        raise ValueError(PINS + " changes more than the Go pins")
    base_profile = original(root, base, PROFILE)
    base_map = original(root, base, SDK_MAP)
    base_pins = original(root, base, PINS_GO).decode()
    for name, body in ((PROFILE, base_profile), (SDK_MAP, base_map)):
        if serialised(json.loads(body)) != body:
            raise ValueError(name + " does not re-serialise to its base bytes")
    mapping = json.loads(base_map)
    if sdk_context(root, mapping, base_mod, base_sum) != mapping["sdk-context-sha256"]:
        raise ValueError("SDK source differs from the reviewed baseline")
    mapping["sdk-context-sha256"] = sdk_context(root, mapping, current_mod, base_sum)
    new_map = serialised(mapping)
    profile = json.loads(base_profile)
    inputs = {"go.mod": current_mod, "go.sum": base_sum, PINS: (root / PINS).read_bytes(), SDK_MAP: new_map}
    for name, body in inputs.items():
        profile["files"][name].update(bytes=len(body), sha256=hashlib.sha256(body).hexdigest())
    new_profile = serialised(profile)
    old_digest = hashlib.sha256(base_profile).hexdigest()
    if base_pins.count(old_digest) != 1:
        raise ValueError(PINS_GO + " does not hold the base profile digest exactly once")
    new_pins = base_pins.replace(old_digest, hashlib.sha256(new_profile).hexdigest(), 1)
    expected = {SDK_MAP: new_map, PROFILE: new_profile, PINS_GO: new_pins.encode()}
    bases = {SDK_MAP: base_map, PROFILE: base_profile, PINS_GO: base_pins.encode()}
    for name, body in expected.items():
        if (root / name).read_bytes() not in (bases[name], body):
            raise ValueError(name + " has an edit beyond the derived identities")
    return expected


def check_api(baseline: dict, candidate: dict) -> None:
    reviewed_api(baseline, candidate)


def refresh_profile_digest(root: Path, digest: str) -> None:
    """0027 N4: a pin change that moves no generated file still moves the profile; the record follows it."""
    path = root / MIGRATION
    record = json.loads(path.read_bytes())
    if record["profile-sha256"] == digest:
        return
    record["profile-sha256"] = digest
    body = serialised(record)
    path.write_bytes(body)
    if path.read_bytes() != body:
        raise ValueError("migration record profile digest update did not land")


def publish(root: Path, base: str, label: str) -> str:
    cwd = root / "cmd/mcpgen"
    inspect = run(["go", "run", ".", "inspect", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    if inspect.returncode:
        raise ValueError(inspect.stdout + inspect.stderr)
    api = json.loads(inspect.stdout)["data"]["api.json"]
    check_api(json.loads(original(root, base, "protocol/api.json")), api)
    check = run(["go", "run", ".", "check", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    data = json.loads(check.stdout)["data"]
    migration = data["migration"]
    changed = {name for name, value in migration["proposed-sha256"].items() if migration["previous-sha256"].get(name) != value}
    if check.returncode == 0 and not changed and not data["drift"] and not data["unowned"] and not data["interrupted"]:
        refresh_profile_digest(root, migration["profile-sha256"])
        return "generation already installed"
    if changed != {"api.json", "generated-manifest.json"} or set(data["drift"]) != changed or data["unowned"] or data["interrupted"]:
        raise ValueError("candidate drift exceeds the exact provenance update")
    if migration["proposed-sha256"]["api.json"] != hashlib.sha256(go_json(api)).hexdigest():
        raise ValueError("candidate API bytes differ from inspected exact metadata")
    reports = migration["compile-qualification"]
    targets = {"windows/amd64", "linux/amd64", "darwin/arm64"}
    if check.returncode != 1 or len(reports) != 2 or {r["candidate"] for r in reports} != {".", "cmd/mcpgen"}:
        raise ValueError("incomplete candidate module qualification")
    for module in reports:
        if (not module["passed"] or len(module["targets"]) != 3 or {t["target"] for t in module["targets"]} != targets
                or any(not t["package"] or not t["tests"] for t in module["targets"])):
            raise ValueError("incomplete candidate package/test qualification")
    previous = original(root, base, MIGRATION)
    archive = root / ("tools/r2-candidate-migration-pre-" + label + ".json")
    if archive.exists() and archive.read_bytes() != previous:
        raise ValueError("the pre-" + label + " migration archive differs")
    archive.write_bytes(previous)
    body = (json.dumps(migration, indent=2) + "\n").encode()
    (root / MIGRATION).write_bytes(body)
    if (root / MIGRATION).read_bytes() != body:
        raise ValueError("migration record update did not land")
    publication = run(["go", "run", ".", "generate", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    if publication.returncode:
        raise ValueError(publication.stdout + publication.stderr)
    for name, digest in migration["proposed-sha256"].items():
        if hashlib.sha256((root / "protocol" / name).read_bytes()).hexdigest() != digest:
            raise ValueError("published bytes differ: " + name)
    final = run(["go", "run", ".", "check", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    if final.returncode:
        raise ValueError("go run . check after publication: " + final.stdout + final.stderr)
    return "identities refreshed; six native-target compile reports passed; published and checked"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base", required=True, help="commit whose generator inputs are the reviewed baseline")
    parser.add_argument("--label", required=True, help="record number for the archive name, for example 0020")
    args = parser.parse_args(argv)
    if not re.fullmatch("[0-9]{4}", args.label):
        return int(bool(report("refresh.generation-pins", ["--label must be four digits"])))
    try:
        expected = plan(ROOT, args.base)
        for name, body in expected.items():
            if (ROOT / name).read_bytes() != body:
                (ROOT / name).write_bytes(body)
            if (ROOT / name).read_bytes() != body:
                raise ValueError(name + " update did not land")
        detail = publish(ROOT, args.base, args.label)
    except (OSError, ValueError, KeyError, TypeError) as error:
        return int(bool(report("refresh.generation-pins", [str(error)])))
    return int(bool(report("refresh.generation-pins", [], detail)))


if __name__ == "__main__":
    sys.exit(main())
