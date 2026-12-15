"""Runtime package ownership and non-mutating relocation preflight."""

from __future__ import annotations

import hashlib
import os
from pathlib import Path

MODULE = "github.com/maccavelli/go-mcp-lib"
PACKAGES = {"mcp": "mcp", "mcp/internal/sdkbridge": "sdkbridge",
            "codec": "codec", "protocol": "protocol", "internal/validation": "validation",
            "transport": "transport", "internal/transporthandle": "transporthandle",
            "internal/contracttest": "contracttest"}
# 0016 FR11: exactly two modules, the runtime root and the maintainer generator.
MODULE_FILES = {"go.mod": MODULE, "cmd/mcpgen/go.mod": MODULE + "/cmd/mcpgen"}
# 0016 FR25: the fleet module, at its old path here and at its new path in
# mcp-server-magictools (magictools 0048), requires this module. A core import
# or a requirement of either would make a cycle, so both are refused.
FLEET = MODULE + "/fleet"
MOVED_FLEET = "github.com/maccavelli/mcp-server-magictools/fleet"
FLEET_MODULES = (FLEET, MOVED_FLEET)
IMPORT_FIELDS = ("Imports", "TestImports", "XTestImports")


def is_fleet(path: str) -> bool:
    return any(path == module or path.startswith(module + "/") for module in FLEET_MODULES)


def requirements(go_mod: str) -> list[str]:
    """Return the module path of each require directive in go.mod text, line or block form."""
    found, block = [], False
    for raw in go_mod.splitlines():
        line = raw.split("//", 1)[0].strip()
        if block:
            if line == ")":
                block = False
                continue
        elif line.startswith("require") and line[len("require"):len("require") + 1] in {" ", "\t", "("}:
            line = line[len("require"):].strip()
            if line == "(":
                block = True
                continue
        else:
            continue
        if line:
            found.append(line.split()[0])
    return found


def module_path(path: Path) -> str:
    for line in path.read_text().splitlines():
        fields = line.split()
        if fields[:1] == ["module"] and len(fields) == 2:
            return fields[1]
    raise ValueError("missing module directive")


def module_files(root: Path) -> set[str]:
    paths = set()
    for directory, children, names in os.walk(root):
        base = Path(directory)
        children[:] = [name for name in children if not name.startswith((".", "_"))
                       and name not in {"vendor", "node_modules"} and not (base / name).is_symlink()]
        if "go.mod" in names:
            paths.add((base / "go.mod").relative_to(root).as_posix())
    return paths


def validate(root: Path, packages: list[dict]) -> list[str]:
    """Consume the existing Go metadata query; do not run another source scan."""
    errors = []
    root_files = sorted(path.name for path in root.glob("*.go"))
    if root_files:
        errors.append("root Go files are forbidden: " + ", ".join(root_files))
    found = module_files(root)
    if found != set(MODULE_FILES):
        errors.append("module boundary inventory must be root and cmd/mcpgen only")
    for relative, expected in MODULE_FILES.items():
        try:
            if module_path(root / relative) != expected:
                errors.append("module identity changed: " + relative)
        except (OSError, ValueError) as exc:
            errors.append(f"module identity unavailable: {relative}: {exc}")
    for relative in sorted(found):
        try:
            required = requirements((root / relative).read_text())
        except OSError as exc:
            errors.append(f"module requirements unavailable: {relative}: {exc}")
            continue
        errors.extend(f"module requires a fleet module: {relative} -> {path}" for path in required if is_fleet(path))
    by_name = {package["ImportPath"]: package for package in packages}
    runtime = MODULE + "/mcp"
    private = runtime + "/internal/"
    legacy = MODULE + "/internal/sdkbridge"
    for relative, name in PACKAGES.items():
        path = MODULE + "/" + relative
        package = by_name.get(path)
        if package is None:
            errors.append("missing owned package: " + relative)
            continue
        if package.get("Name") != name or not package.get("GoFiles"):
            errors.append("package owner or production source missing: " + relative)
        if relative != "protocol" and not (package.get("TestGoFiles") or package.get("XTestGoFiles")):
            errors.append("colocated tests missing: " + relative)
    for package in packages:
        owner = package["ImportPath"]
        if owner == legacy or owner.startswith(legacy + "/"):
            errors.append("legacy root bridge package is forbidden")
        fields = {}
        for field in IMPORT_FIELDS:
            imports = package.get(field, [])
            if not isinstance(imports, list) or any(not isinstance(value, str) for value in imports):
                errors.append(f"malformed import metadata: {owner}: {field}")
                imports = []
            fields[field] = imports
            errors.extend(f"forbidden import: {owner} -> {imported}: core imports fleet helpers"
                          for imported in imports if is_fleet(imported))
        for imported in fields["Imports"]:
            reason = ""
            if imported.startswith(MODULE + "/cmd/"):
                reason = "library imports command tooling"
            elif owner in {MODULE + "/codec", MODULE + "/protocol"} and (imported == runtime or imported.startswith(private)):
                reason = "independent capability imports runtime"
            elif owner.startswith(private) and imported == runtime:
                reason = "private bridge imports its owning runtime"
            elif owner == runtime and imported == MODULE + "/transport":
                reason = "runtime imports public transport constructors"
            elif owner != runtime and not owner.startswith(runtime + "/") and imported.startswith(private):
                reason = "sibling imports runtime-private implementation"
            if reason:
                errors.append(f"forbidden import: {owner} -> {imported}: {reason}")
    return errors


def preflight_moves(root: Path, moves: dict[str, str], identities: dict[str, str]) -> list[str]:
    """Reject conflicts and changed inventories before any caller renames files."""
    errors = []
    actual = {path.relative_to(root).as_posix() for path in root.glob("*.go")}
    actual.update(path.relative_to(root).as_posix() for path in (root / "internal/sdkbridge").glob("*.go"))
    if not moves or set(moves) != actual or set(identities) != actual:
        errors.append("unexpected source inventory; preserve all work")
    destination_root = root / "mcp"
    if destination_root.is_symlink() or (destination_root.exists() and
            (not destination_root.is_dir() or any(destination_root.iterdir()))):
        errors.append("destination tree contains unreviewed work")
    for source, destination in moves.items():
        path = Path(source)
        valid = path.suffix == ".go" and path.parent.as_posix() in {".", "internal/sdkbridge"}
        if not valid or destination != "mcp/" + source:
            errors.append("invalid relocation mapping: " + source)
            continue
        original, target = root / source, root / destination
        if original.is_symlink() or not original.is_file():
            errors.append("source is missing or aliased: " + source)
        elif hashlib.sha256(original.read_bytes()).hexdigest() != identities.get(source):
            errors.append("unreviewed source change: " + source)
        for parent in original.parents:
            if parent == root:
                break
            if parent.is_symlink():
                errors.append("source parent conflict: " + source)
                break
        if target.exists() or target.is_symlink():
            errors.append("destination conflict: " + destination)
        for parent in target.parents:
            if parent == root:
                break
            if parent.is_symlink() or (parent.exists() and not parent.is_dir()):
                errors.append("destination parent conflict: " + destination)
                break
    return errors
