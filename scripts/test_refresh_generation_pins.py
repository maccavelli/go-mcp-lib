"""0020 S24: the generator identity refresh accepts a pure Go-pin change and refuses every other input change.

0032 U5 adds the SDK-pin mode's cases (SdkRefreshTests): an SDK move accepted with every site rewritten, another
require moved, an api.json disposition change and an old-version site outside the table, each refused.

The base is the R5 installation commit, a fixed fixture whose identity chain is consistent, so the cases do not
depend on the state of the working tree. Each case prints a CONTROL line; a failure names its case as FAIL <case>.
"""

import copy
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import refresh_generation_pins as refresh

ROOT = Path(__file__).resolve().parent.parent
BASE = "be8bbcf476a54a26c7affb1d7728a6808ec83740"
NAMES = ("go.mod", "go.sum", refresh.PINS, refresh.PROFILE, refresh.SDK_MAP, refresh.PINS_GO)
MOVES_REFUSED = "go.mod changes more than the Go pins and the tidy moves"


def git_show(name: str) -> bytes:
    return subprocess.run(["git", "show", BASE + ":" + name], cwd=ROOT, capture_output=True, check=True).stdout


def replaced(body: bytes, old: str, new: str) -> bytes:
    text = body.decode()
    assert old in text, "edit anchor missing: " + old
    return text.replace(old, new, 1).encode()


def pure_pin_edit(files: dict[str, bytes]) -> None:
    """The Go-pin change itself: go and toolchain lines, the two tidy moves, and the three tool pins."""
    mod = replaced(files["go.mod"], "go 1.27.0\n\ntoolchain go1.27.4\n", "go 1.27.5\n")
    for line in ("\tgithub.com/yosida95/uritemplate/v3 v3.0.2 // indirect\n", "\tgolang.org/x/sys v0.41.0 // indirect\n"):
        mod = replaced(mod, line, "")
    mod = replaced(mod, "\tgithub.com/santhosh-tekuri/jsonschema/v6 v6.0.3\n",
                   "\tgithub.com/santhosh-tekuri/jsonschema/v6 v6.0.3\n\tgithub.com/yosida95/uritemplate/v3 v3.0.2\n"
                   "\tgolang.org/x/sys v0.41.0\n")
    files["go.mod"] = mod
    pins = replaced(files[refresh.PINS], '"floor": "1.27.0"', '"floor": "1.27.5"')
    pins = replaced(pins, '"toolchain": "go1.27.4"', '"toolchain": "go1.27.5"')
    files[refresh.PINS] = replaced(pins, '"built-with-go": "1.27.4"', '"built-with-go": "1.27.5"')


class RefreshTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.base = {name: git_show(name) for name in NAMES}

    def plan(self, edit):
        """Plan the refresh of a candidate: the base files with `edit` applied, read against the fixed base."""
        files = dict(self.base)
        edit(files)
        with tempfile.TemporaryDirectory(prefix="mcp-refresh-") as directory:
            candidate = Path(directory)
            for name, body in files.items():
                path = candidate / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(body)
            with patch.object(refresh, "original", side_effect=lambda _root, _base, name: self.base[name]):
                return refresh.plan(candidate, BASE), files

    def test_pure_pin_edit_is_accepted_and_identities_are_computed(self):
        expected, files = self.plan(pure_pin_edit)
        profile = json.loads(expected[refresh.PROFILE])
        for name, body in (("go.mod", files["go.mod"]), ("go.sum", files["go.sum"]), (refresh.PINS, files[refresh.PINS]),
                           (refresh.SDK_MAP, expected[refresh.SDK_MAP])):
            self.assertEqual(profile["files"][name]["sha256"], hashlib.sha256(body).hexdigest(), "FAIL identity " + name)
            self.assertEqual(profile["files"][name]["bytes"], len(body), "FAIL identity size " + name)
        self.assertIn(hashlib.sha256(expected[refresh.PROFILE]).hexdigest(), expected[refresh.PINS_GO].decode())
        self.assertNotEqual(expected[refresh.SDK_MAP], self.base[refresh.SDK_MAP], "FAIL context digest not refreshed")
        print("CONTROL refresh-pure-pin-edit: accepted; go.mod, versions.json, sdk-map.json and pins.go identities computed")

    def refused(self, case: str, edit, message: str) -> None:
        def both(files):
            pure_pin_edit(files)
            edit(files)
        with self.assertRaisesRegex(ValueError, message, msg="FAIL " + case + " accepted") as failure:
            self.plan(both)
        print(f"CONTROL refresh-{case}: FAIL {failure.exception}")

    def test_every_other_input_change_is_refused(self):
        def append(name: str, text: str):
            return lambda files: files.__setitem__(name, files[name] + text.encode())

        def profile_edit(files):
            document = json.loads(files[refresh.PROFILE])
            document["unrelated"] = True
            files[refresh.PROFILE] = refresh.serialised(document)

        def map_edit(files):
            document = json.loads(files[refresh.SDK_MAP])
            document["revision"] = "unreviewed"
            files[refresh.SDK_MAP] = refresh.serialised(document)

        def pins_extra_key(files):
            document = json.loads(files[refresh.PINS])
            document["unreviewed"] = True
            files[refresh.PINS] = json.dumps(document, indent="\t").encode() + b"\n"

        cases = (
            ("requirement-version", lambda files: files.__setitem__("go.mod", replaced(files["go.mod"], "jsonschema-go v0.4.3",
                                                                                      "jsonschema-go v0.4.4")), MOVES_REFUSED),
            ("go-sum", append("go.sum", "example.invalid/x v0.0.0 h1:x\n"), "go.sum differs"),
            ("versions-extra-key", pins_extra_key, refresh.PINS + " changes more"),
            ("profile-edit", profile_edit, refresh.PROFILE + " has an edit"),
            ("sdk-map-edit", map_edit, refresh.SDK_MAP + " has an edit"),
            ("pins-second-edit", append(refresh.PINS_GO, "// unreviewed\n"), refresh.PINS_GO + " has an edit"),
            ("godebug", append("go.mod", "\ngodebug default=go1.21\n"), MOVES_REFUSED),
            ("tool", append("go.mod", "\ntool example.com/tool/cmd\n"), MOVES_REFUSED),
            ("ignore", append("go.mod", "\nignore ./ignored\n"), MOVES_REFUSED),
        )
        for case, edit, message in cases:
            with self.subTest(case=case):
                self.refused(case, edit, message)

    def test_npm_pin_edit_alone_is_accepted(self):
        """0027 N5: a change of conformance.npm alone is a masked pin; the chain is refreshed for it."""
        def npm_edit(files):
            pure_pin_edit(files)
            was = json.loads(files[refresh.PINS])["conformance"]["npm"]
            files[refresh.PINS] = replaced(files[refresh.PINS], f'"npm": "{was}"', '"npm": "12.2.3"')

        expected, files = self.plan(npm_edit)
        profile = json.loads(expected[refresh.PROFILE])
        self.assertEqual(profile["files"][refresh.PINS]["sha256"], hashlib.sha256(files[refresh.PINS]).hexdigest(),
                         "FAIL npm-pin identity")
        print("CONTROL refresh-npm-pin-edit: accepted; versions.json identity computed")

    def test_node_pin_edit_is_refused(self):
        """0027 N5: only the npm key of conformance is masked; the node pin edit is still refused."""
        self.refused("node-pin", lambda files: files.__setitem__(
            refresh.PINS, replaced(files[refresh.PINS], '"node": "26.13.0"', '"node": "26.14.0"')),
            refresh.PINS + " changes more")

    def test_already_installed_refresh_updates_the_migration_profile_digest(self):
        """0027 N4: a tool-pin-only refresh moves no generated file, yet the migration record's profile digest follows."""
        old, profile_body = "4" * 64, b'{"profile": "new"}\n'
        new = hashlib.sha256(profile_body).hexdigest()
        names = {"a.go": "1" * 64, "api.json": "2" * 64}
        record = {"version": 1, "profile-sha256": old, "previous-sha256": dict(names), "proposed-sha256": dict(names)}
        reported = dict(record, **{"profile-sha256": new})
        check = {"data": {"migration": reported, "drift": None, "unowned": None, "interrupted": None}}

        def fake_run(command, _cwd, **_kwargs):
            body = {"inspect": {"data": {"api.json": {}}}, "check": check}[command[3]]
            return subprocess.CompletedProcess(command, 0, json.dumps(body), "")

        with tempfile.TemporaryDirectory(prefix="mcp-refresh-") as directory:
            root = Path(directory)
            (root / "cmd/mcpgen").mkdir(parents=True)
            (root / "tools").mkdir()
            (root / refresh.PROFILE).parent.mkdir()
            (root / refresh.PROFILE).write_bytes(profile_body)
            (root / refresh.MIGRATION).write_bytes(refresh.serialised(record))
            with (patch.object(refresh, "run", side_effect=fake_run), patch.object(refresh, "check_api"),
                  patch.object(refresh, "original", return_value=b"{}")):
                detail = refresh.publish(root, BASE, "0027")
            written = json.loads((root / refresh.MIGRATION).read_bytes())
            self.assertEqual(detail, "generation already installed")
            self.assertEqual(written["profile-sha256"], new, "FAIL migration profile digest not refreshed")
            self.assertEqual(written["profile-sha256"], hashlib.sha256((root / refresh.PROFILE).read_bytes()).hexdigest())
            self.assertEqual({k: v for k, v in written.items() if k != "profile-sha256"},
                             {k: v for k, v in record.items() if k != "profile-sha256"}, "FAIL other fields changed")
            self.assertEqual((root / refresh.MIGRATION).read_bytes(), refresh.serialised(written))
            self.assertFalse(list((root / "tools").glob("*pre-0027*")), "FAIL archive written")
        print("CONTROL refresh-already-installed: migration profile-sha256 refreshed, other fields kept")

    def test_api_change_beyond_the_context_digest_is_refused(self):
        baseline = json.loads(git_show("protocol/api.json"))
        valid = copy.deepcopy(baseline)
        valid["sdk-context-sha256"] = "1" * 64
        refresh.check_api(baseline, valid)
        candidate = copy.deepcopy(valid)
        candidate["declarations"][0]["signature"] = "unreviewed signature"
        with self.assertRaises(ValueError, msg="FAIL api-change accepted") as failure:
            refresh.check_api(baseline, candidate)
        print(f"CONTROL refresh-api-change: FAIL {failure.exception}")


