"""R1 failure controls: scratch inputs and controlled subprocess results only."""

from __future__ import annotations

import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import acceptance_inventory as inventory
import gate
import gate_common as common
import library_layout
import prepare

ROOT = Path(__file__).resolve().parent.parent
PINS = json.loads((ROOT / "tools/versions.json").read_text())


def stream(*events: tuple[str, str | None], package: str = "fixture/p") -> str:
    return "\n".join(json.dumps(dict(Action=action, Package=package, **({"Test": test} if test else {})))
                     for action, test in events)


GOOD = stream(("start", None), ("run", "TestCase"), ("pass", "TestCase"), ("pass", None))


class TestRepairA02GateAccounting(unittest.TestCase):
    def test_go_build_failure_diagnostics(self):
        package = "example.invalid/buildfailure"
        required = {(package, "TestCase")}
        with tempfile.TemporaryDirectory(prefix="mcp-build-diagnostics-") as temporary:
            root = Path(temporary)
            (root / "go.mod").write_text("module " + package + "\n\ngo 1.27.0\n")
            source = root / "build_test.go"
            source.write_text('package buildfailure\nimport "testing"\nfunc TestCase(t *testing.T) { if false { t.Fatal("control") } }\n')
            command = ["go", "test", "-vet=off", "-count=1", "-json", "."]
            valid = common.run(command, root)
            self.assertEqual(valid.returncode, 0, valid.stdout + valid.stderr)
            self.assertEqual(common.account_tests(valid.stdout, {package}, required_tests=required), ([], 1))
            before = source.read_text()
            self.assertEqual(before.count("if false"), 1)
            changed = before.replace("if false", "if missingBuildSymbol", 1)
            source.write_text(changed)
            self.assertEqual(source.read_text(), changed)
            broken = common.run(command, root)
            self.assertEqual(broken.returncode, 1, broken.stdout + broken.stderr)
            errors, _ = common.account_tests(broken.stdout, {package}, required_tests=required)
            self.assertTrue(any("build failed" in error for error in errors), "FAIL LO10.compiler-failure-blessed")
            self.assertIn("undefined: missingBuildSymbol", "\n".join(common.failed_test_diagnostics(broken.stdout)),
                          "FAIL LO10.build-diagnostics-lost")
            print("CONTROL compiler: raw exit 1; FAIL undefined: missingBuildSymbol retained")

    def test_build_events_strict_accounting(self):
        notice = dict(Action="build-output", ImportPath="fixture/dependency", Output="compiler notice\n")
        body = json.dumps(notice) + "\n" + GOOD
        self.assertEqual(common.account_tests(body, {"fixture/p"}), ([], 1))
        for case, event in {
            "missing-identity": {"Action": "build-fail"},
            "bad-output": {"Action": "build-output", "ImportPath": "fixture/dependency", "Output": 3},
            "failed-dependency": {"Action": "build-fail", "ImportPath": "fixture/dependency"},
        }.items():
            with self.subTest(case=case):
                errors, _ = common.account_tests(json.dumps(event) + "\n" + GOOD, {"fixture/p"})
                self.assertTrue(errors, "FAIL LO10.invalid-build-event-blessed: " + case)
                print("CONTROL build-event." + case + ": FAIL " + errors[0])
        broken = [dict(Action="build-output", ImportPath="fixture/dependency", Output="x" * 100000),
                  dict(Action="build-fail", ImportPath="fixture/dependency")]
        self.assertLessEqual(len("".join(common.failed_test_diagnostics("\n".join(map(json.dumps, broken))))), 65536)

    def test_native_producer_retains_every_byte(self):
        with tempfile.TemporaryDirectory(prefix="mcp-retention-test-") as temporary:
            directory = Path(temporary)
            (directory / "go.mod").write_text("module example.invalid/retention\n\ngo 1.27.0\n")
            (directory / "producer.go").write_bytes((ROOT / "scripts/testdata/event_producer.go.txt").read_bytes())
            binary = directory / ("producer.exe" if os.name == "nt" else "producer")
            build = common.run(["go", "build", "-o", str(binary), "producer.go"], directory)
            self.assertEqual(build.returncode, 0, build.stderr[-1000:])
            def assert_records(body):
                self.assertEqual(len(body), 6946816, "FAIL producer records were lost")
                self.assertEqual(hashlib.sha256(body).hexdigest(),
                                 "844f072291ad2fa1bc9f05a1d44c183a66ead10d76ea1e791e943c787ae67f44",
                                 "FAIL producer records were changed")
            for iteration in range(3):
                with self.subTest(iteration=iteration):
                    result = common.run([str(binary), "65536"], directory)
                    self.assertEqual(result.returncode, 0, result.stderr[-1000:])
                    assert_records(result.stdout.encode())
                    if not result.stderr:
                        shutil.rmtree(result.log_directory)
            original = (directory / "producer.go").read_text()
            for name, anchor, replacement, diagnostic in (
                ("missing-record", "sequence := 0", "sequence := 1", "FAIL producer records were lost"),
                ("changed-record", 'Repeat("x", 96)', 'Repeat("y", 96)', "FAIL producer records were changed"),
            ):
                with self.subTest(control=name):
                    self.assertEqual(original.count(anchor), 1)
                    (directory / "producer.go").write_text(original.replace(anchor, replacement, 1))
                    build = common.run(["go", "build", "-o", str(binary), "producer.go"], directory)
                    self.assertEqual(build.returncode, 0, build.stderr[-1000:])
                    result = common.run([str(binary), "65536"], directory)
                    self.assertEqual(result.returncode, 0, result.stderr[-1000:])
                    with self.assertRaisesRegex(AssertionError, diagnostic):
                        assert_records(result.stdout.encode())
                    print("CONTROL retention." + name + ": " + diagnostic)
                    if not result.stderr:
                        shutil.rmtree(result.log_directory)

    def test_failed_test_diagnostics_survive_later_output(self):
        failure = "fixture owned validation failed"
        events = [dict(Action="output", Package="fixture/p", Test="TestBroken", Output=failure),
                  dict(Action="fail", Package="fixture/p", Test="TestBroken"),
                  dict(Action="output", Package="fixture/p", Test="TestOther", Output="later" * 3000)]
        body = "\n".join(map(json.dumps, events))
        details = common.failed_test_diagnostics(body)
        self.assertIn(failure, "".join(details))
        self.assertNotIn("later", "".join(details))
        huge = body.replace(failure, "x" * 100000)
        self.assertLessEqual(len("".join(common.failed_test_diagnostics(huge))), 65536)
        self.assertEqual(common.failed_test_diagnostics("{}\n[]\ninvalid"), [])

    def test_complete_and_parallel(self):
        self.assertEqual(common.account_tests(GOOD, {"fixture/p"}), ([], 1))
        parallel = stream(("start", None), ("run", "TestCase"), ("pause", "TestCase"),
                          ("cont", "TestCase"), ("pass", "TestCase"), ("pass", None))
        self.assertEqual(common.account_tests(parallel, {"fixture/p"}), ([], 1))

    def test_broken_streams(self):
        cases = {
            "empty": "", "malformed": GOOD + "\n{", "nonobject": GOOD + "\n[]",
            "missing-package": GOOD.replace('"fixture/p"', '"other"'),
            "all-skipped": GOOD.replace('"pass", "Package": "fixture/p", "Test"', '"skip", "Package": "fixture/p", "Test"'),
            "unfinished": stream(("start", None), ("run", "TestCase"), ("pass", None)),
            "failed": GOOD.replace('"pass"', '"fail"', 1),
            "duplicate": GOOD + "\n" + stream(("pass", "TestCase")),
            "no-run": stream(("start", None), ("pass", "TestCase"), ("pass", None)),
            "no-package-end": stream(("start", None), ("run", "TestCase"), ("pass", "TestCase")),
            "unknown-action": GOOD + "\n" + stream(("mystery", None)),
        }
        for name, body in cases.items():
            with self.subTest(case=name):
                errors, _ = common.account_tests(body, {"fixture/p"})
                self.assertTrue(errors, name)
                print(f"CONTROL {name}: FAIL {errors[0]}")

    def test_missing_second_package(self):
        errors, _ = common.account_tests(GOOD, {"fixture/p", "fixture/missing"})
        self.assertTrue(any("fixture/missing" in error for error in errors))

    def test_required_case_and_literal_cache_output(self):
        literal = GOOD.replace('"Action": "pass", "Package": "fixture/p"}',
                               '"Action":"output","Package":"fixture/p","Output":"(cached) is test data"}\n'
                               '{"Action":"pass","Package":"fixture/p"}')
        self.assertEqual(common.account_tests(literal, {"fixture/p"}), ([], 1))
        errors, _ = common.account_tests(GOOD, {"fixture/p"}, required_tests={("fixture/p", "TestRequired")})
        self.assertTrue(any("missing required passing test" in error for error in errors))
        print("CONTROL missing-required-case: FAIL missing required passing test")

    def test_required_case_platforms(self):
        """0036 X8: an entry with platforms is required only on those OSes; a malformed value is refused."""
        anywhere = {"package": "fixture/p", "test": "TestAnywhere"}
        unix = {"package": "fixture/p", "test": "TestUnix", "platforms": ["darwin", "linux"]}
        everywhere = {("fixture/p", "TestAnywhere")}
        with tempfile.TemporaryDirectory(prefix="mcp-test-inventory-platforms-") as temporary:
            root = Path(temporary)
            (root / "tools").mkdir()

            def required(rows, system):
                (root / "tools/test-inventory.json").write_text(
                    json.dumps({"version": 1, "modules": {"runtime": rows}}))
                with patch.object(common.platform, "system", return_value=system):
                    return common.required_inventory(root, "runtime")

            both = everywhere | {("fixture/p", "TestUnix")}
            for system, want in (("Windows", everywhere), ("Linux", both), ("Darwin", both)):
                with self.subTest(system=system):
                    self.assertEqual(required([anywhere, unix], system), want,
                                     f"FAIL X8 required cases on {system}")
            for case, value in (("unknown-name", ["linux", "macos"]), ("empty", []), ("not-a-list", "linux"),
                                ("not-a-string", [1]), ("null", None)):
                with self.subTest(case=case), self.assertRaisesRegex(
                        ValueError, "platforms", msg=f"FAIL X8 {case} platforms accepted"):
                    required([anywhere, dict(unix, platforms=value)], "Linux")

    def test_timeout_retains_partial_output(self):
        result = common.run([sys.executable, "-u", "-c", "import time; print('partial'); time.sleep(30)"], ROOT, timeout=0.2)
        self.assertEqual(result.returncode, 124)
        self.assertIn("partial", result.stdout)
        self.assertIn("timed out", result.stderr)

    def test_package_without_tests_is_explicit(self):
        extra = stream(("start", None), ("skip", None), package="fixture/data")
        self.assertEqual(common.account_tests(GOOD + "\n" + extra, {"fixture/p", "fixture/data"}, {"fixture/data"}), ([], 1))
        self.assertTrue(common.account_tests(GOOD + "\n" + extra, {"fixture/p", "fixture/data"})[0])
        self.assertTrue(common.account_tests(extra, {"fixture/data"}, {"fixture/data"})[0])

    def test_fresh_command_exit_and_environment(self):
        calls, bounds = [], {}
        def execute(args, cwd, **kwargs):
            calls.append(args)
            bounds[tuple(args)] = kwargs.get("timeout")
            metadata = json.dumps({"ImportPath": "fixture/p", "TestGoFiles": ["case_test.go"]})
            return subprocess.CompletedProcess(args, 0, metadata if args[1] == "list" else ("" if args[1] == "vet" else GOOD), "")
        with patch.object(common, "run", side_effect=execute), patch.object(common, "required_inventory", return_value={("fixture/p", "TestCase")}), patch.object(library_layout, "validate", return_value=[]) as layout, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(common.test_module(ROOT, "runtime"), 0)
        layout.assert_called_once()
        self.assertEqual(calls.count(["go", "list", "-json", "./..."]), 1)
        # The declared module bound is the process-tree kill; each test binary's
        # -timeout panics TIMEOUT_GRACE earlier so a hang dumps goroutines first.
        bound = common.TEST_TIMEOUTS["runtime"]
        unit = ["go", "test", "-vet=off", "-count=1", "-json", f"-timeout={bound - common.TIMEOUT_GRACE}s", "./..."]
        self.assertIn(unit, calls)
        self.assertEqual(bounds[tuple(unit)], bound, "FAIL module bound not applied to the run")
        self.assertEqual(calls.count(["go", "vet", "./..."]), 1)
        with patch.dict(os.environ, {"CGO_ENABLED": "1", "GOFLAGS": "-race", "GOWORK": "other", "GOOS": "foreign", "GOARCH": "wrong", "GOEXPERIMENT": "nojsonv2"}):
            env = common.environment()
            self.assertEqual((env["CGO_ENABLED"], env["GOFLAGS"], env["GOWORK"]), ("0", "-mod=readonly", "off"))
            self.assertFalse({"GOOS", "GOARCH", "GOEXPERIMENT"} & env.keys())
        with patch.object(common, "run", return_value=subprocess.CompletedProcess([], 9, "", "broken")), contextlib.redirect_stdout(io.StringIO()):
            self.assertGreater(common.test_module(ROOT, "runtime"), 0)

    def test_strict_arguments_and_module_selection(self):
        for args in (["unit", "--module", "wrong"], ["api", "--module", "runtime"], ["unit", "--allow-network"], ["unit", "--unknown"]):
            with self.subTest(args=args), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as error:
                gate.main(args)
            self.assertEqual(error.exception.code, 2)
        with patch.object(gate, "test_module", return_value=0) as tests, patch.object(gate, "linter", return_value=("lint", [])), patch.object(gate, "revive", return_value=("docs", [])), patch.object(gate, "lint_module", return_value=0), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(gate.main(["unit", "--module", "generator"]), 0)
            self.assertEqual(tests.call_args.args[1], "generator")
            self.assertEqual(tests.call_count, 1)

    def test_incomplete_modes_remain_nonzero(self):
        for mode in ("api", "generate-check", "wire", "qualification"):
            with self.subTest(mode=mode), contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertEqual(gate.main([mode]), 1)
                self.assertIn("incomplete", output.getvalue())


