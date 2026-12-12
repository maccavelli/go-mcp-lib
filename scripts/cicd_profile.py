"""The versioned repository CI/CD profile: schema, coverage ledger, gate graph and readiness.

tools/cicd-profile.json is the machine-readable repository profile of the local
CI/CD standard (0002 MADR LC03, LC10, LC13, LC14). This module validates it strictly,
reconciles it with the executing owners and derives the required native cells that
a readiness receipt must contain. It holds no product numbers or fixtures itself.
"""

from __future__ import annotations

import json
from pathlib import Path
import re

SCHEMA = "go-mcp-lib/cicd-profile"
VERSION = 1
AREAS = ("Acceptance", "Preparation", "Formatting", "Static analysis", "Modules", "Build contexts",
         "Functional tests", "Native qualification", "Generated contracts", "Conformance", "Coverage",
         "Fuzz and leaks", "Performance", "Documentation", "Local security", "Gate reliability",
         "Fleet lifecycle", "Readiness")
APPLICABILITY = ("required", "inapplicable", "deferred", "incomplete")
CONTEXTS = ("cell", "race-lane", "session", "every-role", "orchestrator", "pre-push")
STATUSES = ("pass", "fail", "skip", "timeout", "cancelled", "not-run", "malformed")

TOP = {"schema", "version", "scaffold", "modules", "go", "roles", "leaves", "aliases", "obligations",
       "receipt", "vulnerability", "fleet", "extensions"}
FIELDS = {
    "scaffold": ({"standard", "version", "record"}, set()),
    "go": ({"floor", "preferred", "pins"}, set()),
    "role": ({"platform", "environment", "physical", "route", "need", "race", "session", "applicability"}, {"reason"}),
    "leaf": ({"owner", "context", "scope", "cgo", "predicates", "requires", "consumes"}, {"count", "coverpkg"}),
    "receipt": ({"max-age-seconds", "integrity", "state", "policy-inputs"}, set()),
    "vulnerability": ({"adapter", "max-age-seconds", "single-use", "applicability"}, set()),
    "fleet": ({"adapter", "max-wait-seconds", "job-timeout-seconds"}, set()),
    "extension": ({"value", "owner", "applicability", "source"}, set()),
}
REQUIRED_ROW = {"id", "area", "source", "applicability"}
IMPLEMENTED_ROW = {"leaf", "inputs", "context", "command", "evidence", "acceptance", "control"}
OPTIONAL_ROW = {"reason", "extension"}


def load_profile(path: Path) -> dict:
    document = json.loads(Path(path).read_text())
    errors = validate_profile(document)
    if errors:
        raise ValueError("invalid CI/CD profile: " + "; ".join(errors))
    return document


def _fields(errors: list[str], kind: str, name: str, value) -> bool:
    required, optional = FIELDS[kind]
    if not isinstance(value, dict):
        errors.append(f"{name}: expected an object")
        return False
    missing, unknown = required - set(value), set(value) - required - optional
    if missing:
        errors.append(f"{name}: missing fields {sorted(missing)}")
    if unknown:
        errors.append(f"{name}: unknown fields {sorted(unknown)}")
    return not missing and not unknown


