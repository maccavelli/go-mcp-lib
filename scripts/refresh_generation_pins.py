#!/usr/bin/env python3
"""Refresh the generator identity chain after a Go-pin-only change (0020 MADR S24).

go.mod and tools/versions.json are byte-pinned generator inputs. This is the standing route for a change
that touches only the Go pins and the conformance npm pin: the go and toolchain lines, the tidy moves of a
requirement between the direct and indirect blocks, and the four tool pins in tools/versions.json (go.floor,
go.toolchain, lint.golangci-lint.built-with-go and, since 0027 N5, conformance.npm). It refuses every other
input change, then refreshes the derived identities and publishes through mcpgen generate.

    python3 -B scripts/refresh_generation_pins.py --base <commit> --label <NNNN>

Since 0032 U5, --sdk <version> is the route for a go-sdk pin move. Run it after `go get` and `go mod tidy`. It accepts
exactly the go-sdk require line (plus the tidy moves), the go-sdk lines of go.sum (two removed, two added) and nothing
else in go.mod; it rewrites every hard-coded SDK version site named in SDK_PIN_SITES (each must hold exactly its
declared count of the old version), recomputes the SDK identities in schema/sdk-map.json, refreshes the profile and
ProfileSHA256, refuses on any old-version site outside the table (completeness scan), accepts an api.json change only
in the SDK identity fields and the per-target surfaces of aliased types (printed for review), and publishes.

    python3 -B scripts/refresh_generation_pins.py --base <commit> --label <NNNN> --sdk <version>

Run publication on the live checkout under its heavy-run queue. Python 3.12 standard library only.
"""

from __future__ import annotations

import argparse
from collections import Counter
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
SDK_MODULE = "github.com/modelcontextprotocol/go-sdk"
SEMANTICS = "schema/semantics.json"
# 0032 U5: every hard-coded SDK version site and the exact count of old-version occurrences expected there.
# A site whose count differs is refused; a site missing from this table is caught by the completeness scan.
SDK_PIN_SITES = (
    ("cmd/mcpgen/internal/sdkmap/sdkmap.go", 1),
    ("cmd/mcpgen/internal/sdkmap/audit.go", 1),
    ("cmd/mcpgen/generate.go", 1),
    ("cmd/mcpgen/internal/profile/profile.go", 1),
    ("cmd/mcpgen/internal/sdkmap/sdkmap_test.go", 4),
    ("cmd/mcpgen/internal/sdkmap/repair_test.go", 1),
    ("cmd/mcpgen/internal/emit/emit_test.go", 1),
    ("cmd/mcpgen/internal/emit/artifacts_test.go", 1),
    ("cmd/mcpgen/internal/testenv/sdk_test.go", 1),
    ("mcp/doc.go", 1),
    ("mcp/doc_test.go", 1),
    (SEMANTICS, 21),
    (SDK_MAP, 1),
    (PINS, 1),
)
# Generator output: mcpgen generate rewrites these from the sites above; checked after publication.
SDK_GENERATED_SITES = (("protocol/coverage.json", 21), ("protocol/api.json", 1))
# Files that keep the old version on purpose: history and a historical capture (0032 U5).
SDK_SCAN_ALLOWLIST = ("CHANGELOG.md", "scripts/capture_r2_mapping.py")
SDK_API_FIELDS = ("sdk-version", "sdk-module-sum", "sdk-context-sha256")
SDK_PUBLISHED = {"api.json", "coverage.json", "generated-manifest.json"}


def original(root: Path, base: str, name: str) -> bytes:
    result = run(["git", "show", base + ":" + name], root)
    if result.returncode:
        raise ValueError("base file unavailable: " + name)
    return result.stdout.encode()


def module_document(root: Path, body: bytes, ignored: tuple[str, ...] = IGNORED) -> dict:
    """`go mod edit -json` of the given go.mod bytes, normalised to what a Go-pin change may touch."""
    with tempfile.TemporaryDirectory(prefix="mcp-refresh-mod-") as directory:
        scratch = Path(directory)
        (scratch / "go.mod").write_bytes(body)
        result = run(["go", "mod", "edit", "-json", str(scratch / "go.mod")], scratch)
        if result.returncode:
            raise ValueError("go mod edit -json failed: " + result.stdout + result.stderr)
    document = {key: value for key, value in json.loads(result.stdout).items() if key not in ignored}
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
    return context_digest(Path(module["Dir"]), go_mod, go_sum)


