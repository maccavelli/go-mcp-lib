"""0016 Phase 7B: the GitHub verify workflow is held to CI01, CI02, CI06 and CI08 before any push."""

import json
from pathlib import Path
import tempfile
import unittest

import verify_workflow

ROOT = Path(__file__).resolve().parent.parent
WORKFLOW = ROOT / ".github/workflows/verify.yml"


class TestParser(unittest.TestCase):
    def test_parser_reads_the_block_subset(self):
        text = ("# comment\nname: verify\non:\n  pull_request:\n  push:\n    branches:\n      - main\n"
                "jobs:\n  a:\n    env:\n      CGO_ENABLED: \"0\"\n      Q: 'it''s'\n    steps:\n"
                "      - uses: o/r@abc # v1.0.0\n        with:\n          x: y\n      - run: make help  # trailing\n"
                "    if: ${{ always() }}\n")
        self.assertEqual(verify_workflow.parse(text), {
            "name": "verify", "on": {"pull_request": None, "push": {"branches": ["main"]}},
            "jobs": {"a": {"env": {"CGO_ENABLED": "0", "Q": "it's"},
                           "steps": [{"uses": "o/r@abc", "with": {"x": "y"}}, {"run": "make help"}],
                           "if": "${{ always() }}"}}})

    def test_parser_rejects_unsupported_constructs(self):
        for name, text in (("flow-mapping", "a: {b: c}\n"), ("flow-sequence", "a: [b]\n"),
                           ("anchor", "a: &x b\n"), ("alias", "a: *x\n"), ("block-scalar", "a: |\n  b\n"),
                           ("folded", "a: >\n  b\n"), ("tab", "a:\n\tb: c\n"), ("duplicate", "a: b\na: c\n"),
                           ("bad-indent", "a:\n    b: c\n  d: e\n"), ("same-indent-sequence", "a:\n- b\n"),
                           ("unterminated", "a: \"b\n"), ("tag", "a: !!str b\n"), ("no-colon", "a\n"),
                           ("document", "---\na: b\n"), ("mixed", "a:\n  - b\n  c: d\n")):
            with self.subTest(case=name), self.assertRaises(verify_workflow.WorkflowSyntaxError):
                verify_workflow.parse(text)

    def test_make_targets_follow_continuations_and_skip_internal_names(self):
        with tempfile.TemporaryDirectory(prefix="mcp-makefile-") as directory:
            path = Path(directory) / "Makefile"
            path.write_text("A ?= b\n.PHONY: x\nx y \\\n\tz: _p\nw: _p\n_p:\n\techo hi: there\nV := q\n")
            self.assertEqual(verify_workflow.make_targets(path), {"x", "y", "z", "w"})