def validate_profile(doc) -> list[str]:
    """Schema-level validation: versions, exact field sets and internal references."""
    errors: list[str] = []
    if not isinstance(doc, dict):
        return ["profile is not an object"]
    if doc.get("schema") != SCHEMA:
        errors.append(f"unsupported profile schema {doc.get('schema')!r}")
    if doc.get("version") != VERSION:
        errors.append(f"unsupported profile version {doc.get('version')!r}")
    missing, unknown = TOP - set(doc), set(doc) - TOP
    if missing or unknown:
        errors.append(f"profile fields: missing {sorted(missing)}, unknown {sorted(unknown)}")
        return errors
    for kind in ("scaffold", "go", "receipt", "vulnerability", "fleet"):
        _fields(errors, kind, kind, doc[kind])
    modules = doc["modules"]
    if not isinstance(modules, dict) or not modules or not all(isinstance(v, str) for v in modules.values()):
        errors.append("modules: expected a non-empty name-to-path object")
    for name, role in doc["roles"].items():
        if not _fields(errors, "role", f"roles.{name}", role):
            continue
        if not re.fullmatch(r"(darwin|linux|windows)/(amd64|arm64)", str(role["platform"])):
            errors.append(f"roles.{name}: unsupported platform {role['platform']!r}")
        if role["environment"] not in ("native", "wsl") or role["route"] not in ("session", "fleet"):
            errors.append(f"roles.{name}: unsupported environment or route")
        if role["need"] != str(role["platform"]).split("/")[0]:
            errors.append(f"roles.{name}: need {role['need']!r} differs from its platform")
        if role["applicability"] != "required" and not role.get("reason"):
            errors.append(f"roles.{name}: {role['applicability']} without a reason")
        if role["environment"] == "wsl" and role["race"]:
            errors.append(f"roles.{name}: WSL is not a race environment")
    sessions = [name for name, role in doc["roles"].items() if isinstance(role, dict) and role.get("route") == "session"]
    if len(sessions) != 1:
        errors.append(f"exactly one session role required; found {sessions}")
    for name, leaf in doc["leaves"].items():
        if not _fields(errors, "leaf", f"leaves.{name}", leaf):
            continue
        if leaf["context"] not in CONTEXTS or leaf["scope"] not in ("module", "repository"):
            errors.append(f"leaves.{name}: unsupported context or scope")
        if leaf["cgo"] not in ("0", "1") or (leaf["cgo"] == "1") != (leaf["context"] == "race-lane"):
            errors.append(f"leaves.{name}: CGO is enabled only for the race lane")
        if not leaf["predicates"] or not all(isinstance(p, str) and p for p in leaf["predicates"]):
            errors.append(f"leaves.{name}: no predicates")
    for goal, leaves in doc["aliases"].items():
        if not isinstance(leaves, list) or sorted(set(leaves)) != leaves:
            errors.append(f"aliases.{goal}: expected a sorted list of unique leaves")
        for leaf in leaves if isinstance(leaves, list) else []:
            if leaf not in doc["leaves"]:
                errors.append(f"aliases.{goal}: unknown leaf {leaf!r}")
    for name, extension in doc["extensions"].items():
        if _fields(errors, "extension", f"extensions.{name}", extension):
            if extension["owner"] not in doc["leaves"]:
                errors.append(f"extensions.{name}: owner {extension['owner']!r} is not a leaf")
            if extension["applicability"] not in ("required", "inapplicable"):
                errors.append(f"extensions.{name}: unsupported applicability")
    ids = set()
    for row in doc["obligations"]:
        if not isinstance(row, dict):
            errors.append("obligation is not an object")
            continue
        name = row.get("id", "?")
        if name in ids:
            errors.append(f"duplicate obligation {name}")
        ids.add(name)
        allowed = REQUIRED_ROW | IMPLEMENTED_ROW | OPTIONAL_ROW
        if REQUIRED_ROW - set(row) or set(row) - allowed:
            errors.append(f"obligation {name}: missing {sorted(REQUIRED_ROW - set(row))}, unknown {sorted(set(row) - allowed)}")
            continue
        if row["area"] not in AREAS or row["applicability"] not in APPLICABILITY:
            errors.append(f"obligation {name}: unknown area or applicability")
        if row["applicability"] == "required":
            if IMPLEMENTED_ROW - set(row):
                errors.append(f"obligation {name}: required without {sorted(IMPLEMENTED_ROW - set(row))}")
            elif row["leaf"] not in doc["leaves"]:
                errors.append(f"obligation {name}: unknown leaf {row['leaf']!r}")
        elif row["applicability"] in ("inapplicable", "deferred") and not row.get("reason"):
            errors.append(f"obligation {name}: {row['applicability']} without a reason")
    return errors


def _test_defined(root: Path, reference: str) -> bool:
    path, _, name = reference.partition("::")
    if not name or not path.startswith("scripts/test_") or not (root / path).is_file():
        return False
    return re.search(rf"^\s*(class|def) {re.escape(name)}\b", (root / path).read_text(), re.M) is not None


