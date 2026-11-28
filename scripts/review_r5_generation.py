"""Review only R5's pinned inference-dependency promotion and generated metadata.

Run publication on the live checkout under its heavy-run queue. This never
changes dependency versions, schema inputs, declarations or generator policy.
"""

import argparse
import copy
import hashlib
import json
from pathlib import Path
import re

from gate_common import report, run
from qualify_r4 import go_json


BASE = "62d4b2eb8a8e13bc9cbd4cd3d65786ef64cea712"
INFERENCE = "github.com/google/jsonschema-go"


def original(root: Path, name: str) -> bytes:
    result = run(["git", "show", BASE + ":" + name], root)
    if result.returncode:
        raise ValueError("reviewed baseline unavailable: " + name)
    return result.stdout.encode()


def reviewed_mapping(root: Path) -> dict:
    baseline = json.loads(original(root, "schema/sdk-map.json"))
    result = run(["go", "list", "-m", "-json", baseline["module"]], root)
    if result.returncode:
        raise ValueError(result.stdout + result.stderr)
    module = json.loads(result.stdout)
    if module.get("Version") != baseline["version-pinned"] or module.get("Sum") != baseline["sdk-module-sum"] or module.get("Replace"):
        raise ValueError("SDK module/version/source checksum changed")
    files = sorted((Path(module["Dir"]) / "mcp").glob("*.go"))
    if not files:
        raise ValueError("SDK source inventory is empty")
    tails = b"".join(path.name.encode() + b"\0" + path.read_bytes() for path in files)
    old_mod, old_sum = original(root, "go.mod"), original(root, "go.sum")
    if hashlib.sha256(old_mod + old_sum + tails).hexdigest() != baseline["sdk-context-sha256"]:
        raise ValueError("SDK source differs from independently reviewed baseline")
    if (root / "go.sum").read_bytes() != old_sum:
        raise ValueError("dependency checksums changed")
    expected = copy.deepcopy(baseline)
    expected["sdk-context-sha256"] = hashlib.sha256((root / "go.mod").read_bytes() + old_sum + tails).hexdigest()
    current = json.loads((root / "schema/sdk-map.json").read_text())
    if current not in (baseline, expected):
        raise ValueError("SDK ownership/bindings changed beyond exact context provenance")
    return expected


def reviewed_profile(root: Path) -> dict:
    mod = original(root, "go.mod").decode()
    promoted = mod.replace("require (\n", "require (\n\t" + INFERENCE + " v0.4.3\n", 1)
    promoted = promoted.replace("\t" + INFERENCE + " v0.4.3 // indirect\n", "", 1)
    if (root / "go.mod").read_text() != promoted:
        raise ValueError("go.mod exceeds the reviewed unchanged-version promotion")
    pins = json.loads(original(root, "tools/versions.json"))
    pins["runtime-dependencies"][INFERENCE] = {
        "version": "v0.4.3",
        "require-status": "direct; public type inference only; canonical validation remains v6.0.3"}
    if json.loads((root / "tools/versions.json").read_text()) != pins:
        raise ValueError("tool/dependency metadata exceeds the reviewed promotion")
    baseline = json.loads(original(root, "schema/generation-profile.json"))
    expected = copy.deepcopy(baseline)
    for name in ("go.mod", "tools/versions.json"):
        body = (root / name).read_bytes()
        expected["files"][name].update(bytes=len(body), sha256=hashlib.sha256(body).hexdigest())
    intermediate = copy.deepcopy(expected)
    mapping = json.dumps(reviewed_mapping(root), indent=2) + "\n"
    expected["files"]["schema/sdk-map.json"].update(bytes=len(mapping.encode()), sha256=hashlib.sha256(mapping.encode()).hexdigest())
    current = json.loads((root / "schema/generation-profile.json").read_text())
    if current not in (baseline, intermediate, expected):
        raise ValueError("generation profile has an unrelated input edit")
    return expected


