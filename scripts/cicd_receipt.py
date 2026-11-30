"""Exact-commit readiness receipts, local vulnerability evidence and pre-push validation.

0002 MADR CI03-CI05 and LC09, 0009 REPORT D3 C: a push is ready only when every
outgoing tip has an unaltered, complete receipt younger than the profile limit, bound
to the same profile, policy inputs and local tools, plus fresh, successful, single-use
vulnerability evidence from the owner's installed scanner. Receipts, evidence and the
HMAC key live under the git common directory, never in tracked source. Nothing here
installs a scanner, edits a hook or contacts a remote.
"""

from __future__ import annotations

from datetime import datetime, timezone
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import tempfile
import time

import cicd_profile
from cicd_runtime import git_blob, input_hashes, snapshot
from gate_common import run

RECEIPT_SCHEMA = "go-mcp-lib/readiness-receipt"
EVIDENCE_SCHEMA = "go-mcp-lib/vulnerability-evidence"
PROFILE_PATH = "tools/cicd-profile.json"
RECEIPT_FIELDS = {"schema", "version", "candidate", "profile", "inputs", "tools", "results", "deferred", "cost",
                  "started_at", "completed_at", "integrity"}
EVIDENCE_FIELDS = {"schema", "version", "commit", "tree", "scanner", "modules", "status", "started_at", "completed_at",
                   "nonce", "integrity"}
MODULE_FIELDS = {"exit", "called", "total", "report-sha256"}
ZERO = re.compile(r"^0+$")
SHA = re.compile(r"^[0-9a-f]{40}([0-9a-f]{24})?$")


def timestamp(seconds: float) -> str:
    return datetime.fromtimestamp(int(seconds), timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def parse_time(text) -> float:
    if not isinstance(text, str) or not re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", text):
        raise ValueError(f"malformed timestamp {text!r}")
    return datetime.strptime(text, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc).timestamp()


def git(repo: Path, *args: str) -> str:
    result = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, check=False)
    if result.returncode:
        raise ValueError(f"git {' '.join(args)}: {result.stderr.strip()}")
    return result.stdout.strip()


