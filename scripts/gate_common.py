"""Shared, non-mutating execution and Go test accounting for local gates."""

from __future__ import annotations

import json
import os
import platform
from pathlib import Path
import re
import shutil
import signal
import subprocess
import tempfile
import time

# 0016 FR11: the fleet module moved to mcp-server-magictools; the gated modules
# are the runtime root and the maintainer generator.
MODULES = {"runtime": ".", "generator": "cmd/mcpgen"}
# Declared wall-time bound, in seconds, of one module's `go test ./...` in the
# test and race leaves: measured on the slowest supported host (the 4-CPU
# standalone linux role) with headroom, never unbounded. tools/cicd-profile.json
# declares the same values as the test-timeout and race-timeout extensions and
# cicd_profile.ledger_errors rejects any difference. The bound is the whole
# module run: its process tree is killed at the bound. go test's -timeout
# applies to each test binary separately, so it is set TIMEOUT_GRACE seconds
# lower: a binary that hangs from the start of the run panics with Go's
# goroutine dump before the kill.
TEST_TIMEOUTS = {"runtime": 600, "generator": 1800}
RACE_TIMEOUTS = {"runtime": 1200, "generator": 2400}
TIMEOUT_GRACE = 60
# The single-cpu leaf (0028 MADR K25): the public consumer run with GOMAXPROCS=1, which its nested consumer
# `go test` inherits. A resource update lost only with one CPU (0028 K23) failed CI while every multi-CPU local
# gate passed. The bound covers one consumer build and run (about 15 seconds) with headroom.
SINGLE_CPU_PACKAGE = "./internal/contracttest"
SINGLE_CPU_TEST = "TestPublicConsumer"
SINGLE_CPU_TIMEOUT = 300
# Native Windows runs npm and npx through their JavaScript entry points (npm_entry). Tests patch this flag;
# pathlib's own flavour still follows os.name.
WINDOWS = os.name == "nt"
# The OS names a test-inventory entry's "platforms" list may use (0036 X8): platform.system() in lower case.
PLATFORMS = frozenset({"darwin", "linux", "windows"})


def npm_entry(name: str = "npm") -> Path | None:
    """The JavaScript entry point of the npm (or npx) the gates run, or None when PATH has none.

    On native Windows run() executes the node_modules/npm/bin/<name>-cli.js beside the first shim on PATH;
    elsewhere the PATH executable is a symlink to that entry point, so its real path is the entry point.
    """
    executable = shutil.which(name)
    if not executable:
        return None
    if WINDOWS:
        return Path(executable).parent / "node_modules/npm/bin" / f"{name}-cli.js"
    return Path(executable).resolve()


def npm_prefix(entry: Path) -> Path:
    """The prefix npm installs that entry point's package under (0027 N16), by npm's own global layout.

    The package is <prefix>/node_modules/npm on Windows and <prefix>/lib/node_modules/npm elsewhere; any
    other layout is refused rather than guessed.
    """
    package = entry.parent.parent
    names = (entry.name, entry.parent.name, package.name, package.parent.name)
    if names != ("npm-cli.js", "bin", "npm", "node_modules") or not (WINDOWS or package.parent.parent.name == "lib"):
        raise ValueError(f"unrecognised npm layout: {entry}")
    return package.parent.parent if WINDOWS else package.parent.parent.parent


def native_npm_args(args: list[str]) -> list[str]:
    """On native Windows, npm and npx run as node and the entry point npm_entry resolves; elsewhere unchanged."""
    if not WINDOWS or args[0] not in {"npm", "npx"}:
        return args
    script = npm_entry(args[0])
    node = shutil.which("node")
    if not node or script is None or not script.is_file():
        raise OSError(f"native {args[0]} JavaScript entry point unavailable")
    return [node, str(script), *args[1:]]


