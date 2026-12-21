"""Make selectors, queue admission and real Make failure controls in scratch."""

import contextlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import gate_common
import make_tasks


HOME_VARIABLES = ("HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH")


def home_environment():
    """The home-directory variables of the real environment, each only when present.

    A cleared environment that reaches make_tasks.main must keep them: Path.home() cannot answer on
    Windows without USERPROFILE (or HOMEDRIVE and HOMEPATH), and on POSIX it needs HOME.
    """
    return {name: os.environ[name] for name in HOME_VARIABLES if name in os.environ}


class TestMakeFoundation(unittest.TestCase):
    def test_combined_goals_share_owners(self):
        goals = ["pre-add-check", "lint", "vet", "test", "docs-check", "check-records", "markdownlint", "generate-check", "build-check"]
        checks, leaves = make_tasks.selections(goals)
        self.assertEqual(checks, {"fmt", "vet", "test", "lint"})
        self.assertEqual(leaves, {"records", "markdown", "generated"})
        with patch.object(make_tasks, "precheck", return_value=0) as precheck, patch.object(make_tasks, "command", return_value=0) as commands:
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 0)
        precheck.assert_called_once()
        self.assertEqual([call.args[0] for call in commands.call_args_list], ["generated", "records", "markdown"])
        with self.assertRaisesRegex(ValueError, "unknown Make goal"):
            make_tasks.selections(["invented"])
        print("CONTROL unknown-goal: FAIL unknown Make goal")

    def test_failed_leaf_fails_batch_without_hiding_later_results(self):
        goals = ["lint", "check-records"]
        with patch.object(make_tasks, "precheck", return_value=1), patch.object(make_tasks, "command", return_value=0) as later:
            self.assertEqual(make_tasks.execute(goals, "all", *make_tasks.selections(goals)), 1)
        later.assert_called_once()
        print("CONTROL failed-leaf: FAIL make batch")

    def test_lint_selects_every_module_without_hidden_tests(self):
        pins = json.loads((make_tasks.ROOT / "tools/versions.json").read_text())
        with patch.object(gate_common, "linter", return_value=("pinned", [])), patch.object(gate_common, "revive", return_value=("docs", [])), patch.object(gate_common, "lint_module", return_value=0) as lint, patch.object(gate_common, "run") as commands, patch.object(gate_common, "test_module") as tests, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(gate_common.precheck(make_tasks.ROOT, "all", pins, frozenset({"lint"})), 0)
        self.assertEqual([call.args[2] for call in lint.call_args_list], ["runtime", "generator"])
        self.assertEqual([call.args[1] for call in lint.call_args_list],
                         [make_tasks.ROOT, make_tasks.ROOT / "cmd/mcpgen"])
        commands.assert_not_called()
        tests.assert_not_called()

    def test_help_never_resolves_tools_and_worker_requires_queue(self):
        with patch.object(make_tasks, "execute") as execute, patch.object(make_tasks, "print_help") as help_text:
            self.assertEqual(make_tasks.main([]), 0)
            help_text.assert_called_once()
            execute.assert_not_called()
        with patch.dict(os.environ, home_environment(), clear=True), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.main(["--worker", "test"]), 1)
        self.assertIn("queue ticket", output.getvalue())
        print("CONTROL unadmitted-worker: FAIL heavy worker requires queue ticket")

    def test_cleared_environment_keeps_home(self):
        original = {name: os.environ[name] for name in HOME_VARIABLES if name in os.environ}
        if not original:
            self.fail("FAIL this environment sets none of " + ", ".join(HOME_VARIABLES))
        cleared = home_environment()
        for name, value in original.items():
            with self.subTest(variable=name):
                if cleared.get(name) != value:
                    self.fail(f"FAIL cleared environment lost {name}")
        with patch.dict(os.environ, cleared, clear=True):
            self.assertEqual(set(os.environ), set(original), "FAIL cleared environment holds more than the home variables")
            self.assertIsInstance(Path.home(), Path)

    def test_heavy_goal_without_ticket_runs_on_session_host_queue(self):
        runner = Path.home() / ".agents/skills/available-dev-hosts/scripts/run-heavy"
        for goals in (["test"], ["generate-check"], ["setup-network"], ["gate-selftest"], ["lint-selftest"], ["pre-add-check"]):
            with self.subTest(goals=goals), patch.dict(os.environ, home_environment(), clear=True), patch.object(Path, "is_file", return_value=True), \
                    patch.object(make_tasks.subprocess, "run", return_value=subprocess.CompletedProcess([], 7)) as run, \
                    patch.object(make_tasks, "execute") as execute:
                self.assertEqual(make_tasks.main(["--module", "runtime", *goals]), 7)
            execute.assert_not_called()
            run.assert_called_once()
            self.assertEqual(run.call_args.args[0], [make_tasks.sys.executable, str(runner), "--label", "mcp-make", "--",
                                                     "python3", "-B", "scripts/make_tasks.py", "--worker",
                                                     "--module", "runtime", *goals])
            self.assertEqual(run.call_args.kwargs["cwd"], make_tasks.ROOT)
            self.assertNotIn("run-on-host", " ".join(run.call_args.args[0]))
            self.assertNotIn("--need", run.call_args.args[0])

    def test_coverage_check_is_a_heavy_leaf_outside_pre_add_check(self):
        self.assertEqual(make_tasks.selections(["coverage-check"]), (frozenset(), frozenset({"coverage"})))
        self.assertNotIn("coverage", make_tasks.selections(["pre-add-check"])[1])
        self.assertEqual(make_tasks.selections(["pre-add-check", "coverage-check"])[1], {"coverage"})
        runner = Path.home() / ".agents/skills/available-dev-hosts/scripts/run-heavy"
        with patch.dict(os.environ, home_environment(), clear=True), patch.object(Path, "is_file", return_value=True), \
                patch.object(make_tasks.subprocess, "run", return_value=subprocess.CompletedProcess([], 3)) as run, \
                patch.object(make_tasks, "execute") as execute:
            self.assertEqual(make_tasks.main(["--module", "runtime", "coverage-check"]), 3)
        execute.assert_not_called()
        self.assertEqual(run.call_args.args[0], [make_tasks.sys.executable, str(runner), "--label", "mcp-make", "--",
                                                 "python3", "-B", "scripts/make_tasks.py", "--worker",
                                                 "--module", "runtime", "coverage-check"])
        with patch.dict(os.environ, home_environment(), clear=True), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.main(["--worker", "coverage-check"]), 1)
        self.assertIn("queue ticket", output.getvalue())
        print("CONTROL unadmitted-coverage-worker: FAIL heavy worker requires queue ticket")

    def test_coverage_check_measures_each_module_cross_package_and_applies_the_floor(self):
        goals = ["coverage-check"]
        checks, leaves = make_tasks.selections(goals)
        completed = subprocess.CompletedProcess([], 0, "", "")
        with patch.object(make_tasks, "run", return_value=completed) as go, patch.object(make_tasks, "command", return_value=0) as report_command, \
                patch.object(make_tasks, "precheck") as precheck:
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 0)
        precheck.assert_not_called()
        self.assertEqual([call.args[1] for call in go.call_args_list],
                         [make_tasks.ROOT, make_tasks.ROOT / "cmd/mcpgen"])
        for call in go.call_args_list:
            args = call.args[0]
            self.assertEqual(args[:2], ["go", "test"])
            self.assertIn("-coverpkg=./...", args)
            self.assertIn("-count=1", args)
            self.assertEqual(args[-1], "./...")
            self.assertTrue(any(arg.startswith("-coverprofile=") for arg in args))
            self.assertEqual(set(call.kwargs["env_updates"]), {"GO_MCP_LINTER", "GO_MCP_REVIVE"})
        self.assertEqual([call.args[0] for call in report_command.call_args_list], ["coverage.runtime", "coverage.generator"])
        for call in report_command.call_args_list:
            args = call.args[1]
            self.assertEqual(args[:5], [make_tasks.sys.executable, "-B", "scripts/coverage_report.py", "--min", "80"])
            self.assertEqual(Path(args[5]).suffix, ".out")

    def test_coverage_check_carries_the_per_module_test_bound(self):
        """The coverage leaf runs the test leaf's tests, so it holds the same declared bound per module:
        the process kill at the bound and each binary's -timeout at the bound minus the grace."""
        goals = ["coverage-check"]
        checks, leaves = make_tasks.selections(goals)
        completed = subprocess.CompletedProcess([], 0, "", "")
        with patch.object(make_tasks, "run", return_value=completed) as go, patch.object(make_tasks, "command", return_value=0):
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 0)
        self.assertEqual(len(go.call_args_list), len(gate_common.TEST_TIMEOUTS))
        for call, name in zip(go.call_args_list, ("runtime", "generator")):
            bound = gate_common.TEST_TIMEOUTS[name]
            self.assertEqual(call.kwargs["timeout"], bound, f"FAIL coverage.{name} process kill is not the declared bound")
            self.assertIn(f"-timeout={bound - gate_common.TIMEOUT_GRACE}s", call.args[0],
                          f"FAIL coverage.{name} binary timeout is Go's default, not bound minus grace")
        print("CONTROL coverage-bound: FAIL coverage leaf without the per-module bound")

    def test_coverage_check_fails_when_a_module_is_below_the_floor_or_its_tests_fail(self):
        goals = ["coverage-check"]
        checks, leaves = make_tasks.selections(goals)
        completed = subprocess.CompletedProcess([], 0, "", "")
        with patch.object(make_tasks, "run", return_value=completed), \
                patch.object(make_tasks, "command", side_effect=[1, 0]) as report_command:
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 1)
        self.assertEqual(report_command.call_count, 2, "a failing module must not hide the other modules' floors")
        with patch.object(make_tasks, "run", return_value=completed), \
                patch.object(make_tasks, "command", side_effect=[0, 1]) as report_command:
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 1, "FAIL the last module below the floor passed")
        self.assertEqual(report_command.call_args.args[0], "coverage.generator")
        print("CONTROL coverage-last-module-floor: FAIL the last module below the floor fails the batch")
        broken = subprocess.CompletedProcess([], 2, "", "build failed")
        with patch.object(make_tasks, "run", return_value=broken), patch.object(make_tasks, "command", return_value=0) as report_command, \
                contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.execute(goals, "generator", checks, leaves), 1)
        report_command.assert_not_called()
        self.assertIn("go test exit 2", output.getvalue())
        print("CONTROL coverage-test-failure: FAIL go test exit 2")

    def test_coverage_failure_reports_the_whole_module_output(self):
        """A failing module's combined output reaches the report in full, so a CI failure
        names every failing case and not just the trailing 2000 bytes."""
        marker = "MARKER-AT-START-OF-FAILURE output"
        body = marker + "\n" + "\n".join(f"noise {index} padding to push the marker out of any tail window" for index in range(120)) + "\nfinally: 6 FAIL case(s)"
        self.assertGreater(len(body), 2000)
        completed = subprocess.CompletedProcess([], 1, body, "")
        with patch.object(make_tasks, "run", return_value=completed), \
                contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.coverage("generator"), 1)
        self.assertIn(marker, output.getvalue())
        self.assertIn("finally: 6 FAIL case(s)", output.getvalue())
        print("CONTROL coverage-failure-full-output: FAIL truncated module output reported")

    def test_heavy_goal_without_runner_fails_and_ticket_runs_locally(self):
        with patch.dict(os.environ, home_environment(), clear=True), patch.object(Path, "is_file", return_value=False), \
                patch.object(make_tasks.subprocess, "run") as run, contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.main(["test"]), 1)
        run.assert_not_called()
        self.assertIn("fleet runner unavailable", output.getvalue())
        with patch.dict(os.environ, {**home_environment(), "DEV_HOST_QUEUE_TICKET": "t"}, clear=True), patch.object(make_tasks.subprocess, "run") as run, \
                patch.object(make_tasks, "execute", return_value=0) as execute:
            self.assertEqual(make_tasks.main(["--worker", "--module", "runtime", "test"]), 0)
        run.assert_not_called()
        execute.assert_called_once()

    def test_documentation_tool_identity_controls(self):
        pins = json.loads((make_tasks.ROOT / "tools/versions.json").read_text())
        valid = "fixture: go1.27.5\n\tpath\tgithub.com/mgechev/revive\n\tmod\tgithub.com/mgechev/revive\tv1.17.1\th1:fixture\n"
        for name, output, code in (("valid", valid, 0),
                                   ("wrong-version", valid.replace("v1.17.1", "v1.0.0"), 0),
                                   ("wrong-builder", valid.replace("go1.27.5", "go1.26.0"), 0),
                                   ("missing-module", "fixture: go1.27.5\n", 0),
                                   ("failed-reader", valid, 1)):
            with self.subTest(case=name), patch.object(gate_common, "run", return_value=subprocess.CompletedProcess([], code, output, "")):
                errors = gate_common.revive(make_tasks.ROOT, pins, "fixture")[1]
                self.assertEqual(bool(errors), name != "valid")
                if errors:
                    print(f"CONTROL {name}: FAIL documentation analyzer identity")

    def test_actual_make_dispatch_and_failure(self):
        executable = shutil.which("make")
        self.assertIsNotNone(executable, "FAIL Make tool unavailable")
        with tempfile.TemporaryDirectory(prefix="mcp-make-control-") as directory:
            root = Path(directory)
            shutil.copy2(make_tasks.ROOT / "Makefile", root / "Makefile")
            (root / "scripts").mkdir()
            (root / "scripts/make_tasks.py").write_text(
                "import json,sys\nfrom pathlib import Path\n"
                "p=Path('probe.json')\ns=json.loads(p.read_text())\n"
                "s['calls'].append(sys.argv[1:])\np.write_text(json.dumps(s))\n"
                "raise SystemExit(s['exit'])\n")
            for goals in (("lint", "test"), ("pre-add-check",), ("pre-add-check", "lint", "test"), ("coverage-check",), ("conformance",)):
                for broken in (False, True):
                    with self.subTest(goals=goals, broken=broken):
                        (root / "probe.json").write_text(json.dumps({"exit": int(broken), "calls": []}))
                        result = subprocess.run([executable, *goals, "PYTHON=" + shutil.which("python3")], cwd=root, capture_output=True, text=True, check=False)
                        self.assertEqual(result.returncode != 0, broken, result.stdout + result.stderr)
                        calls = json.loads((root / "probe.json").read_text())["calls"]
                        self.assertEqual(calls, [["--module", "all", *goals]])
                        if broken:
                            print(f"CONTROL make-broken {' '.join(goals)}: FAIL propagated nonzero dispatcher result")

    def test_hook_discovery_rejects_shared_only_target(self):
        def assert_discoverable(path):
            self.assertTrue(any(line.startswith("pre-add-check:") for line in path.read_text().splitlines()),
                            "FAIL pre-add hook cannot discover literal target")

        source = (make_tasks.ROOT / "Makefile").read_text()
        with tempfile.TemporaryDirectory(prefix="mcp-hook-control-") as directory:
            path = Path(directory) / "Makefile"
            path.write_text(source)
            assert_discoverable(path)
            literal = "pre-add-check: _local-checks\n"
            self.assertEqual(source.count(literal), 1)
            broken = source.replace(literal, "", 1).replace("\nall help setup setup-network", "\npre-add-check all help setup setup-network", 1)
            path.write_text(broken)
            with self.assertRaisesRegex(AssertionError, "FAIL pre-add hook cannot discover literal target"):
                assert_discoverable(path)
            print("CONTROL shared-only-target: FAIL pre-add hook cannot discover literal target")


