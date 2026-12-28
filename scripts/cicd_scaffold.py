"""Idempotent, journaled application of the managed local CI/CD scaffold (0002 LC02, LC04-LC07).

The scaffold manages one delimited Makefile section; tools/cicd-managed.json records
its version, base digest and prior states. Inspection never writes. Application
writes only when the desired state differs, re-checks its base before publishing,
journals the prior and intended bytes, and refuses to continue after an interruption
until `recover` completes or discards it without overwriting later edits.
"""

from __future__ import annotations

import difflib
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

RECORD = "tools/cicd-managed.json"
SCHEMA = "go-mcp-lib/cicd-managed"
RECORD_VERSION = 1
MARKER = "local-cicd-scaffolding"
BEGIN = f"# BEGIN {MARKER} managed section\n"
END = f"# END {MARKER} managed section\n"
CURRENT = "1.0.0"
TEMPLATES = {
    "1.0.0": BEGIN
    + ".PHONY: preflight verify-receipt vuln-evidence cicd-inspect\n"
    + "preflight verify-receipt vuln-evidence cicd-inspect: _local-checks\n"
    + END,
}
# Reviewed (from, to) version pairs. A single published version has no migration.
MIGRATIONS: set[tuple[str, str]] = set()


CRLF_REASON = "Makefile has CRLF line endings; the managed section is byte-exact LF"


class ScaffoldError(Exception):
    """A named refusal; nothing unreported was published."""


def sha256(text: str | bytes) -> str:
    return hashlib.sha256(text.encode() if isinstance(text, str) else text).hexdigest()


def default_state(root: Path) -> Path:
    result = subprocess.run(["git", "-C", str(root), "rev-parse", "--path-format=absolute", "--git-common-dir"],
                            capture_output=True, text=True, check=False)
    base = Path(result.stdout.strip()) if result.returncode == 0 and result.stdout.strip() else root / ".cache"
    return base / "go-mcp-cicd"


def journal_path(state: Path) -> Path:
    return state / "apply.journal.json"


def section(text: str) -> str | None:
    """The managed block, BEGIN through END inclusive, or None."""
    start = text.find(BEGIN)
    if start < 0:
        return None
    end = text.find(END, start)
    return None if end < 0 else text[start:end + len(END)]


def _logical_lines(text: str) -> list[str]:
    return text.replace("\\\n", " ").splitlines()


def ownership_errors(text: str) -> list[str]:
    """Reject a second managed block, managed targets defined elsewhere, or another runner."""
    errors = []
    if text.count(BEGIN) > 1 or text.count(END) > 1:
        errors.append("duplicate managed section")
    managed = section(text) or ""
    outside = text.replace(managed, "", 1) if managed else text
    managed_targets = set()
    for line in _logical_lines(managed):
        if line and not line.startswith(("#", ".PHONY")) and ":" in line:
            managed_targets.update(line.split(":", 1)[0].split())
    for line in _logical_lines(outside):
        if not line or line.startswith(("#", "\t", ".PHONY", ".DEFAULT_GOAL")) or ":=" in line or ":" not in line:
            continue
        defined = set(line.split(":", 1)[0].split())
        for target in sorted(defined & managed_targets):
            errors.append(f"conflicting definition of managed target {target} outside the managed section")
    recipes = [line for line in _logical_lines(text) if line.startswith("\t")]
    if len(recipes) != 1 or "scripts/make_tasks.py" not in recipes[0]:
        errors.append(f"expected one dispatcher recipe through scripts/make_tasks.py; found {len(recipes)}: {recipes}")
    return errors