def ledger_errors(doc: dict, root: Path) -> list[str]:
    """Coverage-ledger completeness and agreement with the executing owners (LC03, LC10)."""
    errors = []
    if validate_profile(doc):
        return ["profile does not validate"]
    rows = doc["obligations"]
    for area in AREAS:
        if not any(row["area"] == area for row in rows):
            errors.append(f"coverage ledger has no obligation for area {area!r}")
    for row in rows:
        if row["applicability"] == "incomplete":
            errors.append(f"incomplete obligation {row['id']}: a required check has no implementation")
        if row["applicability"] == "required" and not _test_defined(root, row["acceptance"]):
            errors.append(f"obligation {row['id']}: acceptance case {row['acceptance']} is not defined")
        if "extension" in row and row["extension"] not in doc["extensions"]:
            errors.append(f"obligation {row['id']}: missing repository extension {row['extension']!r}")
    import gate_common
    import make_tasks
    if doc["modules"] != gate_common.MODULES:
        errors.append(f"profile modules {sorted(doc['modules'])} differ from the gated modules {sorted(gate_common.MODULES)}")
    goals = {goal: sorted(leaves) for goal, leaves in {**make_tasks.MODULE_GOALS, **make_tasks.LEAF_GOALS}.items()}
    if goals != doc["aliases"]:
        errors.append(f"Make goals and profile aliases differ: {sorted(set(goals) ^ set(doc['aliases'])) or 'leaf sets'}")
    floor = doc["extensions"].get("coverage-floor")
    if floor is None or floor["value"] != make_tasks.COVERAGE_FLOOR:
        errors.append("coverage-floor extension differs from the coverage owner")
    for name, owner in (("test-timeout", gate_common.TEST_TIMEOUTS), ("race-timeout", gate_common.RACE_TIMEOUTS)):
        declared = doc["extensions"].get(name)
        if declared is None or declared["value"] != owner:
            errors.append(f"{name} extension differs from the module bound owner in gate_common")
        elif set(owner) != set(doc["modules"]) or not all(isinstance(v, int) and not isinstance(v, bool) and v > 0
                                                         and v > gate_common.TIMEOUT_GRACE for v in owner.values()):
            errors.append(f"{name} extension needs one whole-second bound above the kill grace per module")
    pins = json.loads((root / doc["go"]["pins"]).read_text())["go"]
    if (doc["go"]["floor"], "go" + doc["go"]["preferred"]) != (pins["floor"], pins["toolchain"]):
        errors.append("profile Go pins differ from tools/versions.json")
    for path in doc["receipt"]["policy-inputs"]:
        if not (root / path).is_file():
            errors.append(f"policy input {path} is missing")
    return errors + graph_errors(doc)


def graph_errors(doc: dict) -> list[str]:
    """One graph: every leaf owned and explained, references resolved, no cycles (LC13)."""
    errors = []
    leaves = doc["leaves"]
    explained = {row.get("leaf") for row in doc["obligations"]}
    for name, leaf in leaves.items():
        if not str(leaf.get("owner", "")).strip():
            errors.append(f"leaf {name} has no owner")
        if name not in explained:
            errors.append(f"unexplained leaf {name}: no obligation selects it")
        for edge in leaf.get("requires", []) + leaf.get("consumes", []):
            if edge not in leaves:
                errors.append(f"leaf {name} references unknown leaf {edge}")
    state: dict[str, str] = {}

    def visit(name: str, path: list[str]) -> None:
        if state.get(name) == "done":
            return
        if state.get(name) == "active":
            errors.append("graph cycle: " + " -> ".join(path + [name]))
            return
        state[name] = "active"
        leaf = leaves.get(name, {})
        for edge in leaf.get("requires", []) + leaf.get("consumes", []):
            if edge in leaves:
                visit(edge, path + [name])
        state[name] = "done"
    for name in leaves:
        visit(name, [])
    return errors


def resolve(doc: dict, goals: list[str]) -> list[str]:
    """Executed leaves for Make goals: aliases coalesce, orchestrators expand to what they require."""
    selected: set[str] = set()
    pending = [leaf for goal in goals for leaf in doc["aliases"][goal]]
    while pending:
        leaf = pending.pop()
        if doc["leaves"][leaf]["context"] == "orchestrator":
            pending.extend(doc["leaves"][leaf]["requires"])
        elif leaf not in selected:
            selected.add(leaf)
            pending.extend(doc["leaves"][leaf]["requires"])
    return sorted(selected)


def compiler_versions(floor: str, preferred: str) -> list[str]:
    """The floor then the preferred Go, once each: equal pins are one compiler (0020 MADR S22)."""
    return list(dict.fromkeys((floor, preferred)))