class TestConformanceLeaf(unittest.TestCase):
    """PLAN 0016 Phase 5: the official conformance run is a heavy make leaf."""

    def test_conformance_is_a_heavy_leaf_outside_pre_add_check(self):
        self.assertEqual(make_tasks.selections(["conformance"]), (frozenset(), frozenset({"conformance"})))
        self.assertIn("conformance", make_tasks.HEAVY_LEAVES)
        for goal in ("pre-add-check", "gate-selftest", "coverage-check", "test"):
            self.assertNotIn("conformance", make_tasks.selections([goal])[1], f"FAIL {goal} runs conformance")
        runner = Path.home() / ".agents/skills/available-dev-hosts/scripts/run-heavy"
        with patch.dict(os.environ, home_environment(), clear=True), patch.object(Path, "is_file", return_value=True), \
                patch.object(make_tasks.subprocess, "run", return_value=subprocess.CompletedProcess([], 5)) as run, \
                patch.object(make_tasks, "execute") as execute:
            self.assertEqual(make_tasks.main(["conformance"]), 5)
        execute.assert_not_called()
        self.assertEqual(run.call_args.args[0], [make_tasks.sys.executable, str(runner), "--label", "mcp-make", "--",
                                                 "python3", "-B", "scripts/make_tasks.py", "--worker",
                                                 "--module", "all", "conformance"])
        with patch.dict(os.environ, home_environment(), clear=True), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(make_tasks.main(["--worker", "conformance"]), 1)
        self.assertIn("queue ticket", output.getvalue())
        print("CONTROL unadmitted-conformance-worker: FAIL heavy worker requires queue ticket")

    def test_conformance_runs_the_harness_and_propagates_failure(self):
        goals = ["conformance"]
        checks, leaves = make_tasks.selections(goals)
        with patch.object(make_tasks, "command", return_value=0) as harness, patch.object(make_tasks, "precheck") as precheck:
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 0)
        precheck.assert_not_called()
        harness.assert_called_once_with("conformance", [make_tasks.sys.executable, "-B", "scripts/conformance.py"])
        with patch.object(make_tasks, "command", return_value=1):
            self.assertEqual(make_tasks.execute(goals, "all", checks, leaves), 1, "FAIL failed conformance passed")
        print("CONTROL conformance-failure: FAIL conformance harness exit propagates")

    def test_selftest_runs_the_conformance_python_tests_not_the_harness(self):
        goals = ["gate-selftest"]
        with patch.object(make_tasks, "command", return_value=0) as commands:
            self.assertEqual(make_tasks.execute(goals, "all", *make_tasks.selections(goals)), 0)
        names = [call.args[0] for call in commands.call_args_list]
        self.assertIn("test_conformance.py", names, "FAIL conformance self-tests not in the Python self-test list")
        self.assertNotIn("conformance", names, "FAIL gate-selftest runs the conformance harness")
        call = commands.call_args_list[names.index("test_conformance.py")]
        self.assertEqual(call.args[1], [make_tasks.sys.executable, "-B", "scripts/test_conformance.py"])