def safe_path(root: Path, relative: str) -> Path:
    if not relative or relative.startswith(("/", "\\")) or "\\" in relative or re.match(r"^[A-Za-z]:", relative):
        raise ScaffoldError(f"unsafe managed path {relative!r}: absolute or non-portable")
    parts = Path(relative).parts
    if ".." in parts:
        raise ScaffoldError(f"unsafe managed path {relative!r}: escapes the repository")
    current = root
    for part in parts:
        current = current / part
        if current.is_symlink():
            raise ScaffoldError(f"unsafe managed path {relative!r}: symlink at {current.relative_to(root)} -> {os.readlink(current)}")
    if not current.resolve().is_relative_to(root.resolve()):
        raise ScaffoldError(f"unsafe managed path {relative!r}: resolves outside the repository")
    return current


def _validate_sections(rows, *, history: bool) -> None:
    fields = {"path", "marker", "sha256"} | ({"text"} if history else set())
    if not isinstance(rows, list) or not rows:
        raise ScaffoldError("ownership record has no managed sections")
    for row in rows:
        if not isinstance(row, dict) or set(row) != fields:
            raise ScaffoldError(f"ownership record section has unknown or missing fields: {row!r}")
        if row["marker"] != MARKER or not isinstance(row["path"], str) or not re.fullmatch(r"[0-9a-f]{64}", str(row["sha256"])):
            raise ScaffoldError(f"ownership record section is invalid: {row!r}")


def load_record(root: Path) -> dict | None:
    path = safe_path(root, RECORD)
    if not path.exists():
        return None
    try:
        record = json.loads(path.read_text())
    except (OSError, ValueError) as exc:
        raise ScaffoldError(f"malformed ownership record {RECORD}: {exc}") from exc
    if not isinstance(record, dict) or set(record) != {"schema", "version", "scaffold-version", "sections", "history"}:
        raise ScaffoldError(f"ownership record {RECORD} has unknown or missing fields")
    if record["schema"] != SCHEMA:
        raise ScaffoldError(f"ownership record {RECORD} has schema {record['schema']!r}")
    if record["version"] != RECORD_VERSION:
        raise ScaffoldError(f"unsupported ownership record version {record['version']!r}")
    if record["scaffold-version"] not in TEMPLATES:
        raise ScaffoldError(f"unsupported scaffold version {record['scaffold-version']!r}")
    _validate_sections(record["sections"], history=False)
    if not isinstance(record["history"], list):
        raise ScaffoldError("ownership record history is not a list")
    for entry in record["history"]:
        if not isinstance(entry, dict) or set(entry) != {"scaffold-version", "sections"}:
            raise ScaffoldError("ownership record history entry has unknown or missing fields")
        _validate_sections(entry["sections"], history=True)
    for row in record["sections"]:
        safe_path(root, row["path"])
    return record


def render_record(version: str, text: str, history: list) -> str:
    record = {"schema": SCHEMA, "version": RECORD_VERSION, "scaffold-version": version,
              "sections": [{"path": "Makefile", "marker": MARKER, "sha256": sha256(text)}], "history": history}
    return json.dumps(record, indent=2) + "\n"


def read_base(path: Path) -> bytes | None:
    return path.read_bytes() if path.exists() else None


def _refuse_crlf(root: Path) -> None:
    """Name a CRLF Makefile before a text read normalises it away (0034 W7, W16)."""
    body = read_base(root / "Makefile")
    if body is not None and b"\r\n" in body:
        raise ScaffoldError(CRLF_REASON)


def _diff(expected: str, actual: str, name: str) -> str:
    return "".join(difflib.unified_diff(expected.splitlines(True), actual.splitlines(True),
                                        f"{name} (managed)", f"{name} (working tree)"))