def state_dir(repo: Path) -> Path:
    return Path(git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")) / "go-mcp-cicd"


def load_key(state: Path, create: bool = False) -> bytes:
    path = state / "receipt.key"
    if not path.exists():
        if not create:
            raise ValueError(f"receipt key {path} missing; run make preflight in this clone")
        state.mkdir(parents=True, exist_ok=True)
        descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(descriptor, "wb") as handle:
            handle.write(secrets.token_bytes(32))
    key = path.read_bytes()
    if len(key) != 32:
        raise ValueError(f"receipt key {path} is malformed")
    return key


def canonical(document: dict) -> bytes:
    return json.dumps(document, sort_keys=True, separators=(",", ":")).encode()


def seal(document: dict, key: bytes) -> dict:
    body = {name: value for name, value in document.items() if name != "integrity"}
    mac = hmac.new(key, canonical(body), hashlib.sha256).hexdigest()
    return dict(body, integrity={"algorithm": "hmac-sha256", "key-id": hashlib.sha256(key).hexdigest()[:16], "mac": mac})


def integrity_errors(document: dict, key: bytes) -> list[str]:
    seal_ = document.get("integrity")
    if not isinstance(seal_, dict) or seal_.get("algorithm") != "hmac-sha256":
        return ["missing or unsupported integrity seal"]
    expected = seal(document, key)["integrity"]
    if seal_.get("key-id") != expected["key-id"]:
        return ["sealed by a different key"]
    if not hmac.compare_digest(str(seal_.get("mac")), expected["mac"]):
        return ["altered: integrity seal does not match the content"]
    return []


def _write(path: Path, document: dict) -> Path:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(f".{path.name}.{os.getpid()}.tmp")
    descriptor = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(descriptor, "w") as handle:
        handle.write(json.dumps(document, indent=2, sort_keys=True) + "\n")
    os.replace(temporary, path)
    return path


def commit_profile(repo: Path, commit: str) -> dict:
    """The candidate's own profile, as committed, validated strictly."""
    body = git_blob(repo, commit, PROFILE_PATH)
    if body is None:
        raise ValueError(f"candidate {commit} has no {PROFILE_PATH}")
    document = json.loads(body)
    errors = cicd_profile.validate_profile(document)
    if errors:
        raise ValueError(f"candidate profile invalid: {errors[0]}")
    return document


def tree_of(repo: Path, commit: str) -> str:
    return git(repo, "rev-parse", f"{commit}^{{tree}}")


def build_receipt(repo: Path, commit: str, profile: dict, *, results: list[dict], tools: dict, cost: dict,
                  started_at: str, completed_at: str) -> dict:
    body = git_blob(repo, commit, PROFILE_PATH) or b""
    return {"schema": RECEIPT_SCHEMA, "version": 1,
            "candidate": {"commit": commit, "tree": tree_of(repo, commit)},
            "profile": {"path": PROFILE_PATH, "sha256": hashlib.sha256(body).hexdigest(), "version": profile["version"]},
            "inputs": input_hashes(repo, commit, profile["receipt"]["policy-inputs"]),
            "tools": tools, "results": results,
            "deferred": [{"id": row["id"], "applicability": row["applicability"], "reason": row["reason"]}
                         for row in profile["obligations"] if row["applicability"] in ("deferred", "inapplicable")],
            "cost": cost, "started_at": started_at, "completed_at": completed_at}


def receipt_path(state: Path, commit: str) -> Path:
    return state / "receipts" / f"{commit}.json"


def write_receipt(state: Path, receipt: dict, key: bytes) -> Path:
    return _write(receipt_path(state, receipt["candidate"]["commit"]), seal(receipt, key))


def _age_errors(name: str, document: dict, now: float, limit: int) -> list[str]:
    try:
        started, completed = parse_time(document["started_at"]), parse_time(document["completed_at"])
    except (KeyError, ValueError) as exc:
        return [f"{name}: {exc}"]
    if started > completed:
        return [f"{name}: started after it completed"]
    if completed > now:
        return [f"{name}: future-dated completion {document['completed_at']}"]
    age = now - completed
    if age >= limit:
        return [f"{name}: expired, age {int(age)} s is at least {limit} s; run a new preflight" if name == "receipt"
                else f"{name}: expired, age {int(age)} s is at least {limit} s"]
    return []


def receipt_errors(repo: Path, commit: str, receipt, key: bytes, now: float, tools_now: dict | None) -> list[str]:
    if not isinstance(receipt, dict) or set(receipt) != RECEIPT_FIELDS:
        return [f"malformed receipt: fields {sorted(set(receipt) ^ RECEIPT_FIELDS) if isinstance(receipt, dict) else receipt!r}"]
    if receipt["schema"] != RECEIPT_SCHEMA or receipt["version"] != 1:
        return ["unsupported receipt schema or version"]
    errors = integrity_errors(receipt, key)
    if errors:
        return errors
    tree = tree_of(repo, commit)
    if receipt["candidate"] != {"commit": commit, "tree": tree}:
        return [f"mismatched candidate {receipt['candidate']}; outgoing tip is {commit} tree {tree}"]
    profile = commit_profile(repo, commit)
    committed = hashlib.sha256(git_blob(repo, commit, PROFILE_PATH) or b"").hexdigest()
    if receipt["profile"].get("sha256") != committed:
        errors.append("policy changed: receipt profile differs from the candidate's profile")
    current = input_hashes(repo, commit, profile["receipt"]["policy-inputs"])
    if receipt["inputs"] != current:
        changed = sorted(path for path in set(current) | set(receipt["inputs"]) if current.get(path) != receipt["inputs"].get(path))
        errors.append(f"inputs changed: {changed}")
    errors += [f"incomplete evidence: {error}" for error in cicd_profile.certify(profile, receipt["results"])][:20]
    errors += _age_errors("receipt", receipt, now, profile["receipt"]["max-age-seconds"])
    if tools_now is not None:
        session = next(name for name, role in profile["roles"].items() if role["route"] == "session")
        recorded = receipt["tools"].get(session, {})
        for tool, value in tools_now.items():
            if recorded.get(tool) != value:
                errors.append(f"local tool changed: {tool} was {recorded.get(tool)!r}, now {value!r}")
    return errors


# Vulnerability evidence: produced from the owner's installed scanner, consumed once per push.

def parse_govulncheck(stream: str) -> dict:
    """Read govulncheck -format json; a called vulnerability is a finding whose trace reaches a function."""
    decoder, offset = json.JSONDecoder(), 0
    scanner, total, called, errors = None, set(), set(), []
    while True:
        while offset < len(stream) and stream[offset].isspace():
            offset += 1
        if offset >= len(stream):
            break
        try:
            message, offset = decoder.raw_decode(stream, offset)
        except ValueError as exc:
            errors.append(f"malformed scan output at {offset}: {exc}")
            break
        if not isinstance(message, dict):
            errors.append("scan message is not an object")
            continue
        if "config" in message:
            config = message["config"]
            scanner = {"name": config.get("scanner_name"), "version": config.get("scanner_version"),
                       "db": config.get("db"), "db-updated": config.get("db_last_modified")}
        finding = message.get("finding")
        if isinstance(finding, dict):
            total.add(finding.get("osv"))
            trace = finding.get("trace") or [{}]
            if isinstance(trace[0], dict) and trace[0].get("function"):
                called.add(finding.get("osv"))
    if scanner is None and not errors:
        errors.append("scan produced no scanner configuration")
    return {"scanner": scanner or {}, "total": len(total), "called": len(called), "errors": errors}


def build_evidence(repo: Path, commit: str, *, scanner: dict, modules: dict, started_at: str, completed_at: str) -> dict:
    passed = bool(modules) and all(row["exit"] == 0 and row["called"] == 0 for row in modules.values())
    return {"schema": EVIDENCE_SCHEMA, "version": 1, "commit": commit, "tree": tree_of(repo, commit), "scanner": scanner,
            "modules": modules, "status": "pass" if passed else "fail", "started_at": started_at,
            "completed_at": completed_at, "nonce": secrets.token_hex(16)}


def evidence_path(state: Path, commit: str) -> Path:
    return state / "vulnerability" / f"{commit}.json"


def write_evidence(state: Path, evidence: dict, key: bytes) -> Path:
    return _write(evidence_path(state, evidence["commit"]), seal(evidence, key))


def consumed_path(state: Path) -> Path:
    return state / "vulnerability" / "consumed.json"


def load_consumed(state: Path) -> set[str]:
    path = consumed_path(state)
    return set(json.loads(path.read_text())) if path.exists() else set()


def consume(state: Path, nonces: set[str]) -> None:
    _write(consumed_path(state), sorted(load_consumed(state) | nonces))  # type: ignore[arg-type]


def evidence_errors(repo: Path, commit: str, evidence, key: bytes, now: float, profile: dict, consumed: set[str]) -> list[str]:
    if not isinstance(evidence, dict) or set(evidence) != EVIDENCE_FIELDS:
        return ["malformed vulnerability evidence"]
    if evidence["schema"] != EVIDENCE_SCHEMA or evidence["version"] != 1:
        return ["unsupported vulnerability evidence schema"]
    errors = integrity_errors(evidence, key)
    if errors:
        return ["vulnerability evidence " + error for error in errors]
    if (evidence["commit"], evidence["tree"]) != (commit, tree_of(repo, commit)):
        return ["vulnerability evidence is for another candidate"]
    modules = evidence["modules"]
    if not isinstance(modules, dict) or set(modules) != set(profile["modules"]):
        errors.append(f"vulnerability evidence covers {sorted(modules) if isinstance(modules, dict) else modules}, not every module")
    else:
        for name, row in modules.items():
            if not isinstance(row, dict) or set(row) != MODULE_FIELDS or row["exit"] != 0 or row["called"] != 0:
                errors.append(f"vulnerability scan of {name} unsuccessful: {row}")
    if evidence["status"] != "pass":
        errors.append("vulnerability scan unsuccessful")
    errors += _age_errors("vulnerability evidence", evidence, now, profile["vulnerability"]["max-age-seconds"])
    if evidence["nonce"] in consumed:
        errors.append("vulnerability evidence already consumed by an earlier push; run make vuln-evidence")
    return errors


def produce_evidence(repo: Path, commit: str, state: Path, *, scanner: str | None, clock=time.time) -> dict:
    """Run the owner's installed govulncheck over every module of the exact commit."""
    if not scanner:
        raise ValueError("owner-managed govulncheck not found on PATH; this repository neither installs nor replaces it")
    profile = commit_profile(repo, commit)
    key = load_key(state, create=True)
    started = clock()
    modules, identity = {}, {}
    with tempfile.TemporaryDirectory(prefix="mcp-vuln-") as temporary:
        candidate = snapshot(repo, commit, Path(temporary) / "candidate")
        for name, relative in profile["modules"].items():
            result = run([scanner, "-format", "json", "./..."], candidate / relative, timeout=1800)
            parsed = parse_govulncheck(result.stdout)
            identity = identity or parsed["scanner"]
            for error in parsed["errors"]:
                print(f"FAIL vuln.{name}: {error}")
            modules[name] = {"exit": result.returncode or (1 if parsed["errors"] else 0), "called": parsed["called"],
                             "total": parsed["total"], "report-sha256": hashlib.sha256(result.stdout.encode()).hexdigest()}
            print(f"{'pass' if modules[name]['exit'] == 0 and not parsed['called'] else 'FAIL'} vuln.{name}: "
                  f"{parsed['called']} called of {parsed['total']} known vulnerabilities")
    evidence = build_evidence(repo, commit, scanner=identity, modules=modules, started_at=timestamp(started),
                              completed_at=timestamp(clock()))
    write_evidence(state, evidence, key)
    return evidence


def parse_prepush(text: str) -> list[dict]:
    """git pre-push stdin: <local ref> <local sha> <remote ref> <remote sha> per line."""
    updates = []
    for number, line in enumerate(text.splitlines(), 1):
        if not line.strip():
            continue
        fields = line.split()
        if len(fields) != 4 or not SHA.match(fields[1]) or not SHA.match(fields[3]):
            raise ValueError(f"malformed pre-push line {number}: {line!r}")
        updates.append({"local_ref": fields[0], "local": fields[1], "remote_ref": fields[2], "remote": fields[3]})
    if not updates:
        raise ValueError("empty pre-push input: no ref updates to qualify")
    return updates


def verify_push(repo: Path, text: str, *, now: float | None = None, state: Path | None = None,
                probe_tools=None) -> tuple[int, list[str]]:
    now = time.time() if now is None else now
    messages: list[str] = []
    try:
        state = state or state_dir(repo)
        updates = parse_prepush(text)
        key = load_key(state)
        tools_now = probe_tools() if probe_tools else None
    except (OSError, ValueError) as exc:
        return 1, [f"FAIL verify-receipt: {exc}"]
    consumed, nonces, failed = load_consumed(state), set(), False
    for update in updates:
        reference = update["remote_ref"]
        if ZERO.match(update["local"]):
            messages.append(f"skip {reference}: deletion pushes no commit")
            continue
        try:
            commit = git(repo, "rev-parse", "--verify", "--quiet", f"{update['local']}^{{commit}}")
            profile = commit_profile(repo, commit)
            path = receipt_path(state, commit)
            if not path.exists():
                errors = [f"missing receipt for {commit}; run make preflight"]
            else:
                try:
                    receipt = json.loads(path.read_text())
                except ValueError as exc:
                    receipt = None
                    errors = [f"malformed receipt {path.name}: {exc}"]
                else:
                    errors = receipt_errors(repo, commit, receipt, key, now, tools_now)
            evidence_file = evidence_path(state, commit)
            if not evidence_file.exists():
                errors.append(f"missing vulnerability evidence for {commit}; run make vuln-evidence")
            else:
                try:
                    evidence = json.loads(evidence_file.read_text())
                except ValueError:
                    evidence = None
                errors += evidence_errors(repo, commit, evidence, key, now, profile, consumed)
                if isinstance(evidence, dict) and "nonce" in evidence:
                    nonces.add(evidence["nonce"])
        except (OSError, ValueError, KeyError, TypeError) as exc:
            errors = [str(exc)]
        if errors:
            failed = True
            messages.extend(f"FAIL {reference} {update['local'][:12]}: {error}" for error in errors)
        else:
            messages.append(f"accept {reference} {commit}")
    if failed:
        return 1, messages
    consume(state, nonces)
    return 0, messages


def probe_local_tools(root: Path) -> dict:
    """The session host's current compiler and pinned linter identity, for receipt reuse checks."""
    from gate_common import linter
    pins = json.loads((root / "tools/versions.json").read_text())
    version = run(["go", "version"], root)
    _, errors = linter(root, pins)
    return {"go": version.stdout.strip(),
            "golangci-lint": pins["lint"]["golangci-lint"]["version"] if not errors else "unavailable"}


def scanner_path() -> str | None:
    return shutil.which("govulncheck")