class TestModuleSelection(unittest.TestCase):
    """0016 FR11, FR15: the fleet module moved to mcp-server-magictools; the gate selects runtime and generator only."""

    def test_module_selection_is_runtime_and_generator(self):
        self.assertEqual(gate_common.selected_modules("all"),
                         [("runtime", "."), ("generator", "cmd/mcpgen")],
                         "FAIL the gate still selects a module other than runtime and generator")
        for name in ("fleet", "invented"):
            with self.subTest(module=name), self.assertRaises(KeyError):
                gate_common.selected_modules(name)

    def test_fleet_module_flag_rejected(self):
        with patch.dict(os.environ, home_environment(), clear=True), patch.object(Path, "is_file", return_value=True), \
                patch.object(make_tasks.subprocess, "run", return_value=subprocess.CompletedProcess([], 0)) as run, \
                patch.object(make_tasks, "execute", return_value=0) as execute, \
                contextlib.redirect_stderr(io.StringIO()) as errors, self.assertRaises(SystemExit) as stopped:
            make_tasks.main(["--module", "fleet", "pre-add-check"])
        self.assertEqual(stopped.exception.code, 2, "FAIL make accepted --module fleet")
        self.assertIn("invalid choice: 'fleet'", errors.getvalue())
        run.assert_not_called()
        execute.assert_not_called()
        with patch.object(make_tasks.gate, "linter", return_value=("pinned", [])), \
                patch.object(make_tasks.gate, "revive", return_value=("docs", [])), \
                patch.object(make_tasks.gate, "test_module", return_value=0) as tests, \
                patch.object(make_tasks.gate, "lint_module", return_value=0) as lint, \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()) as errors, \
                self.assertRaises(SystemExit) as stopped:
            make_tasks.gate.main(["unit", "--module", "fleet"])
        self.assertEqual(stopped.exception.code, 2, "FAIL the gate accepted --module fleet")
        self.assertIn("invalid choice: 'fleet'", errors.getvalue())
        tests.assert_not_called()
        lint.assert_not_called()
        print("CONTROL module-fleet-flag: FAIL invalid choice: 'fleet'")

    def test_each_module_reads_repository_inventory(self):
        completed = subprocess.CompletedProcess([], 0, "", "")
        for name, relative in gate_common.MODULES.items():
            with self.subTest(module=name), patch.object(gate_common, "run", return_value=completed), \
                    patch.object(gate_common, "package_inventory", return_value=({"p"}, set(), [])) as inventory, \
                    patch.object(gate_common, "required_inventory", return_value=set()) as required, \
                    patch.object(gate_common, "account_tests", return_value=([], 1)), \
                    patch.object(gate_common, "linter_executable", return_value="lint") as linters, \
                    patch.object(gate_common, "revive_executable", return_value="revive"), \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(gate_common.test_module(make_tasks.ROOT / relative, name), 0)
            required.assert_called_once_with(make_tasks.ROOT, name)
            linters.assert_called_once_with(make_tasks.ROOT)
            self.assertEqual(inventory.call_args.kwargs["check_layout"], name == "runtime")
        rows = json.loads((make_tasks.ROOT / "tools/test-inventory.json").read_text())["modules"]
        self.assertEqual(set(rows), set(gate_common.MODULES), "FAIL every gated module needs reviewed test expectations")

    def test_prepare_rejects_every_replacement(self):
        import library_layout
        import prepare
        pins = json.loads((make_tasks.ROOT / "tools/versions.json").read_text())
        source = (make_tasks.ROOT / "go.mod").read_text()
        # The replacement the fleet module carried before it moved (FR11): no longer reviewed.
        former = (f"module {library_layout.FLEET}\n\ngo 1.27.5\n\n"
                  f"require {library_layout.MODULE} v0.1.0\n\nreplace {library_layout.MODULE} => ../\n")
        cases = (("valid", ".", "runtime", source, ""),
                 ("former-fleet-review", "fleet", "fleet", former, "unreviewed module replacement"),
                 ("root-self", ".", "runtime", source + "replace github.com/maccavelli/go-mcp-lib => ../\n",
                  "unreviewed module replacement"),
                 ("other-module", ".", "runtime", source + "replace golang.org/x/sys => ../sys\n", "unreviewed module replacement"),
                 ("block-form", ".", "runtime", source + "replace (\n\t// comment\n\tgolang.org/x/sys v0.41.0 => ../sys\n)\n",
                  "unreviewed module replacement"),
                 ("generator", "cmd/mcpgen", "generator",
                  (make_tasks.ROOT / "cmd/mcpgen/go.mod").read_text() + "replace golang.org/x/sys => ../sys\n",
                  "unreviewed module replacement"))
        for case, relative, name, body, expected in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory(prefix="mcp-prepare-replace-") as directory:
                root = Path(directory)
                for copied in ("go.mod", "go.sum"):
                    shutil.copy2(make_tasks.ROOT / copied, root / copied)
                (root / relative).mkdir(parents=True, exist_ok=True)
                (root / relative / "go.mod").write_text(body)
                if case in {"other-module", "block-form", "generator"}:
                    (root / relative / "../sys").mkdir(parents=True, exist_ok=True)
                    (root / relative / "../sys/go.mod").write_text("module golang.org/x/sys\n\ngo 1.27.0\n")
                problems = prepare.prepare_module(root, relative, pins, name, False)
                if expected:
                    self.assertTrue(any(expected in problem for problem in problems), f"FAIL {case}: {problems}")
                    print(f"CONTROL prepare-{case}: FAIL {expected}")
                else:
                    self.assertEqual(problems, [])