def _desired(root: Path, version: str | None, history: list | None = None) -> tuple[dict, dict]:
    """Return (current bytes, desired text) for the Makefile and the record."""
    record = load_record(root)
    makefile = safe_path(root, "Makefile")
    record_path = safe_path(root, RECORD)
    base = {"Makefile": read_base(makefile), RECORD: read_base(record_path)}
    if base["Makefile"] is None:
        raise ScaffoldError("Makefile missing; the scaffold composes an existing Make entry point")
    if b"\r\n" in base["Makefile"]:
        raise ScaffoldError(CRLF_REASON)
    text = base["Makefile"].decode()
    errors = ownership_errors(text)
    if errors:
        raise ScaffoldError("; ".join(errors))
    target = version or (record["scaffold-version"] if record else CURRENT)
    if target not in TEMPLATES:
        raise ScaffoldError(f"unsupported scaffold version {target!r}")
    current = section(text)
    if current is None:
        new_text = text + ("" if text.endswith("\n") else "\n") + "\n" + TEMPLATES[target]
    else:
        recorded = record["sections"][0]["sha256"] if record else sha256(TEMPLATES[target])
        if sha256(current) != recorded:
            expected = next((t for t in TEMPLATES.values() if sha256(t) == recorded), TEMPLATES[target])
            raise ScaffoldError(f"conflict: managed section in Makefile was edited outside the scaffold\n{_diff(expected, current, 'Makefile')}")
        new_text = text.replace(current, TEMPLATES[target], 1)
    keep = record["history"] if record else []
    desired = {"Makefile": new_text, RECORD: render_record(target, TEMPLATES[target], keep if history is None else history)}
    return base, desired


def inspect(root: Path, state: Path | None = None) -> dict:
    """Read-only: report the delta between the working tree and the managed state."""
    state = state or default_state(root)
    if journal_path(state).exists():
        return {"status": "interrupted", "diff": "", "journal": str(journal_path(state))}
    try:
        record = load_record(root)
        makefile = safe_path(root, "Makefile")
        _refuse_crlf(root)
        text = makefile.read_text() if makefile.exists() else ""
        if record is None or section(text) is None:
            return {"status": "missing", "diff": _diff("", TEMPLATES[CURRENT], "Makefile")}
        _, desired = _desired(root, None)
    except ScaffoldError as exc:
        message = str(exc)
        status = "conflict" if message.startswith("conflict") else "invalid"
        return {"status": status, "diff": message, "error": message}
    changed = [name for name, body in desired.items() if read_base(root / name) != body.encode()]
    return {"status": "clean" if not changed else "drift", "diff": "", "changed": changed,
            "version": record["scaffold-version"]}


def readiness_errors(root: Path, state: Path | None = None) -> list[str]:
    report = inspect(root, state)
    if report["status"] != "clean":
        return [f"scaffold {report['status']}: {report.get('journal') or report.get('error') or report.get('changed') or 'not applied'}"]
    return []


def _lock(state: Path) -> Path:
    state.mkdir(parents=True, exist_ok=True)
    lock = state / "apply.lock"
    try:
        with lock.open("x") as handle:
            handle.write(f"pid={os.getpid()}\n")
    except FileExistsError as exc:
        raise ScaffoldError(f"concurrent application in progress: lock {lock} ({lock.read_text().strip()})") from exc
    return lock


def _write(path: Path, body: str) -> None:
    temporary = path.with_name(f".{path.name}.cicd-{os.getpid()}.tmp")
    mode = path.stat().st_mode if path.exists() else None
    try:
        temporary.write_text(body, newline="\n")
        if mode is not None:
            os.chmod(temporary, mode)
        os.replace(temporary, path)
    finally:
        if temporary.exists():
            temporary.unlink()


def _publish(root: Path, state: Path, base: dict, desired: dict) -> list[str]:
    changed = [name for name, body in desired.items() if base[name] != body.encode()]
    if not changed:
        return []
    lock = _lock(state)
    try:
        for name in changed:
            if read_base(root / name) != base[name]:
                raise ScaffoldError(f"{name} changed during application; nothing published")
        journal = {"root": str(root), "files": {name: {"prior": None if base[name] is None else base[name].decode(),
                                                      "intended": desired[name]} for name in changed}}
        journal_path(state).write_text(json.dumps(journal, indent=2) + "\n")
        try:
            for name in changed:
                _write(root / name, desired[name])
        except OSError as exc:
            raise ScaffoldError(f"write denied or failed for {name}: {exc}; journal retained at {journal_path(state)}") from exc
        journal_path(state).unlink()
    finally:
        lock.unlink()
    return changed