class TestRepairA03LintAndPreAdd(unittest.TestCase):
    def test_prepared_tool_selection_reaches_child_without_policy_override(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            executable = common.linter_path(root)
            executable.parent.mkdir(parents=True)
            executable.write_text("fixture tool selection")
            with patch.dict(os.environ, {}, clear=True):
                self.assertEqual(common.linter_executable(root), str(executable))
            selected = "reviewed-fixture-tool"
            result = common.run([sys.executable, "-c", "import os; print(os.environ['GO_MCP_LINTER'])"], ROOT,
                                env_updates={"GO_MCP_LINTER": selected})
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout.strip(), selected)
            with self.assertRaisesRegex(ValueError, "limited to prepared tool selection"):
                common.run([sys.executable, "-c", "raise AssertionError('must not run')"], ROOT,
                           env_updates={"CGO_ENABLED": "1"})

    def test_gofmt_is_readonly_and_nested_modules_are_separate(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            source = root / "bad.go"
            source.write_text("package fixture\nfunc X(){ }\n")
            (root / "go.mod").write_text("module fixture\n")
            nested = root / "cmd/other"
            nested.mkdir(parents=True)
            (nested / "go.mod").write_text("module other\n")
            (nested / "other.go").write_text("package other\n")
            before = (source.read_bytes(), source.stat().st_mtime_ns)
            self.assertEqual(common.go_files(root), [source])
            result = common.run(["gofmt", "-l", str(source)], root)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("bad.go", result.stdout)
            self.assertEqual(before, (source.read_bytes(), source.stat().st_mtime_ns))

    def test_failed_empty_formatter_and_missing_linter_do_not_stop_checks(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "go.mod").write_text("module fixture\n")
            (root / "source.go").write_text("package fixture\n")
            with patch.object(common, "linter", return_value=("missing", ["missing tool"])), patch.object(common, "run", return_value=subprocess.CompletedProcess([], 1, "", "")) as commands, patch.object(common, "test_module", return_value=1) as tests, contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertGreaterEqual(common.precheck(root, "runtime", PINS), 4)
                self.assertTrue(tests.called)
                self.assertIn("gofmt exit 1", output.getvalue())
                self.assertFalse(any(call.args[0][1:2] == ["vet"] for call in commands.call_args_list))

    def test_wrong_linter_version_rejected(self):
        with patch.object(common, "run", return_value=subprocess.CompletedProcess([], 0, "version 2.15.00 built with go1.27.5", "")):
            self.assertTrue(common.linter(ROOT, PINS)[1])


class TestRepairA01Evidence(unittest.TestCase):
    def test_complete_inventory_and_missing_owner_plant(self):
        expected = inventory.build_inventory(ROOT, PINS)
        self.assertEqual(len(expected["definitions"]), 155)
        # 6 D + 25 G + 8 CI + 16 LC (0002 MADR local CI/CD contract) obligations.
        self.assertEqual(len(expected["obligations"]), 55)
        self.assertEqual(len(expected["scenarios"]), 89)
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "tools").mkdir()
            altered = json.loads(json.dumps(expected))
            altered["definitions"].pop()
            (root / inventory.INVENTORY).write_text(json.dumps(altered))
            with patch.object(inventory, "build_inventory", return_value=expected), contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertGreater(inventory.check_inventory(root, PINS), 0)
                self.assertIn("missing, altered or stale", output.getvalue())

    def test_test_inventory_module_keys_match_gated_modules(self):
        """0016 FR63: the inventory leaf reads tools/test-inventory.json and refuses a stray or missing module key."""
        expected = {"obligations": [], "definitions": [], "methods": [], "scenarios": []}
        row = [{"package": "example.invalid/p", "test": "TestCase"}]
        gated = {"runtime", "generator"}
        cases = (("gated", gated, ""), ("leftover-fleet", gated | {"fleet"}, "'fleet'"),
                 ("invented", gated | {"invented"}, "'invented'"), ("missing", {"runtime"}, "'generator'"))
        for case, keys, want in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory(prefix="mcp-test-inventory-keys-") as temporary:
                root = Path(temporary)
                (root / "tools").mkdir()
                (root / inventory.INVENTORY).write_text(json.dumps(expected))
                (root / "tools/test-inventory.json").write_text(json.dumps(
                    {"version": 1, "modules": {key: row for key in sorted(keys)}}))
                with patch.object(inventory, "build_inventory", return_value=expected), \
                        patch.object(inventory, "owner_errors", return_value=[]), \
                        patch.object(common, "MODULES", {"runtime": ".", "generator": "cmd/mcpgen"}), \
                        contextlib.redirect_stdout(io.StringIO()) as output:
                    failures = inventory.check_inventory(root, PINS)
                if want:
                    self.assertGreater(failures, 0, f"FAIL {case}: inventory gate passed a test inventory with keys {sorted(keys)}")
                    self.assertIn("FAIL inventory:", output.getvalue())
                    self.assertIn(want, output.getvalue(), f"FAIL {case}: the stray or missing key is not named")
                    print(f"CONTROL test-inventory-{case}: {output.getvalue().strip()}")
                else:
                    self.assertEqual(failures, 0, output.getvalue())

    def test_frozen_requirement_tamper(self):
        with patch.object(inventory, "digest", return_value="wrong"), self.assertRaisesRegex(ValueError, "identity mismatch"):
            inventory.build_inventory(ROOT, PINS)