class TestSetupMarkdownProbe(unittest.TestCase):
    """setup-network fetches the pinned markdownlint-cli2 and proves it runs offline; --help exits 2 by design."""

    def run_setup(self, codes):
        version = json.loads((make_tasks.ROOT / "tools/versions.json").read_text())["lint"]["markdownlint-cli2"]["version"]
        results = [subprocess.CompletedProcess([], code, "", "") for code in codes]
        with patch.object(make_tasks.gate, "main", return_value=0), \
                patch.object(make_tasks, "run", side_effect=results) as run, \
                contextlib.redirect_stdout(io.StringIO()):
            failures = make_tasks.execute(["setup-network"], "all", frozenset(), frozenset({"setup"}))
        return version, failures, run

    def test_setup_markdown_fetches_then_verifies_offline(self):
        version, failures, run = self.run_setup([0, 0])
        self.assertEqual(failures, 0)
        argvs = [call.args[0] for call in run.call_args_list]
        # npm cache add stores only the named package, never its dependencies, so the
        # online step must be a full npx install of the pinned tree (ENOTCACHED otherwise).
        self.assertEqual(argvs, [["npx", "--yes", f"markdownlint-cli2@{version}", "--no-globs", make_tasks.MARKDOWN_PROBE_TARGET],
                                 ["npx", "--offline", "--yes", f"markdownlint-cli2@{version}", "--no-globs", make_tasks.MARKDOWN_PROBE_TARGET]])
        self.assertTrue(run.call_args_list[0].kwargs["network"], "FAIL fetch step must run with network")
        self.assertFalse(run.call_args_list[1].kwargs.get("network"), "FAIL verify step must run offline")
        self.assertNotIn("--help", " ".join(argvs[1]))

    def test_setup_markdown_fails_when_either_step_fails(self):
        for case, codes in (("fetch-fails", [1, 0]), ("verify-fails", [0, 2]), ("both-fail", [1, 2])):
            with self.subTest(case=case):
                _, failures, _ = self.run_setup(codes)
                self.assertGreater(failures, 0, f"FAIL {case} passed")
                print(f"CONTROL setup-markdown-{case}: FAIL nonzero step fails setup.markdown")