def context_digest(module_dir: Path, go_mod: bytes, go_sum: bytes) -> str:
    files = sorted((module_dir / "mcp").glob("*.go"), key=lambda path: path.name)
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


def sdk_require(document: dict) -> str:
    rows = [row for row in document.get("Require") or [] if row["Path"] == SDK_MODULE]
    if len(rows) != 1:
        raise ValueError("go.mod does not require " + SDK_MODULE + " exactly once")
    return rows[0]["Version"]


def sdk_sum_lines(body: bytes, version: str) -> list[str]:
    prefix = SDK_MODULE + " " + version
    return [line for line in body.decode().splitlines()
            if line.startswith(prefix + " ") or line.startswith(prefix + "/go.mod ")]


def check_sdk_sum(base_sum: bytes, current_sum: bytes, old: str, new: str) -> str:
    """go.sum may lose the old version's two go-sdk lines and gain the new version's two; returns the module sum."""
    removed = Counter(base_sum.decode().splitlines()) - Counter(current_sum.decode().splitlines())
    added = Counter(current_sum.decode().splitlines()) - Counter(base_sum.decode().splitlines())
    old_lines, new_lines = sdk_sum_lines(base_sum, old), sdk_sum_lines(current_sum, new)
    if len(old_lines) != 2 or len(new_lines) != 2 or removed != Counter(old_lines) or added != Counter(new_lines):
        raise ValueError("go.sum changes more than the go-sdk lines")
    return [line for line in new_lines if "/go.mod " not in line][0].split(" ")[2]


def downloaded_module(version: str) -> dict:
    """The module cache's copy of the SDK at a version, outside any module so nothing is written."""
    with tempfile.TemporaryDirectory(prefix="mcp-refresh-sdk-") as directory:
        result = run(["go", "mod", "download", "-json", SDK_MODULE + "@" + version], Path(directory))
    if result.returncode:
        raise ValueError("go mod download " + SDK_MODULE + "@" + version + ": " + result.stdout + result.stderr)
    module = json.loads(result.stdout)
    if not module.get("Dir") or not module.get("Sum"):
        raise ValueError("SDK " + version + " is not in the module cache")
    return module


def current_module(root: Path) -> dict:
    result = run(["go", "list", "-m", "-json", SDK_MODULE], root)
    if result.returncode:
        raise ValueError(result.stdout + result.stderr)
    return json.loads(result.stdout)


def tracked_files(root: Path) -> list[str]:
    result = run(["git", "ls-files", "-z"], root)
    if result.returncode:
        raise ValueError("git ls-files failed: " + result.stdout + result.stderr)
    return [name for name in result.stdout.split("\0") if name]


def old_version_hits(root: Path, old: str, rewritten: dict[str, bytes], skip: tuple[str, ...] = ()) -> list[str]:
    """Completeness scan: every tracked file outside docs/ and the allowlist that still names the old version."""
    needle, hits = old.encode(), []
    for name in tracked_files(root):
        if name.startswith("docs/") or name in SDK_SCAN_ALLOWLIST or name in skip:
            continue
        body = rewritten.get(name)
        if body is None:
            if not (root / name).is_file():
                continue
            body = (root / name).read_bytes()
        if needle in body:
            hits.extend(f"{name}:{number}" for number, line in enumerate(body.split(b"\n"), 1) if needle in line)
    return hits