def environment(*, network: bool = False, race: bool = False) -> dict[str, str]:
    """CGO is off for every Go process; only the race context turns it on (0002 LC12)."""
    env = dict(os.environ)
    for key in ("GOOS", "GOARCH", "GOEXPERIMENT", "GOENV", "GOTOOLDIR"):
        env.pop(key, None)
    env.update(CGO_ENABLED="1" if race else "0", GOWORK="off", GOTOOLCHAIN="local",
               GOFLAGS="-mod=readonly", GOENV="off")
    if not network:
        env.update(GOPROXY="off", GOSUMDB="off")
    return env


def race_command(args: list[str]) -> bool:
    """Only a direct `go test -race` invocation may run with CGO enabled."""
    return (len(args) >= 3 and Path(args[0]).name in {"go", "go.exe"}
            and args[1] == "test" and "-race" in args[2:])


def run(args: list[str], cwd: Path, *, network: bool = False,
        timeout: int = 600, gobin: Path | None = None,
        env_updates: dict[str, str] | None = None,
        race: bool = False) -> subprocess.CompletedProcess[str]:
    """Retain logs on disk; bound memory and terminate the process tree on timeout."""
    if race and not race_command(args):
        raise ValueError("race context is limited to go test -race")
    limit = 32 * 1024 * 1024
    directory = Path(tempfile.mkdtemp(prefix="mcp-gate-log-"))
    options = {"start_new_session": True} if os.name != "nt" else {
        "creationflags": subprocess.CREATE_NEW_PROCESS_GROUP}
    env = environment(network=network, race=race)
    if env_updates:
        if set(env_updates) - {"GO_MCP_LINTER", "GO_MCP_REVIVE", "GOMAXPROCS"}:
            raise ValueError("execution overrides are limited to prepared tool selection and the CPU count")
        env.update(env_updates)
    if gobin is not None:
        env["GOBIN"] = str(gobin)
    try:
        args = native_npm_args(args)
        with (directory / "stdout").open("wb") as out, (directory / "stderr").open("wb") as err:
            process = subprocess.Popen(args, cwd=cwd, env=env,
                                       stdout=out, stderr=err, **options)
            deadline = time.monotonic() + timeout
            failure = ""
            try:
                while process.poll() is None:
                    if time.monotonic() >= deadline:
                        failure = "command timed out"
                        break
                    # Child writers share these handles. Inspect metadata;
                    # querying the shared cursor can lose output on Windows.
                    if os.fstat(out.fileno()).st_size + os.fstat(err.fileno()).st_size > limit:
                        failure = "command log limit exceeded"
                        break
                    time.sleep(0.05)
            except BaseException:
                terminate_tree(process)
                raise
            if failure:
                terminate_tree(process)
            code = process.wait()
        with (directory / "stdout").open("rb") as handle:
            stdout = handle.read(limit).decode("utf-8", errors="replace")
        with (directory / "stderr").open("rb") as handle:
            stderr = handle.read(limit).decode("utf-8", errors="replace")
        if failure or (directory / "stdout").stat().st_size + (directory / "stderr").stat().st_size > limit:
            code = 124 if failure == "command timed out" else 125
            stderr += "\n" + (failure or "command log limit exceeded")
        result = subprocess.CompletedProcess(args, code, stdout, stderr)
        result.log_directory = str(directory)
        return result
    except OSError as exc:
        return subprocess.CompletedProcess(args, 127, "", str(exc))


def terminate_tree(process: subprocess.Popen) -> None:
    """Do not release a gate/preparation lock while its timed-out child survives."""
    if os.name == "nt":
        killed = subprocess.run(["taskkill", "/PID", str(process.pid), "/T", "/F"],
                                capture_output=True, timeout=30, check=False)
        if killed.returncode and process.poll() is None:
            raise RuntimeError("cannot terminate command tree")
    else:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
    process.wait(timeout=30)