class TestSetupCiNpm(unittest.TestCase):
    """0027 N9: setup-ci-npm installs the pinned npm on a CI runner and refuses to run anywhere else."""

    CI = {"CI": "true", "GITHUB_ACTIONS": "true"}
    ENTRY = Path("node_modules", "npm", "bin", "npm-cli.js")

    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="mcp-ci-npm-")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name).resolve()
        self.windows = self.windows_layout(self.root / "nodejs")
        self.posix = self.posix_layout(self.root / "node")

    @classmethod
    def windows_layout(cls, prefix):
        """npm's Windows layout: npm.cmd directly in the prefix, its package in node_modules/npm beside it."""
        entry = prefix / cls.ENTRY
        entry.parent.mkdir(parents=True)
        entry.write_text("")
        for name in ("npm.cmd", "node.exe"):
            (prefix / name).write_text("")
        return {"windows": True, "prefix": prefix, "entry": entry, "npm": prefix / "npm.cmd", "node": prefix / "node.exe"}

    @classmethod
    def posix_layout(cls, prefix, library=Path("lib")):
        """npm's POSIX layout: bin/npm a symlink into <library>/node_modules/npm (lib for npm's own prefix)."""
        entry = prefix / library / cls.ENTRY
        entry.parent.mkdir(parents=True)
        entry.write_text("")
        (prefix / "bin").mkdir()
        (prefix / "bin/npm").symlink_to(Path("..") / library / cls.ENTRY)
        (prefix / "bin/node").write_text("")
        return {"windows": False, "prefix": prefix, "entry": entry, "npm": prefix / "bin/npm", "node": prefix / "bin/node"}

    def execute(self, env, results, layout=None, after_install=None):
        """Run the goal against a fake npm tree; after_install, when given, is the layout PATH resolves once the install ran."""
        layout = layout or self.posix
        tools = {name: str(layout[name]) for name in ("npm", "node") if layout[name] is not None}
        completed = iter([subprocess.CompletedProcess([], code, out, "") for code, out in results])

        def fake_run(args, *_, **__):
            if after_install is not None and args[:2] == ["npm", "install"]:
                tools["npm"] = str(after_install["npm"])
            return next(completed)

        with patch.dict(os.environ, {**home_environment(), **env}, clear=True), \
                patch.object(gate_common, "WINDOWS", layout["windows"]), \
                patch.object(gate_common.shutil, "which", side_effect=tools.get), \
                patch.object(make_tasks, "run", side_effect=fake_run) as run, \
                contextlib.redirect_stdout(io.StringIO()) as output:
            failures = make_tasks.execute(["setup-ci-npm"], "all", frozenset(), frozenset({"ci-npm"}))
        return failures, run, output.getvalue()

    def pin(self):
        return json.loads((make_tasks.ROOT / "tools/versions.json").read_text())["conformance"]["npm"]

    def test_goal_is_a_leaf_goal_and_not_heavy(self):
        self.assertEqual(make_tasks.selections(["setup-ci-npm"]), (frozenset(), frozenset({"ci-npm"})), "FAIL goal not a ci-npm leaf")
        self.assertNotIn("ci-npm", make_tasks.HEAVY_LEAVES)

    def test_goal_refuses_outside_ci_and_never_calls_npm(self):
        for case, env in (("no-ci", {}), ("ci-only", {"CI": "true"}), ("actions-only", {"GITHUB_ACTIONS": "true"}),
                          ("ci-false", {"CI": "false", "GITHUB_ACTIONS": "true"})):
            with self.subTest(case=case):
                failures, run, output = self.execute(env, [])
                self.assertGreater(failures, 0, f"FAIL {case} ran outside CI")
                run.assert_not_called()
                self.assertIn("refused", output)
                print(f"CONTROL setup-ci-npm-{case}: FAIL refused outside CI")

    def test_goal_installs_the_pin_into_the_resolved_npms_prefix_and_reads_it_back_in_ci(self):
        """0027 N16: --prefix names the prefix of the npm the gates run, on either layout; the read-back follows it."""
        want = self.pin()
        for name in ("windows", "posix"):
            layout = getattr(self, name)
            with self.subTest(layout=name):
                failures, run, output = self.execute(self.CI, [(0, ""), (0, want + "\n")], layout)
                self.assertEqual(failures, 0, output)
                prefix = str(layout["prefix"])
                self.assertEqual([call.args[0] for call in run.call_args_list],
                                 [["npm", "install", "-g", "--prefix", prefix, "npm@" + want], ["npm", "--version"]],
                                 f"FAIL {name}: the install does not name the resolved npm's prefix")
                self.assertTrue(run.call_args_list[0].kwargs["network"], "FAIL the install must run with network")
                self.assertIn(f"--prefix {prefix}", output, "FAIL the chosen prefix is not logged")

    def test_resolved_prefix_is_the_one_npm_installs_that_package_under(self):
        """The prefix holds the resolved package where npm's own global layout puts it, so a prefix that already is
        npm's global prefix (an in-place npm) installs exactly where `npm install -g` alone did."""
        for name, below in (("windows", Path("node_modules", "npm")), ("posix", Path("lib", "node_modules", "npm"))):
            layout = getattr(self, name)
            with self.subTest(layout=name), patch.object(gate_common, "WINDOWS", layout["windows"]), \
                    patch.object(gate_common.shutil, "which", side_effect={"npm": str(layout["npm"])}.get):
                entry = gate_common.npm_entry("npm")
                self.assertEqual(entry, layout["entry"], f"FAIL {name}: not the entry point the gates run")
                prefix = gate_common.npm_prefix(entry)
                self.assertEqual(prefix, layout["prefix"])
                self.assertEqual(prefix / below, entry.parent.parent, f"FAIL {name}: the install would land elsewhere")

    def test_native_windows_command_runs_the_entry_point_the_prefix_came_from(self):
        """The post-install read, run(["npm", "--version"]), executes on native Windows the same npm-cli.js."""
        layout = self.windows
        with patch.object(gate_common, "WINDOWS", True), \
                patch.object(gate_common.shutil, "which", side_effect={"npm": str(layout["npm"]), "node": str(layout["node"])}.get):
            self.assertEqual(gate_common.native_npm_args(["npm", "--version"]), [str(layout["node"]), str(layout["entry"]), "--version"],
                             "FAIL the Windows read-back runs another entry point")
            self.assertEqual(gate_common.npm_prefix(gate_common.npm_entry("npm")), layout["prefix"])
        with patch.object(gate_common, "WINDOWS", False):
            self.assertEqual(gate_common.native_npm_args(["npm", "--version"]), ["npm", "--version"])

    def test_unrecognised_or_missing_npm_is_refused_before_npm_runs(self):
        other = self.posix_layout(self.root / "usr", Path("share"))
        for case, layout in (("other-layout", other), ("no-npm", {**self.posix, "npm": None})):
            with self.subTest(case=case):
                failures, run, output = self.execute(self.CI, [], layout)
                self.assertGreater(failures, 0, f"FAIL {case} passed")
                run.assert_not_called()
                print(f"CONTROL setup-ci-npm-{case}: FAIL refused before npm runs")

    def test_an_npm_that_moves_during_the_install_fails(self):
        moved = self.posix_layout(self.root / "elsewhere")
        failures, run, output = self.execute(self.CI, [(0, ""), (0, self.pin() + "\n")], self.posix, after_install=moved)
        self.assertGreater(failures, 0, "FAIL a moved npm passed")
        self.assertIn("moved", output)
        print("CONTROL setup-ci-npm-moved: FAIL the npm on PATH moved during the install")

    def test_goal_fails_on_another_version_or_a_failed_install(self):
        for case, results in (("other-version", [(0, ""), (0, "0.0.0\n")]), ("install-fails", [(1, "")]),
                              ("version-fails", [(0, ""), (1, "")])):
            with self.subTest(case=case):
                failures, _, _ = self.execute(self.CI, results)
                self.assertGreater(failures, 0, f"FAIL {case} passed")
                print(f"CONTROL setup-ci-npm-{case}: FAIL nonzero step or other version fails setup-ci-npm")