def reviewed_api(baseline: dict, candidate: dict) -> None:
    expected = copy.deepcopy(baseline)
    context = candidate.get("sdk-context-sha256")
    if not isinstance(context, str) or not re.fullmatch("[0-9a-f]{64}", context):
        raise ValueError("missing compiler-backed SDK context identity")
    expected["sdk-context-sha256"] = context
    if candidate != expected:
        raise ValueError("generated API drift exceeds context provenance")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile-only", action="store_true")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    try:
        expected = reviewed_profile(root)
        path = root / "schema/generation-profile.json"
        body = json.dumps(expected, indent=2) + "\n"
        pin_path = root / "cmd/mcpgen/internal/profile/pins.go"
        baseline_pins = original(root, "cmd/mcpgen/internal/profile/pins.go").decode()
        baseline_profile = original(root, "schema/generation-profile.json")
        old_hash = hashlib.sha256(baseline_profile).hexdigest()
        new_hash = hashlib.sha256(body.encode()).hexdigest()
        updated_pins = baseline_pins.replace('ProfileSHA256 = "' + old_hash + '"', 'ProfileSHA256 = "' + new_hash + '"', 1)
        intermediate = json.loads(baseline_profile)
        for name in ("go.mod", "tools/versions.json"):
            data = (root / name).read_bytes()
            intermediate["files"][name].update(bytes=len(data), sha256=hashlib.sha256(data).hexdigest())
        intermediate_hash = hashlib.sha256((json.dumps(intermediate, indent=2) + "\n").encode()).hexdigest()
        intermediate_pins = baseline_pins.replace(old_hash, intermediate_hash, 1)
        if updated_pins == baseline_pins or pin_path.read_text() not in (baseline_pins, intermediate_pins, updated_pins):
            raise ValueError("independent source pin contains an unrelated edit")
        mapping = reviewed_mapping(root)
        (root / "schema/sdk-map.json").write_text(json.dumps(mapping, indent=2) + "\n")
        path.write_text(body)
        if path.read_text() != body:
            raise ValueError("profile update did not land")
        pin_path.write_text(updated_pins)
        if pin_path.read_text() != updated_pins:
            raise ValueError("independent source pin update did not land")
        report("r5.review-profile", [], "only dependency metadata and derived SDK context identities refreshed")
        if args.profile_only:
            return 0
        cwd = root / "cmd/mcpgen"
        inspect = run(["go", "run", ".", "inspect", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
        if inspect.returncode:
            raise ValueError(inspect.stdout + inspect.stderr)
        api = json.loads(inspect.stdout)["data"]["api.json"]
        old = json.loads(original(root, "protocol/api.json"))
        reviewed_api(old, api)
        check = run(["go", "run", ".", "check", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
        data = json.loads(check.stdout)["data"]
        migration = data["migration"]
        changed = {name for name, value in migration["proposed-sha256"].items()
                   if migration["previous-sha256"].get(name) != value}
        if check.returncode == 0 and not changed and not data["drift"] and not data["unowned"] and not data["interrupted"]:
            return int(bool(report("r5.review-publication", [], "reviewed generation already installed")))
        if changed != {"api.json", "generated-manifest.json"} or set(data["drift"]) != changed or data["unowned"] or data["interrupted"]:
            raise ValueError("candidate drift exceeds the exact provenance update")
        if migration["proposed-sha256"]["api.json"] != hashlib.sha256(go_json(api)).hexdigest():
            raise ValueError("candidate API bytes differ from inspected exact metadata")
        reports = migration["compile-qualification"]
        targets = {"windows/amd64", "linux/amd64", "darwin/arm64"}
        if check.returncode != 1 or len(reports) != 2 or {r["candidate"] for r in reports} != {".", "cmd/mcpgen"}:
            raise ValueError("incomplete candidate module qualification")
        for module in reports:
            if not module["passed"] or len(module["targets"]) != 3 or {t["target"] for t in module["targets"]} != targets or any(not t["package"] or not t["tests"] for t in module["targets"]):
                raise ValueError("incomplete candidate package/test qualification")
        review = root / "tools/r2-candidate-migration.json"
        archive = root / "tools/r2-candidate-migration-pre-r5.json"
        previous = original(root, "tools/r2-candidate-migration.json")
        if archive.exists() and archive.read_bytes() != previous:
            raise ValueError("pre-R5 review archive differs")
        archive.write_bytes(previous)
        review.write_text(json.dumps(migration, indent=2) + "\n")
        publication = run(["go", "run", ".", "generate", "--repo", "../..", "--format", "json"], cwd, timeout=1800)
        if publication.returncode:
            raise ValueError(publication.stdout + publication.stderr)
        for name, digest in migration["proposed-sha256"].items():
            if hashlib.sha256((root / "protocol" / name).read_bytes()).hexdigest() != digest:
                raise ValueError("published bytes differ: " + name)
        return int(bool(report("r5.review-publication", [], "exact context metadata only; six native-target compile reports passed")))
    except (OSError, ValueError, KeyError, TypeError) as error:
        return int(bool(report("r5.review-generation", [str(error)])))


if __name__ == "__main__":
    raise SystemExit(main())