def report(case: str, errors: list[str], detail: str = "") -> int:
    for error in errors:
        print(f"FAIL {case}: {error}")
    if not errors:
        print(f"pass {case}" + (f": {detail}" if detail else ""))
    return len(errors)


def selected_modules(selection: str) -> list[tuple[str, str]]:
    return list(MODULES.items()) if selection == "all" else [(selection, MODULES[selection])]


def account_tests(stdout: str, expected_packages: set[str],
                  no_test_packages: set[str] | None = None,
                  required_tests: set[tuple[str, str]] | None = None) -> tuple[list[str], int]:
    """Reconcile every package and test, including parallel/subtest lifecycles."""
    errors: list[str] = []
    no_test_packages = no_test_packages or set()
    packages: dict[str, str] = {}
    tests: dict[tuple[str, str], str] = {}
    build_output: set[str] = set()
    passed = 0
    for number, line in enumerate(stdout.splitlines(), 1):
        if not line.strip():
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            errors.append(f"line {number}: malformed JSON")
            continue
        if not isinstance(event, dict):
            errors.append(f"line {number}: event is not an object")
            continue
        action, package, test = (event.get(key) for key in ("Action", "Package", "Test"))
        if action in {"build-output", "build-fail"}:
            imported = event.get("ImportPath")
            if not isinstance(imported, str) or not imported or package is not None or test is not None:
                errors.append(f"line {number}: malformed build identity")
            elif action == "build-output":
                if not isinstance(event.get("Output"), str):
                    errors.append(f"{imported}: malformed build output")
                else:
                    build_output.add(imported)
            else:
                errors.append(f"{imported}: build failed")
                if imported not in build_output:
                    errors.append(f"{imported}: build failure diagnostics missing")
            continue
        if not isinstance(package, str) or package not in expected_packages:
            errors.append(f"line {number}: unknown or missing package {package!r}")
            continue
        if not isinstance(action, str) or action not in {
            "start", "run", "pause", "cont", "output", "pass", "fail", "skip", "bench"
        }:
            errors.append(f"line {number}: unsupported action {action!r}")
            continue
        if action == "output":
            if not isinstance(event.get("Output"), str):
                errors.append(f"{package}: malformed output event")
            continue
        if test is not None:
            if not isinstance(test, str) or not test:
                errors.append(f"{package}: invalid test identity")
                continue
            key = (package, test)
            state = tests.get(key)
            if packages.get(package) != "start":
                errors.append(f"{package}/{test}: test outside active package")
            if action == "run" and state is None:
                tests[key] = "run"
            elif action == "pause" and state == "run":
                tests[key] = "pause"
            elif action == "cont" and state == "pause":
                tests[key] = "run"
            elif action in {"pass", "fail", "skip"} and state == "run":
                tests[key] = action
                if action == "pass":
                    passed += 1
                else:
                    errors.append(f"{package}/{test}: unexpected {action}")
            else:
                errors.append(f"{package}/{test}: duplicate or invalid {state!r} -> {action}")
        elif action == "start" and package not in packages:
            packages[package] = "start"
        elif action in {"pass", "fail", "skip"} and packages.get(package) == "start":
            packages[package] = action
            empty_package = action == "skip" and package in no_test_packages and not any(key[0] == package for key in tests)
            if empty_package:
                packages[package] = "pass"
            elif action != "pass":
                errors.append(f"{package}: unexpected package {action}")
        else:
            errors.append(f"{package}: duplicate or invalid package transition {action}")
    for package in sorted(expected_packages):
        if packages.get(package) != "pass":
            errors.append(f"{package}: missing successful terminal package result")
    for (package, test), state in sorted(tests.items()):
        if state not in {"pass", "fail", "skip"}:
            errors.append(f"{package}/{test}: missing terminal test result")
    for package, test in sorted(required_tests or set()):
        if tests.get((package, test)) != "pass":
            errors.append(f"{package}/{test}: missing required passing test")
    if not passed:
        errors.append("no passing tests executed in selected module")
    return errors, passed