def plan_sdk(root: Path, base: str, new: str) -> tuple[dict[str, bytes], str]:
    """0032 U5 with no write: refuse anything but a go-sdk pin move; return each rewritten file's bytes and the old pin."""
    base_mod = original(root, base, "go.mod")
    current_mod = (root / "go.mod").read_bytes()
    base_doc, current_doc = module_document(root, base_mod, ()), module_document(root, current_mod, ())
    old = sdk_require(base_doc)
    if old == new:
        raise ValueError("the base already requires " + SDK_MODULE + " " + new)
    if sdk_require(current_doc) != new:
        raise ValueError("go.mod does not require " + SDK_MODULE + " " + new + "; run go get and go mod tidy first")
    for row in base_doc["Require"]:
        if row["Path"] == SDK_MODULE:
            row["Version"] = new
    if base_doc != current_doc:
        raise ValueError("go.mod changes more than the go-sdk require line and the tidy moves")
    base_sum, current_sum = original(root, base, "go.sum"), (root / "go.sum").read_bytes()
    module_sum = check_sdk_sum(base_sum, current_sum, old, new)
    bases, expected = {}, {}
    for name, count in SDK_PIN_SITES:
        body = original(root, base, name)
        found = body.decode().count(old)
        if found != count:
            raise ValueError(f"SDK_PIN_SITES: {name} holds {found} of {old}, expected {count}")
        bases[name], expected[name] = body, body.decode().replace(old, new).encode()
    pins = json.loads(bases[PINS])
    pins["runtime-dependencies"][SDK_MODULE]["version"] = new
    if json.loads(expected[PINS]) != pins:
        raise ValueError(PINS + " changes more than the go-sdk version")
    for name in (PROFILE, SDK_MAP):
        body = bases.get(name) or original(root, base, name)
        if serialised(json.loads(body)) != body:
            raise ValueError(name + " does not re-serialise to its base bytes")
    mapping = json.loads(bases[SDK_MAP])
    previous = downloaded_module(old)
    if mapping["version-pinned"] != old or previous["Sum"] != mapping["sdk-module-sum"]:
        raise ValueError("SDK module/version/source checksum changed")
    if context_digest(Path(previous["Dir"]), base_mod, base_sum) != mapping["sdk-context-sha256"]:
        raise ValueError("SDK source differs from the reviewed baseline")
    module = current_module(root)
    if module.get("Version") != new or module.get("Sum") != module_sum or module.get("Replace"):
        raise ValueError("the resolved SDK module differs from go.mod and go.sum")
    mapping = json.loads(expected[SDK_MAP])
    if mapping["version-pinned"] != new:
        raise ValueError(SDK_MAP + " version-pinned was not rewritten")
    mapping.update({"sdk-module-sum": module_sum,
                    "sdk-context-sha256": context_digest(Path(module["Dir"]), current_mod, current_sum)})
    expected[SDK_MAP] = serialised(mapping)
    base_profile, base_pins_go = original(root, base, PROFILE), original(root, base, PINS_GO).decode()
    profile = json.loads(base_profile)
    inputs = {"go.mod": current_mod, "go.sum": current_sum, PINS: expected[PINS], SDK_MAP: expected[SDK_MAP],
              SEMANTICS: expected[SEMANTICS]}
    for name, body in inputs.items():
        profile["files"][name].update(bytes=len(body), sha256=hashlib.sha256(body).hexdigest())
    new_profile = serialised(profile)
    old_digest = hashlib.sha256(base_profile).hexdigest()
    if base_pins_go.count(old_digest) != 1:
        raise ValueError(PINS_GO + " does not hold the base profile digest exactly once")
    expected[PROFILE] = new_profile
    expected[PINS_GO] = base_pins_go.replace(old_digest, hashlib.sha256(new_profile).hexdigest(), 1).encode()
    bases[PROFILE], bases[PINS_GO] = base_profile, base_pins_go.encode()
    for name, body in expected.items():
        if (root / name).read_bytes() not in (bases[name], body):
            raise ValueError(name + " has an edit beyond the SDK pin and the derived identities")
    hits = old_version_hits(root, old, expected, tuple(name for name, _ in SDK_GENERATED_SITES))
    if hits:
        raise ValueError("old SDK version outside SDK_PIN_SITES: " + ", ".join(hits))
    return expected, old