class TestRepairA04Preparation(unittest.TestCase):
    def test_module_preparation_isolated_and_network_is_explicit(self):
        metadata = "\n".join(json.dumps({"Path": name, "Version": pin["version"]})
                             for name, pin in PINS["runtime-dependencies"].items())
        for network in (False, True):
            calls = []
            def execute(args, cwd, **kwargs):
                self.assertNotEqual(cwd.resolve(), ROOT)
                calls.append((args, kwargs.get("network", False)))
                return subprocess.CompletedProcess(args, 0, metadata if args[1] == "list" else "", "")
            with self.subTest(network=network), patch.object(prepare, "run", side_effect=execute):
                self.assertEqual(prepare.prepare_module(ROOT, ".", PINS, "runtime", network), [])
                self.assertIn((["go", "list", "-m", "-json", "all"], network), calls)
                self.assertEqual(any(args == ["go", "mod", "download"] for args, _ in calls), network)

    def test_module_metadata_mutation_cannot_change_live_lock(self):
        before = (ROOT / "go.sum").read_bytes()
        metadata = "\n".join(json.dumps({"Path": name, "Version": pin["version"]})
                             for name, pin in PINS["runtime-dependencies"].items())
        def execute(args, cwd, **kwargs):
            if args[1:] == ["mod", "download"]:
                (cwd / "go.sum").write_text("deliberately changed scratch lock\n")
            return subprocess.CompletedProcess(args, 0, metadata if args[1] == "list" else "", "")
        with patch.object(prepare, "run", side_effect=execute):
            errors = prepare.prepare_module(ROOT, ".", PINS, "runtime", True)
            self.assertTrue(any("isolated module metadata changed" in error for error in errors))
            print("CONTROL module-mutation: FAIL isolated module metadata changed")
        self.assertEqual((ROOT / "go.sum").read_bytes(), before)

    def prepared_fixture(self, root):
        (root / "requirements").mkdir(parents=True)
        (root / "requirements/spec.yaml").write_text("server:\n  - valid\n")
        (root / "package-lock.json").write_text("{}\n")
        (root / "package.json").write_text(json.dumps({"version": "1", "bin": {"conformance": "dist/index.js"}}))
        (root / "dist").mkdir()
        (root / "dist/index.js").write_text("export {};\n")
        (root / "node_modules").mkdir()
        (root / "node_modules/runtime.js").write_text("export {};\n")
        pin = {"commit": "a" * 40, "package-version": "1", "requirements-file": "requirements/spec.yaml",
               "requirements-sha256": prepare.digest(root / "requirements/spec.yaml"),
               "lockfile-sha256": prepare.digest(root / "package-lock.json")}
        receipt = {"pin": pin, "tools": {"node": "1"}, "runner-sha256": prepare.tree_digest(root / "dist"),
                   "dependencies-sha256": prepare.tree_digest(root / "node_modules", allow_links=True)}
        (root / "prepared.json").write_text(json.dumps(receipt))
        return pin

    def test_missing_preparation_offline_never_runs_command(self):
        with tempfile.TemporaryDirectory() as temporary, patch.object(prepare, "checked") as command:
            with self.assertRaisesRegex(ValueError, "not prepared"):
                prepare.prepare_conformance(Path(temporary), {"commit": "a" * 40}, {}, False)
            command.assert_not_called()
            self.assertEqual(list(Path(temporary).iterdir()), [])

    def test_hash_tool_and_partial_receipt_controls(self):
        for case in ("runner", "dependencies", "lock", "requirements", "tools", "partial"):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                pin = self.prepared_fixture(root)
                prepare.verify_prepared(root, pin, {"node": "1"})
                targets = {"runner": "dist/index.js", "dependencies": "node_modules/runtime.js", "lock": "package-lock.json", "requirements": "requirements/spec.yaml", "partial": "prepared.json"}
                if case in targets:
                    (root / targets[case]).write_text("broken")
                tools = {"node": "2" if case == "tools" else "1"}
                with self.assertRaises((ValueError, KeyError)):
                    prepare.verify_prepared(root, pin, tools)

    def test_interrupted_acquisition_has_no_promotion(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            pin = {"commit": "a" * 40, "repository": "example.invalid/conformance"}
            with patch.object(prepare, "checked", side_effect=KeyboardInterrupt):
                with self.assertRaises(KeyboardInterrupt):
                    prepare.prepare_conformance(root, pin, {}, True)
            self.assertFalse((root / ".cache/prepared/conformance.lock").exists())
            self.assertFalse((root / ".cache/prepared" / ("conformance-" + pin["commit"])).exists())

    def test_missing_executable_is_named_result(self):
        result = common.run(["nonexistent-r1-control-executable"], ROOT)
        self.assertEqual(result.returncode, 127)


class TestFixturePrefetch(unittest.TestCase):
    """0016 Phase 7B: legacy-peer fixtures build offline, so setup prefetches their modules online."""

    def fixture_tree(self, root, *names, incomplete=(), untracked=()):
        """Fixtures in a scratch Git repository; names in `untracked` exist on disk but are never added."""
        subprocess.run(["git", "init", "-q", str(root)], check=True, capture_output=True)
        for name in (*names, *untracked):
            directory = root / name
            directory.mkdir(parents=True)
            for filename in ("go.mod.txt", "go.sum.txt", "main.go.txt"):
                if name in incomplete and filename == "go.sum.txt":
                    continue
                (directory / filename).write_text(f"{name}/{filename}\n")
        if names:
            subprocess.run(["git", "-C", str(root), "add", "--", *names], check=True, capture_output=True)

    def recorder(self, calls):
        def execute(args, cwd, **kwargs):
            calls.append((args, kwargs.get("network", False), sorted(path.name for path in cwd.iterdir()),
                          {path.name: path.read_text() for path in cwd.iterdir() if path.is_file()}))
            return subprocess.CompletedProcess(args, 0, "", "")
        return execute

    def test_discovery_finds_every_repository_fixture_by_rule(self):
        known = [Path("internal/contracttest/consumers/legacypeer"), Path("internal/contracttest/legacypeer")]
        self.assertEqual(prepare.fixture_modules(ROOT), known, "FAIL repository fixtures not discovered exactly")

    def test_discovery_ignores_untracked_and_ignored_copies(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            self.fixture_tree(root, "a/legacypeer", untracked=(".worktrees/x/a/legacypeer", "tmp/copy/legacypeer"))
            self.assertEqual(prepare.fixture_modules(root), [Path("a/legacypeer")],
                             "FAIL an untracked worktree or scratch copy was treated as a fixture")
            print("CONTROL fixture-untracked-copy: FAIL untracked copies excluded from discovery")

    def test_discovery_outside_git_is_a_named_error(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaises(ValueError):
                prepare.fixture_modules(Path(temporary))

    def test_each_fixture_is_downloaded_online_and_built_offline_from_its_own_files(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            self.fixture_tree(root, "a/legacypeer", "b/deep/legacyother")
            for network in (False, True):
                calls = []
                with self.subTest(network=network), patch.object(prepare, "run", side_effect=self.recorder(calls)):
                    self.assertEqual(prepare.prepare_fixtures(root, network), [])
                    downloads = [call for call in calls if call[0] == ["go", "mod", "download"]]
                    builds = [call for call in calls if call[0][:2] == ["go", "build"]]
                    self.assertEqual(len(downloads), 2 if network else 0)
                    self.assertEqual([call[1] for call in downloads], [True] * len(downloads))
                    self.assertEqual(len(builds), 2)
                    self.assertEqual([call[1] for call in builds], [False, False], "the build proves the cache offline")
                    for _, _, names, contents in builds:
                        self.assertTrue({"go.mod", "go.sum", "main.go"} <= set(names))
                        self.assertTrue(contents["go.sum"].endswith("/go.sum.txt\n"), contents["go.sum"])
                        self.assertTrue(contents["go.mod"].endswith("/go.mod.txt\n"), contents["go.mod"])

    def test_incomplete_or_failing_fixture_is_a_named_problem(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            self.fixture_tree(root, "ok/legacypeer", "new/legacypeer", incomplete={"new/legacypeer"})
            calls = []
            with patch.object(prepare, "run", side_effect=self.recorder(calls)):
                problems = prepare.prepare_fixtures(root, True)
            self.assertTrue(any("new/legacypeer" in problem and "go.sum.txt" in problem for problem in problems), problems)
            print("CONTROL fixture-incomplete: FAIL fixture without go.sum.txt named")
            failing = lambda args, cwd, **kwargs: subprocess.CompletedProcess(args, 1, "", "module lookup failed")
            with patch.object(prepare, "run", side_effect=failing):
                problems = prepare.prepare_fixtures(root, True)
            self.assertTrue(any("ok/legacypeer" in problem and "module lookup failed" in problem for problem in problems), problems)
            print("CONTROL fixture-download-failure: FAIL failed prefetch named")

    def test_prefetch_cannot_rewrite_the_checked_in_lock(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            self.fixture_tree(root, "one/legacypeer")
            def execute(args, cwd, **kwargs):
                if args == ["go", "mod", "download"]:
                    (cwd / "go.sum").write_text("deliberately changed scratch lock\n")
                return subprocess.CompletedProcess(args, 0, "", "")
            with patch.object(prepare, "run", side_effect=execute):
                problems = prepare.prepare_fixtures(root, True)
            self.assertTrue(any("metadata changed" in problem for problem in problems), problems)
            self.assertEqual((root / "one/legacypeer/go.sum.txt").read_text(), "one/legacypeer/go.sum.txt\n")


if __name__ == "__main__":
    unittest.main(verbosity=2)