def required_cells(doc: dict) -> list[dict]:
    """Every result a complete readiness receipt must hold, keyed by role, Go, module and leaf."""
    cells = []
    versions = compiler_versions(doc["go"]["floor"], doc["go"]["preferred"])
    executed = set(resolve(doc, ["preflight"]))
    for role_name, role in doc["roles"].items():
        if role["applicability"] != "required":
            continue
        base = {"role": role_name, "platform": role["platform"], "environment": role["environment"]}
        for leaf_name in sorted(executed):
            leaf = doc["leaves"][leaf_name]
            context = leaf["context"]
            if context == "cell":
                combos = [(go, module) for go in versions for module in doc["modules"]]
            elif context == "race-lane" and role["race"]:
                combos = [(doc["go"]["preferred"], module) for module in doc["modules"]]
            elif context == "every-role":
                combos = [(doc["go"]["preferred"], "*")]
            elif context == "session" and role["session"]:
                modules = list(doc["modules"]) if leaf["scope"] == "module" else ["*"]
                combos = [(doc["go"]["preferred"], module) for module in modules]
            else:
                combos = []
            for go, module in combos:
                cells.append(dict(base, go=go, module=module, leaf=leaf_name, cgo=leaf["cgo"],
                                  race=context == "race-lane"))
    return cells


def cell_key(row: dict) -> tuple:
    return (row.get("role"), row.get("go"), row.get("module"), row.get("leaf"))


def certify(doc: dict, results: list[dict]) -> list[str]:
    """Readiness only from complete, terminal, correctly contextualized passing results (LC08, LC12)."""
    errors = []
    if not results:
        return ["empty selection: no results"]
    index: dict[tuple, dict] = {}
    for row in results:
        if not isinstance(row, dict):
            errors.append(f"malformed result {row!r}")
            continue
        key = cell_key(row)
        if key in index:
            errors.append(f"duplicate result {key}")
        index[key] = row
    required = required_cells(doc)
    expected = {cell_key(cell): cell for cell in required}
    for key, cell in expected.items():
        row = index.get(key)
        if row is None:
            errors.append(f"missing result {key}")
            continue
        status = row.get("status")
        if status not in STATUSES:
            errors.append(f"malformed result {key}: status {status!r}")
        elif status != "pass":
            errors.append(f"{key}: {status}")
        for field in ("platform", "cgo", "race", "environment"):
            if row.get(field) != cell[field]:
                errors.append(f"{key}: {field} {row.get(field)!r}, required {cell[field]!r}")
        if not isinstance(row.get("duration"), (int, float)):
            errors.append(f"{key}: missing duration")
    for key in index.keys() - expected.keys():
        errors.append(f"unexpected result {key}")
    return errors


def coverage_diff(before: dict, after: dict) -> list[str]:
    """Consolidation may not lose a module, role, compiler, obligation, predicate or context (LC14)."""
    errors = []
    for name, path in before["modules"].items():
        if after["modules"].get(name) != path:
            errors.append(f"module {name} ({path}) lost or moved")
    if before["go"] != after["go"]:
        errors.append("compiler pins changed")
    for name, role in before["roles"].items():
        other = after["roles"].get(name)
        if other is None or any(other[field] != role[field] for field in ("platform", "environment", "race", "applicability")):
            errors.append(f"role {name} lost or weakened")
    for name, leaf in before["leaves"].items():
        other = after["leaves"].get(name)
        if other is None:
            continue
        lost = set(leaf["predicates"]) - set(other["predicates"])
        if lost:
            errors.append(f"leaf {name} lost predicates {sorted(lost)}")
        for field in ("context", "scope", "cgo", "count", "coverpkg"):
            if leaf.get(field) != other.get(field):
                errors.append(f"leaf {name} changed {field}: {leaf.get(field)!r} -> {other.get(field)!r}")
    after_rows = {row["id"]: row for row in after["obligations"]}
    for row in before["obligations"]:
        other = after_rows.get(row["id"])
        if other is None:
            errors.append(f"obligation {row['id']} removed")
            continue
        if row["applicability"] == "required" and other["applicability"] != "required":
            errors.append(f"obligation {row['id']} no longer required")
        if row.get("leaf") and other.get("leaf") != row["leaf"]:
            source = before["leaves"][row["leaf"]]
            target = after["leaves"].get(other.get("leaf"), {"predicates": [], "context": None})
            missing = set(source["predicates"]) - set(target["predicates"])
            if missing or target.get("context") != source["context"]:
                errors.append(f"obligation {row['id']} moved from {row['leaf']} to {other.get('leaf')} without equivalent coverage: {sorted(missing)}")
    return errors