def package_inventory(root: Path, *, check_layout: bool = False) -> tuple[set[str], set[str], list[str]]:
    result = run(["go", "list", "-json", "./..."], root)
    names, no_tests = set(), set()
    errors = []
    packages = []
    remaining = result.stdout.strip()
    decoder = json.JSONDecoder()
    try:
        while remaining:
            package, end = decoder.raw_decode(remaining)
            if not isinstance(package, dict) or not isinstance(package.get("ImportPath"), str) or not package["ImportPath"]:
                raise ValueError("missing package identity")
            name = package["ImportPath"]
            if name in names:
                raise ValueError("duplicate package identity")
            for field in ("GoFiles", "TestGoFiles", "XTestGoFiles", "Imports"):
                values = package.get(field, [])
                if not isinstance(values, list) or any(not isinstance(value, str) for value in values):
                    raise ValueError("invalid package metadata: " + field)
            names.add(name)
            if not (package.get("TestGoFiles") or package.get("XTestGoFiles")):
                no_tests.add(name)
            packages.append(package)
            remaining = remaining[end:].lstrip()
    except (ValueError, TypeError) as exc:
        errors.append("malformed package inventory: " + str(exc))
    if check_layout:
        from library_layout import validate
        errors.extend("library layout: " + error for error in validate(root, packages))
    if result.returncode or not names:
        errors.append(f"package inventory failed ({result.returncode}): {result.stderr.strip()}")
    return names, no_tests, errors


def repository_of(root: Path, name: str) -> Path:
    """The repository root is as many levels up as the module is nested."""
    repository = root
    for _ in Path(MODULES[name]).parts:
        repository = repository.parent
    return repository


def test_module(root: Path, name: str, outcomes: dict[str, int] | None = None) -> int:
    """Standalone vet then fresh accounted tests; outcomes, when given, receives each part's failures."""
    vet = run(["go", "vet", "./..."], root)
    failures = report(f"unit.{name}.vet", [vet.stdout + vet.stderr] if vet.returncode else [])
    if outcomes is not None:
        outcomes["vet"] = failures
    packages, no_tests, errors = package_inventory(root, check_layout=name == "runtime")
    if errors:
        return failures + _outcome(outcomes, "test", report(f"unit.{name}", errors))
    try:
        repository = repository_of(root, name)
        required = required_inventory(repository, name)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return failures + _outcome(outcomes, "test", report(f"unit.{name}", [f"required test inventory: {exc}"]))
    bound = TEST_TIMEOUTS[name]
    result = run(["go", "test", "-vet=off", "-count=1", "-json", f"-timeout={bound - TIMEOUT_GRACE}s", "./..."], root,
                 timeout=bound, env_updates={"GO_MCP_LINTER": linter_executable(repository),
                              "GO_MCP_REVIVE": revive_executable(repository)})
    errors, passed = account_tests(result.stdout, packages, no_tests, required)
    errors.extend(failed_test_diagnostics(result.stdout))
    if result.returncode:
        logs = getattr(result, "log_directory", "unavailable")
        errors.append(f"go test exit {result.returncode}; complete logs: {logs}: {(result.stdout + result.stderr)[-2000:]}")
    if not errors and getattr(result, "log_directory", None):
        print("test-logs " + json.dumps({"module": name, "directory": result.log_directory}), flush=True)
    return failures + _outcome(outcomes, "test", report(f"unit.{name}", errors, f"{passed} tests passed; {len(packages)} packages accounted"))