# 0032 U5: the SDK-pin mode. The base is the commit before the go-sdk v1.9.1 move, whose chain is consistent; the old
# version is read from its go.mod, so this file names only the new version.
SDK_BASE = "33a2053ce662fa6275518108460042986f706815"
SDK_NEW = "v1.9.1"
SDK_NEW_MODULE_SUM = "h1:rNIV7/c0NLIZpknHmxmdQsl8APoJOUpH/L+vf0NChvI="
SDK_NEW_SUM = (f"{refresh.SDK_MODULE} {SDK_NEW} {SDK_NEW_MODULE_SUM}\n"
               f"{refresh.SDK_MODULE} {SDK_NEW}/go.mod h1:dL7u98E/zjJTGzEq+j30jQ8K2k1mb6LeAH4inEcSGts=\n")
# The SDK context the generator's own audit computed for v1.9.1 over the same go.mod and go.sum (0032 MADR Facts).
SDK_NEW_CONTEXT = "708564be7c02029d858da04baf03cb2cea4df61a0456aa31d52b721ae64580f7"
# Comments that name the old version's behaviour: re-verified and edited by hand in the move (0032 U27), not by the mode.
SDK_HAND_EDITED = ("mcp/client.go", "mcp/connect_close_test.go", "mcp/internal/sdkbridge/input.go", "mcp/operations.go")


def sdk_git_show(name: str) -> bytes:
    return subprocess.run(["git", "show", SDK_BASE + ":" + name], cwd=ROOT, capture_output=True, check=True).stdout


def sdk_old(files: dict[str, bytes]) -> str:
    prefix = "\t" + refresh.SDK_MODULE + " "
    return [line for line in files["go.mod"].decode().splitlines() if line.startswith(prefix)][0][len(prefix):]


def sdk_fixture_names() -> tuple[str, ...]:
    """The chain's inputs and every base file outside docs/ that names the old version, independent of SDK_PIN_SITES."""
    old = sdk_old({"go.mod": sdk_git_show("go.mod")})
    listed = subprocess.run(["git", "grep", "-l", "-F", old, SDK_BASE, "--", ".", ":!docs"], cwd=ROOT,
                            capture_output=True, text=True, check=True).stdout
    holding = [line.split(":", 1)[1] for line in listed.splitlines() if line]
    return tuple(dict.fromkeys(("go.mod", "go.sum", refresh.PROFILE, refresh.PINS_GO, refresh.SDK_MAP, refresh.PINS,
                                refresh.SEMANTICS, *holding)))


def sdk_move(files: dict[str, bytes]) -> None:
    """What `go get`, `go mod tidy` and the U27 comment edits do for the move; the mode does the rest."""
    old = sdk_old(files)
    for name in SDK_HAND_EDITED:
        files[name] = files[name].replace(old.encode(), SDK_NEW.encode())
    files["go.mod"] = replaced(files["go.mod"], f"\t{refresh.SDK_MODULE} {old}\n", f"\t{refresh.SDK_MODULE} {SDK_NEW}\n")
    lines = files["go.sum"].decode().splitlines(keepends=True)
    at = [index for index, line in enumerate(lines) if line.startswith(f"{refresh.SDK_MODULE} {old}")]
    assert len(at) == 2 and at[1] == at[0] + 1, "go.sum fixture lacks the two go-sdk lines"
    files["go.sum"] = "".join(lines[:at[0]] + [SDK_NEW_SUM] + lines[at[1] + 1:]).encode()


class SdkRefreshTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.base = {name: sdk_git_show(name) for name in sdk_fixture_names()}

    def plan(self, edit):
        files = dict(self.base)
        edit(files)
        with tempfile.TemporaryDirectory(prefix="mcp-refresh-sdk-") as directory:
            candidate = Path(directory)
            for name, body in files.items():
                path = candidate / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(body)
            with (patch.object(refresh, "original", side_effect=lambda _root, _base, name: self.base[name]),
                  patch.object(refresh, "tracked_files", return_value=sorted(files))):
                return refresh.plan_sdk(candidate, SDK_BASE, SDK_NEW), files

    def test_sdk_move_is_accepted_and_every_site_is_rewritten(self):
        try:
            (expected, old), files = self.plan(sdk_move)
        except ValueError as error:
            self.fail(f"FAIL sdk-move refused: {error}")
        for name, count in refresh.SDK_PIN_SITES:
            text = expected[name].decode()
            self.assertEqual((text.count(old), text.count(SDK_NEW)), (0, count), "FAIL sdk-move site " + name)
        mapping = json.loads(expected[refresh.SDK_MAP])
        self.assertEqual((mapping["version-pinned"], mapping["sdk-module-sum"], mapping["sdk-context-sha256"]),
                         (SDK_NEW, SDK_NEW_MODULE_SUM, SDK_NEW_CONTEXT), "FAIL sdk-move identities")
        profile = json.loads(expected[refresh.PROFILE])
        for name in ("go.mod", "go.sum", refresh.PINS, refresh.SDK_MAP, refresh.SEMANTICS):
            body = files[name] if name in ("go.mod", "go.sum") else expected[name]
            self.assertEqual(profile["files"][name], {**profile["files"][name], "bytes": len(body),
                                                      "sha256": hashlib.sha256(body).hexdigest()},
                             "FAIL sdk-move profile entry " + name)
        self.assertIn(hashlib.sha256(expected[refresh.PROFILE]).hexdigest(), expected[refresh.PINS_GO].decode(),
                      "FAIL sdk-move ProfileSHA256")
        print(f"CONTROL refresh-sdk-move: accepted; {len(refresh.SDK_PIN_SITES)} sites rewritten; identities computed")

    def sdk_refused(self, case: str, edit, message: str) -> None:
        def both(files):
            sdk_move(files)
            edit(files)
        with self.assertRaisesRegex(ValueError, message, msg="FAIL " + case + " accepted") as failure:
            self.plan(both)
        print(f"CONTROL refresh-{case}: FAIL {failure.exception}")

    def test_sdk_other_require_is_refused(self):
        self.sdk_refused("sdk-other-require", lambda files: files.__setitem__(
            "go.mod", replaced(files["go.mod"], "jsonschema-go v0.4.3", "jsonschema-go v0.4.4")),
            "go.mod changes more than the go-sdk require line")

    def test_sdk_missed_site_is_refused(self):
        def extra(files):
            files["mcp/extra.go"] = f"package mcp\n\n// pinned to go-sdk {sdk_old(self.base)}\n".encode()
        self.sdk_refused("sdk-missed-site", extra, "old SDK version outside SDK_PIN_SITES: mcp/extra.go:3")

    def test_sdk_disposition_change_is_refused(self):
        baseline = json.loads(sdk_git_show("protocol/api.json"))
        identity = {"version": SDK_NEW, "module_sum": SDK_NEW_MODULE_SUM, "context": SDK_NEW_CONTEXT}
        valid = copy.deepcopy(baseline)
        valid.update({"sdk-version": SDK_NEW, "sdk-module-sum": SDK_NEW_MODULE_SUM, "sdk-context-sha256": SDK_NEW_CONTEXT})
        alias = next(row for row in valid["declarations"] if "sdk-targets" in row)
        for surface in alias["sdk-targets"].values():
            surface["pointer-methods"] = surface["pointer-methods"] + ["MarshalJSON() ([]byte, error)"]
        changes = refresh.check_sdk_api(baseline, valid, **identity)
        self.assertEqual(len(changes), len(alias["sdk-targets"]), "FAIL sdk-disposition surface diff not reported")
        candidate = copy.deepcopy(valid)
        row = next(row for row in candidate["declarations"] if row["name"] == alias["name"])
        row["signature"] = "type " + alias["name"] + " struct{}"
        del row["sdk-targets"]
        with self.assertRaisesRegex(ValueError, "disposition changed", msg="FAIL sdk-disposition accepted") as failure:
            refresh.check_sdk_api(baseline, candidate, **identity)
        print(f"CONTROL refresh-sdk-disposition: FAIL {failure.exception}")


if __name__ == "__main__":
    unittest.main()