def check_sdk_api(baseline: dict, candidate: dict, version: str, module_sum: str, context: str) -> list[str]:
    """0032 U5: api.json may change only in the SDK identity fields and the per-target surfaces of aliased types."""
    if set(candidate) != set(baseline):
        raise ValueError("generated API fields added or removed")
    for key in baseline:
        if key not in SDK_API_FIELDS and key != "declarations" and candidate[key] != baseline[key]:
            raise ValueError("generated API field changed: " + key)
    if tuple(candidate[key] for key in SDK_API_FIELDS) != (version, module_sum, context):
        raise ValueError("generated API SDK identity differs from the refreshed pin")
    old_rows, new_rows = baseline["declarations"], candidate["declarations"]
    if [(row["name"], row["kind"]) for row in old_rows] != [(row["name"], row["kind"]) for row in new_rows]:
        raise ValueError("generated API declarations added, removed or reordered")
    changes = []
    for old_row, new_row in zip(old_rows, new_rows):
        name = old_row["name"]
        if ({key: value for key, value in old_row.items() if key != "sdk-targets"}
                != {key: value for key, value in new_row.items() if key != "sdk-targets"}
                or ("sdk-targets" in old_row) != ("sdk-targets" in new_row)):
            raise ValueError("generated API disposition changed: " + name)
        old_targets, new_targets = old_row.get("sdk-targets", {}), new_row.get("sdk-targets", {})
        if set(old_targets) != set(new_targets):
            raise ValueError("generated API targets changed: " + name)
        for target in sorted(old_targets):
            before, after = old_targets[target], new_targets[target]
            if before.get("identity") != after.get("identity"):
                raise ValueError("aliased SDK identity changed: " + name + " " + target)
            changes.extend(f"{name} {target} {field}: {json.dumps(before.get(field))} -> {json.dumps(after.get(field))}"
                           for field in sorted(set(before) | set(after)) if before.get(field) != after.get(field))
    return changes


def check_sdk_published(root: Path, old: str, new: str) -> None:
    """After publication: the generated sites carry the new pin, and no tracked file outside the allowlist the old."""
    for name, count in SDK_GENERATED_SITES:
        text = (root / name).read_text()
        if text.count(old) or text.count(new) != count:
            raise ValueError(f"{name} holds {text.count(new)} of {new} and {text.count(old)} of {old}, expected {count}")
    hits = old_version_hits(root, old, {})
    if hits:
        raise ValueError("old SDK version after publication: " + ", ".join(hits))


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


def publish(root: Path, base: str, label: str, sdk: dict | None = None) -> str:
    cwd = root / "cmd/mcpgen"
    inspect = run(["go", "run", ".", "inspect", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    if inspect.returncode:
        raise ValueError(inspect.stdout + inspect.stderr)
    api = json.loads(inspect.stdout)["data"]["api.json"]
    if sdk is None:
        check_api(json.loads(original(root, base, "protocol/api.json")), api)
        published = {"api.json", "generated-manifest.json"}
    else:
        for line in check_sdk_api(json.loads(original(root, base, "protocol/api.json")), api, **sdk):
            print("api.json surface: " + line)
        published = SDK_PUBLISHED
    check = run(["go", "run", ".", "check", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
    data = json.loads(check.stdout)["data"]
    migration = data["migration"]
    changed = {name for name, value in migration["proposed-sha256"].items() if migration["previous-sha256"].get(name) != value}
    if check.returncode == 0 and not changed and not data["drift"] and not data["unowned"] and not data["interrupted"]:
        refresh_profile_digest(root, migration["profile-sha256"])
        return "generation already installed"
    if changed != published or set(data["drift"]) != changed or data["unowned"] or data["interrupted"]:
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
    parser.add_argument("--sdk", help="0032 U5: the go-sdk version go.mod now requires, for example v1.9.1")
    args = parser.parse_args(argv)
    if not re.fullmatch("[0-9]{4}", args.label):
        return int(bool(report("refresh.generation-pins", ["--label must be four digits"])))
    if args.sdk is not None and not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", args.sdk):
        return int(bool(report("refresh.generation-pins", ["--sdk must be a release version such as v1.9.1"])))
    try:
        sdk, old = None, ""
        if args.sdk is None:
            expected = plan(ROOT, args.base)
        else:
            expected, old = plan_sdk(ROOT, args.base, args.sdk)
            mapping = json.loads(expected[SDK_MAP])
            sdk = {"version": args.sdk, "module_sum": mapping["sdk-module-sum"],
                   "context": mapping["sdk-context-sha256"]}
        for name, body in expected.items():
            if (ROOT / name).read_bytes() != body:
                (ROOT / name).write_bytes(body)
            if (ROOT / name).read_bytes() != body:
                raise ValueError(name + " update did not land")
        detail = publish(ROOT, args.base, args.label, sdk)
        if args.sdk is not None:
            check_sdk_published(ROOT, old, args.sdk)
            detail += "; SDK pin sites rewritten and no old-version site remains"
    except (OSError, ValueError, KeyError, TypeError) as error:
        return int(bool(report("refresh.generation-pins", [str(error)])))
    return int(bool(report("refresh.generation-pins", [], detail)))


if __name__ == "__main__":
    sys.exit(main())