class TestCI02NativeMatrix(unittest.TestCase):
    """The verify workflow's matrix, CGO policy, Make gates (CI01), summary (CI06) and boundary (CI08)."""

    def test_repository_workflow_satisfies_the_contract(self):
        self.assertTrue(WORKFLOW.is_file(), f"FAIL missing workflow {WORKFLOW.relative_to(ROOT)}")
        errors = verify_workflow.check(ROOT, WORKFLOW)
        self.assertEqual(errors, [], "FAIL workflow contract:\n" + "\n".join(errors))

    def test_plants_fail_the_check(self):
        source = WORKFLOW.read_text()
        baseline = set(verify_workflow.check(ROOT, WORKFLOW))
        windows_native_cell = ("          - os: windows-latest\n            goos: windows\n            goarch: amd64\n"
                         "            go: \"1.27.5\"\n")
        pre_add = "      - name: Pre-add check\n        run: make pre-add-check\n"
        plants = (
            ("drop-cell", windows_native_cell, "", "native matrix"),
            ("wrong-tuple", "          - os: macos-latest\n            goos: darwin\n            goarch: arm64\n",
             "          - os: macos-latest\n            goos: darwin\n            goarch: amd64\n", "native matrix"),
            ("cgo-on-non-race", pre_add, pre_add + "        env:\n          CGO_ENABLED: \"1\"\n", "CGO_ENABLED"),
            ("cgo-off-race", "        run: make race\n        env:\n          CGO_ENABLED: \"1\"\n",
             "        run: make race\n        env:\n          CGO_ENABLED: \"0\"\n", "CGO_ENABLED"),
            ("cgo-workflow", "  CGO_ENABLED: \"0\"\n", "  CGO_ENABLED: \"1\"\n", "CGO_ENABLED"),
            ("unpinned", "uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1",
             "uses: actions/checkout@v7", "pinned"),
            ("no-version-comment", "uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0",
             "uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5", "pinned"),
            ("credentials", "          persist-credentials: false\n", "          persist-credentials: true\n",
             "persist-credentials"),
            ("summary-missing-need", "      - race\n      - conformance\n", "      - race\n", "summary needs"),
            ("summary-not-always", "    if: ${{ always() }}\n", "", "always()"),
            ("unknown-goal", "run: make coverage-check\n", "run: make coverage-checks\n", "unknown make goal"),
            ("inline-command", "run: make pre-add-check\n", "run: go test ./...\n", "not a Make gate"),
            ("permissions", "permissions:\n  contents: read\n", "permissions:\n  contents: write\n", "permissions"),
            ("node-pin-drift", "node-version: \"26.13.0\"", "node-version: \"26.12.0\"", "node-version"),
            ("cell-go-unpinned", "          go-version: ${{ matrix.go }}\n", "          go-version: \"1.26.0\"\n",
             "not a pinned Go version"),
            ("trigger", "  push:\n    branches:\n      - main\n", "", "triggers"),
            ("dispatch-switch", "  GO_MCP_DEDICATED_RUNNER: \"1\"\n", "", "GO_MCP_DEDICATED_RUNNER"),
            ("timeout", "    timeout-minutes: 120\n", "", "timeout-minutes"),
            ("secrets", "  PYTHONUNBUFFERED: \"1\"\n", "  PYTHONUNBUFFERED: \"1\"\n  TOKEN: ${{ secrets.TOKEN }}\n", "secrets"),
            ("gate-order", "        run: make pre-add-check\n", "        run: make coverage-check\n", "gate sequence"),
            ("syntax", "jobs:\n", "jobs: [native]\n", "syntax"),
        )
        with tempfile.TemporaryDirectory(prefix="mcp-workflow-plant-") as directory:
            for name, old, new, expected in plants:
                with self.subTest(plant=name):
                    self.assertIn(old, source, f"plant anchor missing: {name}")
                    path = Path(directory) / f"{name}.yml"
                    path.write_text(source.replace(old, new, 1))
                    caught = [error for error in verify_workflow.check(ROOT, path) if error not in baseline]
                    self.assertTrue(any(expected in error for error in caught),
                                    f"FAIL plant {name} not caught; new errors: {caught}")
                    print(f"CONTROL workflow-{name}: {next(error for error in caught if expected in error)}")

    @staticmethod
    def native_cell(os_name: str, goos: str, goarch: str, go: str) -> str:
        return f"          - os: {os_name}\n            goos: {goos}\n            goarch: {goarch}\n            go: \"{go}\"\n"

    def two_compiler_contract(self, source: str) -> tuple[str, dict]:
        """0020 S22: pins with a floor below the preferred Go, and the workflow with a floor cell inserted per target."""
        pins = json.loads((ROOT / "tools/versions.json").read_text())
        pins["go"]["floor"] = "1.27.0"
        head, race = source.split("\n  race:\n", 1)
        for target in (("ubuntu-latest", "linux", "amd64"), ("macos-latest", "darwin", "arm64"),
                       ("windows-latest", "windows", "amd64")):
            preferred = self.native_cell(*target, "1.27.5")
            self.assertEqual(head.count(preferred), 1, f"anchor missing: {target}")
            head = head.replace(preferred, self.native_cell(*target, "1.27.0") + preferred, 1)
        self.assertEqual(head.count('go: "1.27.0"'), 3)
        return head + "\n  race:\n" + race, pins

    def check_text(self, text: str, pins: dict) -> list[str]:
        return verify_workflow.check_document(verify_workflow.parse(text), text, pins,
                                              verify_workflow.make_targets(ROOT / "Makefile"), verify_workflow.make_goals())

    def test_two_compiler_contract_is_accepted_and_its_plant_caught(self):
        text, pins = self.two_compiler_contract(WORKFLOW.read_text())
        self.assertEqual(self.check_text(text, pins), [], "FAIL six-cell workflow refused at a floor below the preferred Go")
        old = "          go-version: ${{ matrix.go }}\n"
        self.assertIn(old, text)
        caught = self.check_text(text.replace(old, "          go-version: \"1.27.5\"\n", 1), pins)
        self.assertTrue(any("not the cell's Go" in error for error in caught), f"FAIL floor-runs-preferred not caught: {caught}")
        print(f"CONTROL workflow-floor-runs-preferred: {next(error for error in caught if 'not the cell' in error)}")

    def test_duplicated_native_cell_is_refused_when_pins_are_equal(self):
        """Every native cell listed twice is what an equal floor and preferred Go would produce without deduplication."""
        head, race = WORKFLOW.read_text().split("\n  race:\n", 1)
        for target in (("ubuntu-latest", "linux", "amd64"), ("macos-latest", "darwin", "arm64"),
                       ("windows-latest", "windows", "amd64")):
            cell = self.native_cell(*target, "1.27.5")
            self.assertEqual(head.count(cell), 1, f"anchor missing: {target}")
            head = head.replace(cell, cell + cell, 1)
        text = head + "\n  race:\n" + race
        caught = self.check_text(text, json.loads((ROOT / "tools/versions.json").read_text()))
        self.assertTrue(any("native matrix" in error for error in caught), f"FAIL duplicated cells not caught: {caught}")
        print(f"CONTROL workflow-duplicate-cells: {next(error for error in caught if 'native matrix' in error)[:160]}")

    def test_setup_step_installs_the_pinned_npm_first(self):
        """0027 N9: each gate job's setup step runs `make setup-ci-npm setup-network`; the bare setup-network is refused."""
        source = WORKFLOW.read_text()
        bare, installed = "        run: make setup-network\n", "        run: make setup-ci-npm setup-network\n"
        self.assertEqual(source.count(installed), 3, "FAIL native, race and conformance each install the pinned npm")
        self.assertEqual(source.count(bare), 0, "FAIL a bare make setup-network remains")
        baseline = set(verify_workflow.check(ROOT, WORKFLOW))
        with tempfile.TemporaryDirectory(prefix="mcp-workflow-npm-") as directory:
            for index in range(3):
                position = -1
                for _ in range(index + 1):
                    position = source.index(installed, position + 1)
                path = Path(directory) / f"bare-{index}.yml"
                path.write_text(source[:position] + bare + source[position + len(installed):])
                caught = [error for error in verify_workflow.check(ROOT, path) if error not in baseline]
                self.assertTrue(any("gate sequence" in error for error in caught), f"FAIL bare setup-network {index} not caught: {caught}")
                print(f"CONTROL workflow-bare-setup-network-{index}: {next(error for error in caught if 'gate sequence' in error)}")

    def test_full_history_checkout_is_required_wherever_go_tests_run(self):
        """TestRepairA13Recovery reads pinned historical objects; a depth-1 checkout lacks them."""
        source = WORKFLOW.read_text()
        depth = "          fetch-depth: 0\n"
        gate_jobs = 3  # native, race, conformance; summary runs no Go
        self.assertEqual(source.count(depth), gate_jobs, "every Go-running checkout sets fetch-depth: 0")
        baseline = set(verify_workflow.check(ROOT, WORKFLOW))
        with tempfile.TemporaryDirectory(prefix="mcp-workflow-depth-") as directory:
            for index in range(gate_jobs):
                position = -1
                for _ in range(index + 1):
                    position = source.index(depth, position + 1)
                dropped = source[:position] + source[position + len(depth):]
                shallow = source[:position] + "          fetch-depth: 1\n" + source[position + len(depth):]
                for case, text in (("drop", dropped), ("shallow", shallow)):
                    path = Path(directory) / f"{case}-{index}.yml"
                    path.write_text(text)
                    caught = [error for error in verify_workflow.check(ROOT, path) if error not in baseline]
                    self.assertTrue(any("fetch-depth" in error for error in caught), f"FAIL plant {case}-{index} not caught: {caught}")
                    print(f"CONTROL workflow-fetch-depth-{case}-{index}: {next(error for error in caught if 'fetch-depth' in error)}")


if __name__ == "__main__":
    unittest.main(verbosity=2)