def _check_journal(state: Path) -> None:
    """Read-only refusals: an unfinished or concurrent application owns the managed files."""
    if journal_path(state).exists():
        raise ScaffoldError(f"interrupted application: journal {journal_path(state)}; run recover before applying")
    lock = state / "apply.lock"
    if lock.exists():
        raise ScaffoldError(f"concurrent application in progress: lock {lock} ({lock.read_text().strip()})")


def apply(root: Path, state: Path | None = None, version: str | None = None) -> dict:
    state = state or default_state(root)
    _check_journal(state)
    base, desired = _desired(root, version)
    return {"changed": _publish(root, state, base, desired)}


def migrate(root: Path, to: str, state: Path | None = None) -> dict:
    state = state or default_state(root)
    _check_journal(state)
    record = load_record(root)
    if record is None:
        raise ScaffoldError("no ownership record; apply the scaffold before migrating")
    source = record["scaffold-version"]
    if (source, to) not in MIGRATIONS or to not in TEMPLATES:
        raise ScaffoldError(f"unsupported migration from {source} to {to}")
    text = (root / "Makefile").read_text()
    current = section(text) or ""
    entry = {"scaffold-version": source, "sections": [{"path": "Makefile", "marker": MARKER,
                                                        "sha256": sha256(current), "text": current}]}
    base, desired = _desired(root, to, record["history"] + [entry])
    return {"changed": _publish(root, state, base, desired)}


def rollback(root: Path, state: Path | None = None) -> dict:
    state = state or default_state(root)
    _check_journal(state)
    record = load_record(root)
    if record is None or not record["history"]:
        raise ScaffoldError("no recorded prior managed state to roll back to")
    prior = record["history"][-1]
    if (record["scaffold-version"], prior["scaffold-version"]) not in MIGRATIONS:
        raise ScaffoldError(f"unsupported migration from {record['scaffold-version']} to {prior['scaffold-version']}")
    _refuse_crlf(root)
    text = (root / "Makefile").read_text()
    current = section(text)
    if current is None or sha256(current) != record["sections"][0]["sha256"]:
        raise ScaffoldError("conflict: managed section changed since the migration; resolve before rollback")
    restored = prior["sections"][0]["text"]
    base = {"Makefile": text.encode(), RECORD: read_base(root / RECORD)}
    desired = {"Makefile": text.replace(current, restored, 1),
               RECORD: render_record(prior["scaffold-version"], restored, record["history"][:-1])}
    return {"changed": _publish(root, state, base, desired)}


def recover(root: Path, state: Path | None = None) -> dict:
    """Finish a partly published change, or discard one that published nothing.

    Any file that is neither its prior nor its intended content was edited after
    the interruption; recovery stops and keeps the journal rather than overwrite it.
    """
    state = state or default_state(root)
    path = journal_path(state)
    if not path.exists():
        return {"recovered": []}
    journal = json.loads(path.read_text())
    states = {}
    for name, entry in journal["files"].items():
        current = read_base(root / name)
        prior = None if entry["prior"] is None else entry["prior"].encode()
        if current == entry["intended"].encode():
            states[name] = "intended"
        elif current == prior:
            states[name] = "prior"
        else:
            raise ScaffoldError(f"{name} was edited after the interrupted application; journal kept at {path}")
    lock = _lock(state)
    try:
        if "intended" in states.values():
            for name, value in states.items():
                if value == "prior":
                    _write(root / name, journal["files"][name]["intended"])
        path.unlink()
    finally:
        lock.unlink()
    return {"recovered": sorted(states), "action": "completed" if "intended" in states.values() else "discarded"}