def single_cpu_consumer(root: Path) -> int:
    """The single-cpu leaf: the runtime module's public consumer test, accounted, with GOMAXPROCS=1 (0028 K25)."""
    listed = run(["go", "list", SINGLE_CPU_PACKAGE], root)
    package = listed.stdout.strip()
    if listed.returncode or not package or "\n" in package:
        return report("single-cpu", [f"package {SINGLE_CPU_PACKAGE} unavailable: {(listed.stdout + listed.stderr).strip()}"])
    result = run(["go", "test", "-vet=off", "-count=1", "-json", f"-timeout={SINGLE_CPU_TIMEOUT - TIMEOUT_GRACE}s",
                  "-run", f"^{SINGLE_CPU_TEST}$", SINGLE_CPU_PACKAGE], root,
                 timeout=SINGLE_CPU_TIMEOUT, env_updates={"GOMAXPROCS": "1"})
    errors, _ = account_tests(result.stdout, {package}, set(), {(package, SINGLE_CPU_TEST)})
    errors.extend(failed_test_diagnostics(result.stdout))
    if result.returncode:
        logs = getattr(result, "log_directory", "unavailable")
        errors.append(f"go test exit {result.returncode}; complete logs: {logs}: {(result.stdout + result.stderr)[-2000:]}")
    return report("single-cpu", errors, f"{SINGLE_CPU_TEST} passed with GOMAXPROCS=1")


def _outcome(outcomes: dict[str, int] | None, part: str, failures: int) -> int:
    if outcomes is not None:
        outcomes[part] = failures
    return failures


def race_module(root: Path, name: str, pins: dict) -> int:
    """The canonical race leaf: preferred Go, qualified C tools, fresh accounted -race tests.

    CGO is enabled only inside the `go test -race` child (0002 LC12). Every
    probe here, and every command after it, keeps the ordinary CGO-free environment.
    """
    version = run(["go", "version"], root)
    fields = version.stdout.split()
    if version.returncode or fields[2:3] != [pins["go"]["toolchain"]]:
        return report(f"race.{name}", [f"race lane requires {pins['go']['toolchain']}; got {version.stdout.strip()!r}"])
    compiler = run(["go", "env", "CC"], root)
    cc = compiler.stdout.strip()
    probe = run([cc, "--version"], root) if cc and not compiler.returncode else None
    if probe is None or probe.returncode:
        detail = (probe.stdout + probe.stderr) if probe is not None else compiler.stderr
        return report(f"race.{name}", [f"race lane requires a qualified C toolchain ({cc or 'unset'}): {detail.strip()}"])
    packages, no_tests, errors = package_inventory(root)
    if errors:
        return report(f"race.{name}", errors)
    try:
        repository = repository_of(root, name)
        required = required_inventory(repository, name)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return report(f"race.{name}", [f"required test inventory: {exc}"])
    bound = RACE_TIMEOUTS[name]
    result = run(["go", "test", "-race", "-vet=off", "-count=1", "-json", f"-timeout={bound - TIMEOUT_GRACE}s", "./..."], root, race=True,
                 timeout=bound, env_updates={"GO_MCP_LINTER": linter_executable(repository),
                              "GO_MCP_REVIVE": revive_executable(repository)})
    errors, passed = account_tests(result.stdout, packages, no_tests, required)
    errors.extend(failed_test_diagnostics(result.stdout))
    if result.returncode:
        logs = getattr(result, "log_directory", "unavailable")
        errors.append(f"go test -race exit {result.returncode}; complete logs: {logs}: {(result.stdout + result.stderr)[-2000:]}")
    return report(f"race.{name}", errors, f"{passed} tests passed under -race with CGO_ENABLED=1; {len(packages)} packages accounted")


