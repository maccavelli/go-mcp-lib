"""Hold .github/workflows/verify.yml to CI01, CI02, CI06 and CI08 locally, before any push.

The workflow is GitHub's execution surface for the same Make gates a local run uses; it holds
no gate logic of its own. This module parses the block-style YAML subset the workflow is
written in (anything else is a syntax error, so a construct this check cannot see cannot
hide in the file) and reports every contract violation as one line.

python3 -B scripts/verify_workflow.py [--workflow PATH]
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import shlex
import sys

import cicd_profile

ROOT = Path(__file__).resolve().parent.parent
WORKFLOW = ".github/workflows/verify.yml"
# GitHub-hosted label -> the native tuple the cell must prove (0002 CI02).
RUNNERS = {"ubuntu-latest": ("linux", "amd64"), "macos-latest": ("darwin", "arm64"),
           "windows-latest": ("windows", "amd64")}
PYTHON_FLOOR = "3.12"
SUMMARY = "summary"
# Each required job's Make goals, in order. Conformance runs once (see the workflow header).
SEQUENCES = {"native": ["setup-ci-npm", "setup-network", "pre-add-check", "coverage-check"],
             "race": ["setup-ci-npm", "setup-network", "race"],
             "conformance": ["setup-ci-npm", "setup-network", "conformance"]}
# 0027 N9: each gate job's setup step installs the pinned npm, then prepares the tools, in one Make invocation.
SETUP_RUN = "make setup-ci-npm setup-network"
SUMMARY_RUN = f"python scripts/ci_summary.py summary --workflow {WORKFLOW}"
PIN = re.compile(r"^\s*(?:- )?uses: [A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_./-]+)?@[0-9a-f]{40} # v\d+\.\d+\.\d+$")
EXPRESSION = re.compile(r"\$\{\{\s*matrix\.([A-Za-z0-9_-]+)\s*\}\}")
KEY = re.compile(r"^[A-Za-z0-9_][A-Za-z0-9_.-]*$")


class WorkflowSyntaxError(ValueError):
    """The text leaves the supported block-style YAML subset."""


def strip_comment(line: str) -> str:
    quote = ""
    for index, character in enumerate(line):
        if quote:
            if character == quote:
                quote = ""
        elif character in "'\"" and (index == 0 or line[index - 1] in " :-"):
            quote = character
        elif character == "#" and (index == 0 or line[index - 1] in " \t"):
            return line[:index].rstrip()
    return line.rstrip()


def scalar(text: str, number: int) -> str | None:
    if text == "":
        return None
    if text[0] in "'\"":
        quote = text[0]
        if len(text) < 2 or text[-1] != quote:
            raise WorkflowSyntaxError(f"line {number}: unterminated quoted scalar")
        body = text[1:-1]
        if quote == "'":
            if re.search(r"(?<!')'(?!')", body.replace("''", "")):
                raise WorkflowSyntaxError(f"line {number}: stray quote")
            return body.replace("''", "'")
        if '"' in body.replace('\\"', "") or "\\" in body.replace('\\"', "").replace("\\\\", ""):
            raise WorkflowSyntaxError(f"line {number}: unsupported escape in double-quoted scalar")
        return body.replace('\\"', '"').replace("\\\\", "\\")
    if text[0] in "{[&*!|>%@`" or text.startswith("- "):
        raise WorkflowSyntaxError(f"line {number}: unsupported YAML construct {text[:12]!r}")
    return text


def lines_of(text: str) -> list[tuple[int, int, str]]:
    found = []
    for number, raw in enumerate(text.splitlines(), 1):
        if "\t" in raw[:len(raw) - len(raw.lstrip(" \t"))]:
            raise WorkflowSyntaxError(f"line {number}: tab indentation")
        content = strip_comment(raw)
        if not content.strip():
            continue
        if content.strip() in {"---", "..."}:
            raise WorkflowSyntaxError(f"line {number}: document markers are not supported")
        found.append((number, len(content) - len(content.lstrip(" ")), content.strip()))
    return found


def split_pair(content: str, number: int) -> tuple[str, str]:
    if content.endswith(":"):
        key, value = content[:-1], ""
    elif ": " in content:
        key, value = content.split(": ", 1)
    else:
        raise WorkflowSyntaxError(f"line {number}: expected 'key: value'")
    if not KEY.match(key):
        raise WorkflowSyntaxError(f"line {number}: unsupported key {key!r}")
    return key, value.strip()


def parse_block(lines: list[tuple[int, int, str]], start: int, indent: int) -> tuple[object, int]:
    if lines[start][2] == "-" or lines[start][2].startswith("- "):
        return parse_sequence(lines, start, indent)
    return parse_mapping(lines, start, indent)


def parse_mapping(lines: list[tuple[int, int, str]], start: int, indent: int) -> tuple[dict, int]:
    result: dict = {}
    index = start
    while index < len(lines):
        number, column, content = lines[index]
        if column < indent:
            break
        if column > indent:
            raise WorkflowSyntaxError(f"line {number}: unexpected indentation")
        if content == "-" or content.startswith("- "):
            raise WorkflowSyntaxError(f"line {number}: sequence item inside a mapping")
        key, value = split_pair(content, number)
        if key in result:
            raise WorkflowSyntaxError(f"line {number}: duplicate key {key!r}")
        index += 1
        if value:
            result[key] = scalar(value, number)
        elif index < len(lines) and lines[index][1] > indent:
            result[key], index = parse_block(lines, index, lines[index][1])
        else:
            result[key] = None
    return result, index


def parse_sequence(lines: list[tuple[int, int, str]], start: int, indent: int) -> tuple[list, int]:
    result: list = []
    index = start
    while index < len(lines):
        number, column, content = lines[index]
        if column < indent:
            break
        if column > indent or not (content == "-" or content.startswith("- ")):
            raise WorkflowSyntaxError(f"line {number}: expected a sequence item")
        item = content[1:].strip()
        if not item:
            raise WorkflowSyntaxError(f"line {number}: empty or nested-block sequence item")
        if re.match(r"^[A-Za-z0-9_][A-Za-z0-9_.-]*:( |$)", item):
            # "- key: value" opens a mapping whose keys align two columns in.
            virtual = [(number, indent + 2, item)]
            end = index + 1
            while end < len(lines) and lines[end][1] > indent:
                end += 1
            value, consumed = parse_mapping(virtual + lines[index + 1:end], 0, indent + 2)
            if consumed != end - index:
                raise WorkflowSyntaxError(f"line {number}: malformed mapping item")
            result.append(value)
            index = end
        else:
            result.append(scalar(item, number))
            index += 1
            if index < len(lines) and lines[index][1] > indent:
                raise WorkflowSyntaxError(f"line {lines[index][0]}: unexpected indentation")
    return result, index


def parse(text: str) -> dict:
    lines = lines_of(text)
    if not lines:
        raise WorkflowSyntaxError("empty document")
    if lines[0][1] != 0:
        raise WorkflowSyntaxError(f"line {lines[0][0]}: document must start at column 0")
    document, index = parse_mapping(lines, 0, 0)
    if index != len(lines):
        raise WorkflowSyntaxError(f"line {lines[index][0]}: trailing content")
    return document


def make_targets(path: Path) -> set[str]:
    """Public Make targets: explicit rule heads, with continuations, not internal or special names."""
    targets: set[str] = set()
    logical = []
    pending = ""
    for raw in path.read_text().splitlines():
        if raw.startswith("\t") and not pending:
            continue
        line = pending + raw.split("#", 1)[0]
        if line.endswith("\\"):
            pending = line[:-1] + " "
            continue
        pending = ""
        logical.append(line)
    for line in logical:
        match = re.match(r"^([^:=\s][^:=]*):(?![=:])", line)
        if match:
            targets.update(name for name in match.group(1).split() if not name.startswith((".", "_")))
    return targets


def make_goals() -> set[str]:
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    import make_tasks
    return set(make_tasks.GOALS)


def substitute(value: object, cell: dict) -> str:
    return EXPRESSION.sub(lambda match: str(cell.get(match.group(1), match.group(0))), str(value))


def cells(job: dict) -> list[dict]:
    matrix = ((job.get("strategy") or {}).get("matrix") or {})
    include = matrix.get("include") if isinstance(matrix, dict) else None
    return [cell for cell in include if isinstance(cell, dict)] if isinstance(include, list) else [{}]


def expected_cells(go_versions: list[str]) -> list[tuple[str, str, str, str]]:
    return sorted((label, goos, goarch, go) for label, (goos, goarch) in RUNNERS.items() for go in go_versions)


def check_matrix(name: str, job: dict, go_versions: list[str]) -> list[str]:
    errors = []
    strategy = job.get("strategy") or {}
    if strategy.get("fail-fast") != "false":
        errors.append(f"{name} matrix: fail-fast must be false so every cell reports")
    matrix = strategy.get("matrix")
    if not isinstance(matrix, dict) or set(matrix) != {"include"}:
        errors.append(f"{name} matrix: must be exactly one explicit include list")
        return errors
    found = []
    for cell in cells(job):
        if set(cell) != {"os", "goos", "goarch", "go"}:
            errors.append(f"{name} matrix: cell keys {sorted(cell)} are not os, goos, goarch, go")
            continue
        found.append((cell["os"], cell["goos"], cell["goarch"], cell["go"]))
    if sorted(found) != expected_cells(go_versions):
        errors.append(f"{name} matrix: cells {sorted(found)} != required {expected_cells(go_versions)}")
    if job.get("runs-on") != "${{ matrix.os }}":
        errors.append(f"{name} matrix: runs-on must be the cell's os")
    return errors


def run_goals(run: str) -> list[str] | None:
    words = shlex.split(run)
    if len(words) < 2 or words[0] != "make" or any(word.startswith("-") or "=" in word for word in words[1:]):
        return None
    return words[1:]


def check_job_steps(name: str, job: dict, workflow_env: dict, pins: dict, targets: set[str], goals: set[str]) -> list[str]:
    errors: list[str] = []
    floor, preferred = pins["go"]["floor"], pins["go"]["toolchain"].removeprefix("go")
    steps = job.get("steps")
    if not isinstance(steps, list) or not steps:
        return [f"{name}: no steps"]
    job_env = job.get("env") or {}
    sequence = []
    for number, step in enumerate(steps, 1):
        if not isinstance(step, dict):
            errors.append(f"{name} step {number}: not a mapping")
            continue
        label = f"{name} step {number} ({step.get('name', '?')})"
        cgo = (step.get("env") or {}).get("CGO_ENABLED", job_env.get("CGO_ENABLED", workflow_env.get("CGO_ENABLED")))
        run, uses = step.get("run"), step.get("uses")
        if (run is None) == (uses is None):
            errors.append(f"{label}: needs exactly one of run or uses")
            continue
        race = run == "make race"
        if race and name != "race":
            errors.append(f"{label}: make race belongs only to the race job")
        wanted = "1" if race else "0"
        if cgo != wanted:
            errors.append(f"{label}: CGO_ENABLED is {cgo!r}; {'race' if race else 'non-race'} steps require {wanted}")
        if uses is not None:
            action = str(uses).split("@", 1)[0]
            settings = step.get("with") or {}
            if action == "actions/checkout" and settings.get("persist-credentials") != "false":
                errors.append(f"{label}: checkout must set persist-credentials: false")
            # TestRepairA13Recovery reads pinned historical Git objects; the default depth-1 clone lacks them.
            if action == "actions/checkout" and name != SUMMARY and settings.get("fetch-depth") != "0":
                errors.append(f"{label}: checkout must set fetch-depth: 0 (tests read pinned historical Git objects)")
            if action == "actions/setup-python" and settings.get("python-version") != PYTHON_FLOOR:
                errors.append(f"{label}: python-version must be the {PYTHON_FLOOR} floor")
            if action == "actions/setup-node" and settings.get("node-version") != pins["conformance"]["node"]:
                errors.append(f"{label}: node-version must be {pins['conformance']['node']} from tools/versions.json")
            if action == "actions/setup-go" and settings.get("go-version") not in {floor, preferred, "${{ matrix.go }}"}:
                errors.append(f"{label}: go-version {settings.get('go-version')!r} is not a pinned Go version")
            continue
        if name == SUMMARY:
            if run != SUMMARY_RUN or (step.get("env") or {}).get("CI_NEEDS") != "${{ toJSON(needs) }}":
                errors.append(f"{label}: summary must run '{SUMMARY_RUN}' with CI_NEEDS: ${{{{ toJSON(needs) }}}}")
            sequence.append("summary")
            continue
        if str(run).startswith("python scripts/ci_summary.py native "):
            continue
        made = run_goals(str(run))
        if made is None:
            errors.append(f"{label}: '{run}' is not a Make gate (CI01: no second gate implementation)")
            continue
        for goal in made:
            if goal not in targets or goal not in goals:
                errors.append(f"{label}: unknown make goal {goal!r} (Makefile target and make_tasks goal required)")
        sequence.extend(made)
    expected = ["summary"] if name == SUMMARY else SEQUENCES.get(name)
    if expected is not None and sequence != expected:
        errors.append(f"{name}: gate sequence {sequence} != required {expected}")
    errors.extend(check_toolchains(name, job, steps, floor, preferred))
    return errors


def check_toolchains(name: str, job: dict, steps: list, floor: str, preferred: str) -> list[str]:
    """Walk each cell: tools are prepared with the preferred Go; each gate runs at the cell's Go."""
    errors = []
    if name == SUMMARY:
        return errors
    for cell in cells(job):
        label = job.get("runs-on") if not cell else f"{cell.get('os')} go{cell.get('go')}"
        runner = RUNNERS.get(substitute(job.get("runs-on"), cell))
        cell_go = cell.get("go", preferred)
        if cell_go not in {floor, preferred}:
            errors.append(f"{name} {label}: cell Go {cell_go!r} is not a pinned version")
        current = None
        for step in steps:
            if not isinstance(step, dict):
                continue
            uses, run = str(step.get("uses", "")), step.get("run")
            if uses.startswith("actions/setup-go@"):
                current = substitute((step.get("with") or {}).get("go-version"), cell)
            if run is None:
                continue
            run = substitute(run, cell)
            if run == SETUP_RUN and current != preferred:
                errors.append(f"{name} {label}: setup-network runs at Go {current!r}; pinned tools need Go {preferred}")
            elif run.startswith("make ") and run != SETUP_RUN and current != cell_go:
                errors.append(f"{name} {label}: '{run}' runs at Go {current!r}, not the cell's Go {cell_go}")
            elif run.startswith("python scripts/ci_summary.py native "):
                want = ["python", "scripts/ci_summary.py", "native", "--goos", runner[0] if runner else "?",
                        "--goarch", runner[1] if runner else "?", "--go", str(current), "--cgo", "0"]
                if shlex.split(run) != want:
                    errors.append(f"{name} {label}: native identity check {run!r} != {' '.join(want)!r}")
        if not any(str(step.get("run", "")).startswith("python scripts/ci_summary.py native ")
                   for step in steps if isinstance(step, dict)):
            errors.append(f"{name} {label}: no native identity check")
    return errors