class TestDedicatedRunnerDispatch(unittest.TestCase):
    """0016 Phase 7B, CI01: a CI runner is its own admitted queue, through one explicit switch."""

    CI = {"CI": "true", "GO_MCP_DEDICATED_RUNNER": "1"}

    def test_dedicated_ci_runner_is_its_own_admitted_queue(self):
        for goals in (["setup-network"], ["pre-add-check"], ["coverage-check"], ["conformance"], ["check-records"]):
            with self.subTest(goals=goals), patch.dict(os.environ, {**home_environment(), **self.CI}, clear=True), \
                    patch.object(Path, "is_file", return_value=False), \
                    patch.object(make_tasks.subprocess, "run") as run, \
                    patch.object(make_tasks, "execute", return_value=0) as execute:
                self.assertEqual(make_tasks.main(["--module", "all", *goals]), 0, "FAIL dedicated runner was not admitted")
            run.assert_not_called()
            execute.assert_called_once()
            self.assertEqual(execute.call_args.args[:2], (goals, "all"))
        with patch.dict(os.environ, {**home_environment(), **self.CI}, clear=True), patch.object(Path, "is_file", return_value=False), \
                patch.object(make_tasks, "execute", return_value=1):
            self.assertEqual(make_tasks.main(["pre-add-check"]), 1, "FAIL a failed gate passed on a dedicated runner")

    def test_dedicated_runner_switch_outside_ci_is_rejected(self):
        for env in ({"GO_MCP_DEDICATED_RUNNER": "1"}, {"GO_MCP_DEDICATED_RUNNER": "1", "CI": "false"}):
            with self.subTest(env=env), patch.dict(os.environ, {**home_environment(), **env}, clear=True), \
                    patch.object(Path, "is_file", return_value=True), \
                    patch.object(make_tasks.subprocess, "run") as run, patch.object(make_tasks, "execute") as execute, \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertEqual(make_tasks.main(["pre-add-check"]), 1)
            run.assert_not_called()
            execute.assert_not_called()
            self.assertIn("requires CI=true", output.getvalue())
        print("CONTROL dedicated-runner-outside-ci: FAIL GO_MCP_DEDICATED_RUNNER requires CI=true")

    def test_dedicated_runner_switch_rejects_other_values(self):
        for value in ("0", "true", "yes", " 1"):
            with self.subTest(value=value), patch.dict(os.environ, {**home_environment(), "CI": "true", "GO_MCP_DEDICATED_RUNNER": value}, clear=True), \
                    patch.object(Path, "is_file", return_value=True), \
                    patch.object(make_tasks.subprocess, "run") as run, patch.object(make_tasks, "execute") as execute, \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertEqual(make_tasks.main(["test"]), 1)
            run.assert_not_called()
            execute.assert_not_called()
            self.assertIn("invalid GO_MCP_DEDICATED_RUNNER", output.getvalue())
        print("CONTROL dedicated-runner-value: FAIL invalid GO_MCP_DEDICATED_RUNNER")


if __name__ == "__main__":
    unittest.main(verbosity=2)