def failed_test_diagnostics(stream: str) -> list[str]:
    """Return bounded failed-test details, independent of temporary log lifetime.

    Accounting owns stream validity. This only recovers diagnostic output and
    never turns a failed or malformed stream into a successful result.
    """
    details = {}
    failed = set()
    build_details = {}
    build_failed = set()
    for line in stream.splitlines():
        try:
            event = json.loads(line)
        except (json.JSONDecodeError, ValueError):
            continue
        if not isinstance(event, dict):
            continue
        action = event.get("Action")
        if action == "build-output" and isinstance(event.get("ImportPath"), str):
            imported = event["ImportPath"]
            if isinstance(event.get("Output"), str):
                build_details[imported] = (build_details.get(imported, "") + event["Output"])[-8192:]
            continue
        if action == "build-fail" and isinstance(event.get("ImportPath"), str):
            build_failed.add(event["ImportPath"])
            continue
        package, test = event.get("Package"), event.get("Test")
        if not isinstance(package, str) or not isinstance(test, str):
            continue
        key = (package, test)
        if event.get("Action") == "fail":
            failed.add(key)
        if event.get("Action") == "output" and isinstance(event.get("Output"), str):
            details[key] = (details.get(key, "") + event["Output"])[-8192:]
    output = []
    budget = 65536
    for imported in sorted(build_failed):
        message = f"{imported} retained compiler failure detail:\n{build_details.get(imported, 'build output missing')}"
        if not budget:
            break
        output.append(message[:budget])
        budget -= len(output[-1])
    for key in sorted(failed):
        message = f"{key[0]}/{key[1]} retained failure detail:\n{details.get(key, '')}"
        if not budget:
            break
        output.append(message[:budget])
        budget -= len(output[-1])
    return output


def required_inventory(repository: Path, name: str) -> set[tuple[str, str]]:
    """Reviewed expectations are independent of observed test results.

    An entry is required on every OS unless its "platforms" list names the ones (PLATFORMS) that build it.
    """
    document = json.loads((repository / "tools/test-inventory.json").read_text())
    if document.get("version") != 1:
        raise ValueError("unsupported test inventory")
    rows = document["modules"][name]
    listed = {(row["package"], row["test"]) for row in rows}
    if not listed or len(listed) != len(rows):
        raise ValueError("empty or duplicate expected tests")
    system = platform.system().lower()
    required = set()
    for row in rows:
        key = (row["package"], row["test"])
        if "platforms" not in row:
            required.add(key)
            continue
        names = row["platforms"]
        if not (isinstance(names, list) and names
                and all(isinstance(value, str) and value in PLATFORMS for value in names)):
            raise ValueError(f"malformed platforms for {row['test']}: {names!r}")
        if system in names:
            required.add(key)
    return required


def linter_executable(root: Path) -> str:
    """One tool-selection policy for analyzer runs and generated-candidate tests."""
    prepared = linter_path(root)
    return os.environ.get("GO_MCP_LINTER") or (str(prepared) if prepared.is_file() else shutil.which("golangci-lint")) or "golangci-lint"


def linter(root: Path, pins: dict) -> tuple[str, list[str]]:
    executable = linter_executable(root)
    result = run([executable, "--version"], root)
    pin = pins["lint"]["golangci-lint"]
    version = re.search(r"version (\S+) built with go(\S+)", result.stdout)
    errors = []
    if result.returncode or not version or version.groups() != (pin["version"], pin["built-with-go"]):
        errors.append(f"required golangci-lint {pin['version']} built with go{pin['built-with-go']}; {result.stdout}{result.stderr}")
    return executable, errors


def linter_path(root: Path) -> Path:
    suffix = ".exe" if os.name == "nt" else ""
    return root / ".cache/tools" / (platform.system() + "-" + platform.machine()) / ("golangci-lint" + suffix)


def revive_path(root: Path) -> Path:
    suffix = ".exe" if os.name == "nt" else ""
    return linter_path(root).parent / ("revive" + suffix)


def revive_executable(root: Path) -> str:
    prepared = revive_path(root)
    return os.environ.get("GO_MCP_REVIVE") or (str(prepared) if prepared.is_file() else shutil.which("revive")) or "revive"


def documentation_pin(root: Path) -> dict:
    document = json.loads((root / "tools/documentation-lint.json").read_text())
    if document["version"] != 1:
        raise ValueError("unsupported documentation lint pin")
    return document["revive"]