def check_document(document: dict, text: str, pins: dict, targets: set[str], goals: set[str]) -> list[str]:
    errors = []
    triggers = document.get("on")
    if triggers != {"pull_request": None, "push": {"branches": ["main"]}}:
        errors.append(f"triggers: {triggers!r} != pull_request and push to main")
    if document.get("permissions") != {"contents": "read"}:
        errors.append("permissions: workflow must declare exactly contents: read (CI08 least privilege)")
    env = document.get("env") or {}
    for key, value in (("CGO_ENABLED", "0"), ("GO_MCP_DEDICATED_RUNNER", "1"), ("GOTOOLCHAIN", "local")):
        if env.get(key) != value:
            errors.append(f"env: {key} must be {value!r} at workflow level")
    if "secrets." in text or "secrets[" in text:
        errors.append("secrets: the workflow needs no secrets")
    for number, line in enumerate(text.splitlines(), 1):
        if re.match(r"^\s*(?:- )?uses:", line) and not PIN.match(line):
            errors.append(f"line {number}: action not pinned to a full commit SHA with a '# vX.Y.Z' comment")
    jobs = document.get("jobs")
    if not isinstance(jobs, dict) or set(jobs) != {*SEQUENCES, SUMMARY}:
        errors.append(f"jobs: {sorted(jobs) if isinstance(jobs, dict) else jobs!r} != {sorted({*SEQUENCES, SUMMARY})}")
        jobs = jobs if isinstance(jobs, dict) else {}
    floor, preferred = pins["go"]["floor"], pins["go"]["toolchain"].removeprefix("go")
    for name, job in jobs.items():
        if not isinstance(job, dict):
            errors.append(f"{name}: job is not a mapping")
            continue
        if "permissions" in job and job["permissions"] != {"contents": "read"}:
            errors.append(f"{name}: job permissions widen the workflow's contents: read")
        if not str(job.get("timeout-minutes", "")).isdigit() or int(job["timeout-minutes"]) <= 0:
            errors.append(f"{name}: explicit positive timeout-minutes required")
        if name == "native":
            errors.extend(check_matrix(name, job, cicd_profile.compiler_versions(floor, preferred)))
        elif name == "race":
            errors.extend(check_matrix(name, job, [preferred]))
        elif name == "conformance" and (job.get("runs-on") != "ubuntu-latest" or "strategy" in job):
            errors.append("conformance: runs once, on ubuntu-latest, without a matrix")
        if name == SUMMARY:
            required = sorted(set(jobs) - {SUMMARY})
            if sorted(job.get("needs") or []) != required:
                errors.append(f"summary needs {job.get('needs')!r} != every other job {required}")
            if job.get("if") != "${{ always() }}":
                errors.append("summary: must run with if: ${{ always() }} so failures and cancellations reach it")
        elif "needs" in job or "if" in job:
            errors.append(f"{name}: a required job must not be conditional or wait on another")
        errors.extend(check_job_steps(name, job, env, pins, targets, goals))
    return errors


def check(root: Path, workflow: Path) -> list[str]:
    try:
        text = workflow.read_text()
        document = parse(text)
        pins = json.loads((root / "tools/versions.json").read_text())
        return check_document(document, text, pins, make_targets(root / "Makefile"), make_goals())
    except WorkflowSyntaxError as exc:
        return [f"syntax: {exc}"]
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
        return [f"input: {exc}"]


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--workflow", type=Path, default=ROOT / WORKFLOW)
    args = parser.parse_args(argv)
    errors = check(ROOT, args.workflow)
    for error in errors:
        print(f"FAIL workflow: {error}")
    if not errors:
        print("pass workflow: CI01 shared gates, CI02 matrix and CGO, CI06 summary, CI08 boundary")
    return int(bool(errors))


if __name__ == "__main__":
    sys.exit(main())
