"""Explicit, pinned preparation; offline verification never downloads inputs."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import time

from gate_common import MODULES, documentation_pin, linter, linter_path, report, revive, revive_path, run


def digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def tree_digest(root: Path, *, allow_links: bool = False) -> str:
    value = hashlib.sha256()
    files = sorted(path for path in root.rglob("*") if path.is_file())
    if not files:
        raise ValueError(f"empty artifact tree: {root.name}")
    for path in files:
        if path.is_symlink():
            if not allow_links or not path.resolve().is_relative_to(root.resolve()):
                raise ValueError("artifact symlink is not permitted")
            value.update(path.relative_to(root).as_posix().encode() + b"\0link\0" + os.readlink(path).encode() + b"\0")
            continue
        value.update(path.relative_to(root).as_posix().encode() + b"\0")
        value.update(path.read_bytes() + b"\0")
    return value.hexdigest()


def verify_source(source: Path, pin: dict) -> None:
    for filename, expected in ((pin["requirements-file"], pin["requirements-sha256"]),
                               ("package-lock.json", pin["lockfile-sha256"])):
        if digest(source / filename) != expected:
            raise ValueError(f"conformance {filename} hash mismatch")
    package = json.loads((source / "package.json").read_text())
    if package["version"] != pin["package-version"] or package["bin"]["conformance"] != "dist/index.js":
        raise ValueError("conformance package identity mismatch")


def verify_prepared(source: Path, pin: dict, tools: dict) -> None:
    verify_source(source, pin)
    receipt = json.loads((source / "prepared.json").read_text())
    if receipt.get("pin") != pin or receipt.get("tools") != tools:
        raise ValueError("prepared pin/tool identity mismatch")
    if receipt.get("runner-sha256") != tree_digest(source / "dist"):
        raise ValueError("prepared runner hash mismatch")
    if receipt.get("dependencies-sha256") != tree_digest(source / "node_modules", allow_links=True):
        raise ValueError("prepared runtime dependency hash mismatch")
    if not (source / "dist/index.js").is_file():
        raise ValueError("prepared runner missing")


def checked(args: list[str], directory: Path, *, network: bool = False) -> str:
    result = run(args, directory, network=network)
    if result.returncode:
        raise ValueError(f"{args[0]} {args[1]} exit {result.returncode}: {(result.stdout + result.stderr)[-1500:]}")
    return result.stdout.strip()


def prepare_conformance(root: Path, pin: dict, tools: dict, network: bool) -> Path:
    parent = root / ".cache/prepared"
    destination = parent / ("conformance-" + pin["commit"])
    if destination.exists():
        try:
            verify_prepared(destination, pin, tools)
            return destination
        except (OSError, ValueError, KeyError):
            if not network:
                raise
    if not network:
        raise ValueError("conformance not prepared; run setup --allow-network explicitly")
    parent.mkdir(parents=True, exist_ok=True)
    # Exclusive creation avoids concurrent promotion; interruption leaves a named
    # lock, never a successful receipt. Do not remove another invocation's lock.
    lock = parent / "conformance.lock"
    with lock.open("x") as handle:
        handle.write(f"pid={os.getpid()}\n")
    try:
        if destination.exists():
            destination.rename(parent / (destination.name + f"-invalid-{time.time_ns()}"))
        with tempfile.TemporaryDirectory(prefix="conformance-candidate-", dir=parent) as temporary:
            work = Path(temporary)
            repository = work / "repository"
            repository.mkdir()
            checked(["git", "init", "--quiet"], repository)
            checked(["git", "fetch", "--depth=1", "https://" + pin["repository"] + ".git", pin["commit"]], repository, network=True)
            commit = checked(["git", "rev-parse", "FETCH_HEAD"], repository)
            if commit != pin["commit"]:
                raise ValueError("fetched conformance commit mismatch")
            archive = work / "source.tar"
            checked(["git", "archive", "--format=tar", "--output", str(archive), commit], repository)
            source = work / "source"
            source.mkdir()
            with tarfile.open(archive) as tar:
                for member in tar.getmembers():
                    target = (source / member.name).resolve()
                    if not target.is_relative_to(source.resolve()) or not (member.isfile() or member.isdir()):
                        raise ValueError("unsafe conformance archive member")
                tar.extractall(source, filter="data")
            verify_source(source, pin)
            # Ignore package lifecycle scripts; build exactly once explicitly.
            checked(["npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"], source, network=True)
            verify_source(source, pin)
            checked(["npm", "run", "build"], source)
            verify_source(source, pin)
            checked(["node", "dist/index.js", "--help"], source)
            receipt = {"pin": pin, "tools": tools, "runner-sha256": tree_digest(source / "dist"),
                       "dependencies-sha256": tree_digest(source / "node_modules", allow_links=True)}
            (source / "prepared.json").write_text(json.dumps(receipt, sort_keys=True, indent=2) + "\n")
            verify_prepared(source, pin, tools)
            source.rename(destination)
    finally:
        lock.unlink()
    return destination


# FA16 option A (0016): the fleet module develops against the root module in
# place. This is the one reviewed replacement; every other one is a failure.
REVIEWED_REPLACEMENTS = {"fleet": ("github.com/maccavelli/go-mcp-lib", "../")}


def replacements(go_mod: str) -> list[tuple[str, str]]:
    """Return (module path, target) for each replace directive in go.mod text."""
    found, block = [], False
    for raw in go_mod.splitlines():
        line = raw.split("//", 1)[0].strip()
        if block:
            if line == ")":
                block = False
                continue
        elif line.startswith("replace"):
            line = line[len("replace"):].strip()
            if line == "(":
                block = True
                continue
        else:
            continue
        if "=>" in line:
            source, target = (part.split() for part in line.split("=>", 1))
            found.append((source[0], target[0]))
    return found


def prepare_module(root: Path, relative: str, pins: dict, name: str, network: bool) -> list[str]:
    module = root / relative
    problems = []
    reviewed = REVIEWED_REPLACEMENTS.get(name)
    if (module / "go.mod").exists():
        # Checked before any isolated go command, which cannot resolve a
        # foreign replacement target and would hide the reason.
        if any(entry != reviewed for entry in replacements((module / "go.mod").read_text())):
            return ["unreviewed module replacement"]
    with tempfile.TemporaryDirectory(prefix="mcp-module-prepare-") as temporary:
        candidate = Path(temporary)
        if reviewed:
            # Stage the replacement target's metadata at the same relative place.
            for filename in ("go.mod", "go.sum"):
                if (module / reviewed[1] / filename).exists():
                    shutil.copy2(module / reviewed[1] / filename, candidate / filename)
            candidate = candidate / module.name
            candidate.mkdir()
        for filename in ("go.mod", "go.sum"):
            if (module / filename).exists():
                shutil.copy2(module / filename, candidate / filename)
        before = {p.name: digest(p) for p in candidate.iterdir()}
        if network:
            result = run(["go", "mod", "download"], candidate, network=True)
            if result.returncode:
                problems.append(result.stdout + result.stderr)
        metadata = run(["go", "list", "-m", "-json", "all"], candidate, network=network)
        if metadata.returncode:
            problems.append(metadata.stdout + metadata.stderr)
        else:
            decoder, offset, modules = json.JSONDecoder(), 0, {}
            body = metadata.stdout
            while offset < len(body):
                offset += len(body[offset:]) - len(body[offset:].lstrip())
                if offset == len(body):
                    break
                entry, offset = decoder.raw_decode(body, offset)
                replacement = entry.get("Replace")
                if replacement and (entry.get("Path"), replacement.get("Path")) != reviewed:
                    problems.append("unreviewed module replacement")
                modules[entry["Path"]] = entry.get("Version")
            if name == "runtime":
                for path, spec in pins["runtime-dependencies"].items():
                    if modules.get(path) != spec["version"]:
                        problems.append(f"dependency pin mismatch: {path}")
        verify = run(["go", "mod", "verify"], candidate)
        if verify.returncode:
            problems.append(verify.stdout + verify.stderr)
        after = {p.name: digest(p) for p in candidate.iterdir()}
        if after != before:
            problems.append("isolated module metadata changed; review lockfile update")
    return problems


# Test fixtures that tests copy into a temporary module and build with GOPROXY=off carry their own
# go.mod.txt, go.sum.txt and main.go.txt. A cold module cache cannot build them, so setup prefetches
# each fixture's requirements online, verified against the fixture's own go.sum.txt.
FIXTURE_FILES = ("go.mod", "go.sum", "main.go")


def fixture_modules(root: Path) -> list[Path]:
    """Every tracked directory holding a go.mod.txt, relative to root, found by rule rather than by list.

    Only tracked files count, so worktrees, scratch trees and other ignored copies inside the
    repository are never prepared as fixtures.
    """
    result = subprocess.run(["git", "-C", str(root), "ls-files", "-z", "--", ":(glob)**/go.mod.txt"],
                            capture_output=True, check=False)
    if result.returncode:
        raise ValueError(f"fixture discovery needs a Git work tree: {result.stderr.decode(errors='replace').strip()}")
    return sorted({Path(entry).parent for entry in result.stdout.decode().split("\0") if entry})


def prepare_fixture(root: Path, relative: Path, network: bool) -> list[str]:
    source, label = root / relative, relative.as_posix()
    missing = [name + ".txt" for name in FIXTURE_FILES if not (source / (name + ".txt")).is_file()]
    if missing:
        return [f"{label}: fixture file missing: {', '.join(missing)}"]
    problems = []
    with tempfile.TemporaryDirectory(prefix="mcp-fixture-prepare-") as temporary:
        candidate = Path(temporary)
        for name in FIXTURE_FILES:
            shutil.copy2(source / (name + ".txt"), candidate / name)
        before = {path.name: digest(path) for path in candidate.iterdir()}
        if network:
            result = run(["go", "mod", "download"], candidate, network=True)
            if result.returncode:
                problems.append(f"{label}: go mod download: {result.stdout + result.stderr}")
        # The offline build is what the tests do, so it proves the cache holds everything it needs.
        build = run(["go", "build", "-o", str(candidate / "fixture.out"), "."], candidate)
        if build.returncode:
            problems.append(f"{label}: offline build: {build.stdout + build.stderr}")
        if {path.name: digest(path) for path in candidate.iterdir() if path.name in before} != before:
            problems.append(f"{label}: isolated module metadata changed; review lockfile update")
    return problems


def prepare_fixtures(root: Path, network: bool) -> list[str]:
    """Prefetch and offline-build every discovered fixture."""
    problems = []
    for relative in fixture_modules(root):
        problems.extend(prepare_fixture(root, relative, network))
    return problems


def prepare(root: Path, pins: dict, network: bool) -> int:
    """Complete preparation: the Go inputs every role needs, then the session-only Node runner."""
    failures, identities = prepare_go(root, pins, network)
    specs = (("node", ["node", "--version"], "v" + pins["conformance"]["node"]),
             ("npm", ["npm", "--version"], pins["conformance"]["npm"]))
    for name, command, expected in specs:
        result = run(command, root)
        actual = result.stdout.strip()
        errors = [] if not result.returncode and actual == expected else [f"want {expected}; got {actual!r}; {result.stderr}"]
        failures += report(f"setup.{name}", errors, actual)
        if not errors:
            identities[name] = actual
    if len(identities) != 4:
        failures += report("setup.conformance", ["required tool identities unavailable; no preparation attempted"])
    else:
        try:
            source = prepare_conformance(root, pins["conformance"], identities, network)
            report("setup.conformance", [], f"verified commit {pins['conformance']['commit']}; runner {tree_digest(source / 'dist')}")
        except (OSError, ValueError, KeyError, tarfile.TarError) as exc:
            failures += report("setup.conformance", [str(exc)])
    return failures


def prepare_go(root: Path, pins: dict, network: bool) -> tuple[int, dict]:
    """Go toolchain identity, pinned analyzers, module dependencies and schema; no Node runner.

    Every native preflight role runs this; only the session role also prepares conformance.
    """
    failures = 0
    identities = {}
    result = run(["go", "version"], root)
    actual = result.stdout.strip()
    expected = pins["go"]["toolchain"]
    errors = [] if not result.returncode and actual.split()[2:3] == [expected] else [f"want {expected}; got {actual!r}; {result.stderr}"]
    failures += report("setup.go", errors, actual)
    if not errors:
        identities["go"] = actual
    executable, errors = linter(root, pins)
    if errors and network and not os.environ.get("GO_MCP_LINTER"):
        destination = linter_path(root)
        destination.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="linter-candidate-", dir=destination.parent) as temporary:
            candidate = Path(temporary)
            result = run(["go", "install", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v" + pins["lint"]["golangci-lint"]["version"]],
                         candidate, network=True, gobin=candidate)
            if result.returncode:
                errors = [f"pinned linter acquisition failed: {result.stdout}{result.stderr}"]
            else:
                built = candidate / destination.name
                version = run([str(built), "--version"], candidate)
                pin = pins["lint"]["golangci-lint"]
                identity = re.search(r"version (\S+) built with go(\S+)", version.stdout)
                if version.returncode or not identity or identity.groups() != (pin["version"], pin["built-with-go"]):
                    errors = ["acquired linter identity mismatch"]
                else:
                    built.replace(destination)
                    executable, errors = linter(root, pins)
    failures += report("setup.linter", errors)
    if not errors:
        try:
            identities["linter-sha256"] = digest(Path(executable))
        except OSError as exc:
            failures += report("setup.linter.identity", [str(exc)])
    _, errors = revive(root, pins)
    if errors and network and not os.environ.get("GO_MCP_REVIVE"):
        destination = revive_path(root)
        destination.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="revive-candidate-", dir=destination.parent) as temporary:
            candidate = Path(temporary)
            pin = documentation_pin(root)
            result = run(["go", "install", pin["module"] + "@" + pin["version"]],
                         candidate, network=True, gobin=candidate)
            if result.returncode:
                errors = [f"pinned Revive acquisition failed: {result.stdout}{result.stderr}"]
            else:
                built = candidate / destination.name
                _, errors = revive(root, pins, str(built))
                if not errors:
                    built.replace(destination)
                    _, errors = revive(root, pins)
    failures += report("setup.documentation-linter", errors)
    for name, relative in MODULES.items():
        try:
            problems = prepare_module(root, relative, pins, name, network)
        except (OSError, ValueError, KeyError, TypeError) as exc:
            problems = [f"invalid module preparation: {exc}"]
        failures += report(f"setup.{name}.dependencies", problems)
    try:
        problems = prepare_fixtures(root, network)
    except (OSError, ValueError) as exc:
        problems = [f"invalid fixture preparation: {exc}"]
    failures += report("setup.fixtures.dependencies", problems)
    try:
        schema = root / "schema/inputs" / pins["mcp-schema"]["revision"] / "schema.json"
        if digest(schema) != pins["mcp-schema"]["sha256"]:
            raise ValueError("schema input hash mismatch")
        report("setup.schema", [])
    except (OSError, ValueError) as exc:
        failures += report("setup.schema", [str(exc)])
    return failures, identities