def revive(root: Path, pins: dict, executable: str | None = None) -> tuple[str, list[str]]:
    executable = executable or revive_executable(root)
    try:
        pin = documentation_pin(root)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return executable, [f"documentation lint pin unavailable: {exc}"]
    result = run(["go", "version", "-m", executable], root)
    lines = [line.split() for line in result.stdout.splitlines()]
    builder = pins["go"]["toolchain"]
    compiler = bool(lines and lines[0][-1:] == [builder])
    module = any(row[:3] == ["mod", pin["module"], pin["version"]] for row in lines)
    errors = [] if not result.returncode and compiler and module else [
        f"required Revive {pin['version']} built with {builder}; {result.stdout}{result.stderr}"]
    return executable, errors


def lint_module(root: Path, module: Path, name: str, executable: str, documentation: str | None = None) -> int:
    result = run([executable, "run", "--config", str(root / ".golangci.yml")], module)
    errors = [f"exit {result.returncode}: {result.stdout}{result.stderr}"] if result.returncode else []
    failures = report(f"lint.{name}", errors, "0 issues")
    result = run([documentation or revive_executable(root), "-config", str(root / ".revive.toml"),
                  "-formatter", "friendly", "-set_exit_status", "./..."], module)
    errors = [f"exit {result.returncode}: {result.stdout}{result.stderr}"] if result.returncode else []
    return failures + report(f"lint.{name}.documentation", errors, "0 issues; generated files included")


def go_files(module: Path) -> list[Path]:
    """Include generated, untracked and platform files; stop at nested modules."""
    files = []
    for directory, children, names in os.walk(module):
        base = Path(directory)
        children[:] = sorted(child for child in children
                             if not child.startswith(".") and child not in {"vendor", "node_modules"}
                             and not (base / child).is_symlink()
                             and not (base / child / "go.mod").exists())
        files.extend(base / name for name in sorted(names) if name.endswith(".go"))
    return files


def precheck(root: Path, selection: str, pins: dict,
             checks: frozenset[str] = frozenset({"fmt", "vet", "test", "lint"})) -> int:
    if not checks or checks - {"fmt", "vet", "test", "lint"}:
        raise ValueError("unknown or empty module check selection")
    executable, errors = linter(root, pins) if "lint" in checks else ("", [])
    documentation, doc_errors = revive(root, pins) if "lint" in checks else ("", [])
    errors += doc_errors
    failures = report("pre-add.linter", errors) if "lint" in checks else 0
    for name, relative in selected_modules(selection):
        module = root / relative
        if not (module / "go.mod").is_file():
            failures += report(f"pre-add.{name}", [f"missing module at {relative}"])
            continue
        files = go_files(module) if "fmt" in checks else []
        if "fmt" in checks and not files:
            failures += report(f"pre-add.{name}.gofmt", ["empty source inventory"])
        # Bounded argument lengths also work on native Windows.
        for offset in range(0, len(files), 50):
            result = run(["gofmt", "-l", *map(str, files[offset:offset + 50])], module)
            problems = []
            if result.returncode:
                problems.append(f"gofmt exit {result.returncode}: {result.stderr}")
            if result.stdout.strip():
                problems.append(f"gofmt would rewrite: {result.stdout.strip()}")
            failures += report(f"pre-add.{name}.gofmt", problems)
        if "test" in checks:
            # Test accounting owns the one standalone vet invocation as well.
            failures += test_module(module, name)
        elif "vet" in checks:
            result = run(["go", "vet", "./..."], module)
            failures += report(f"unit.{name}.vet", [result.stdout + result.stderr] if result.returncode else [])
        if "lint" not in checks:
            continue
        if not errors:
            failures += lint_module(root, module, name, executable, documentation)
        else:
            failures += report(f"lint.{name}", ["pinned linter unavailable"])
    return failures
