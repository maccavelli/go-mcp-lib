"""Independent malformed metadata/API controls for the R5 review boundary."""

import copy
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import review_r5_generation as review

# The R5 installation commit: the last commit to write go.mod, tools/versions.json,
# schema/generation-profile.json and schema/sdk-map.json before 0020 (go.sum unchanged since d0da741).
# The candidate is read from it, not the working tree, so this stays a fixed record of R5 (0020 S25).
R5_INSTALLATION = "be8bbcf476a54a26c7affb1d7728a6808ec83740"


class R5ReviewTests(unittest.TestCase):
    def test_metadata_controls(self):
        root = Path(__file__).resolve().parent.parent
        names = ("go.mod", "go.sum", "tools/versions.json", "schema/generation-profile.json", "schema/sdk-map.json")
        originals = {name: review.original(root, name) for name in names}
        with tempfile.TemporaryDirectory(prefix="mcp-r5-review-") as directory:
            candidate = Path(directory)
            for name in names:
                path = candidate / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(subprocess.run(["git", "show", R5_INSTALLATION + ":" + name], cwd=root,
                                                capture_output=True, check=True).stdout)
            with patch.object(review, "original", side_effect=lambda _, name: originals[name]):
                baseline = review.reviewed_profile(candidate)
                self.assertEqual(baseline, json.loads((candidate / "schema/generation-profile.json").read_text()))
                for name in ("go.mod", "tools/versions.json", "schema/generation-profile.json", "schema/sdk-map.json"):
                    path = candidate / name
                    previous = path.read_bytes()
                    if name == "go.mod":
                        path.write_bytes(previous.replace(b"v0.4.3", b"v0.4.4"))
                    else:
                        data = json.loads(previous)
                        data["unreviewed"] = True
                        path.write_text(json.dumps(data))
                    with self.assertRaises(ValueError, msg="FAIL unreviewed metadata accepted: " + name) as failure:
                        review.reviewed_profile(candidate)
                    print("CONTROL FAIL", name, failure.exception)
                    path.write_bytes(previous)

    def test_api_controls(self):
        root = Path(__file__).resolve().parent.parent
        baseline = json.loads(review.original(root, "protocol/api.json"))
        valid = copy.deepcopy(baseline)
        valid["sdk-context-sha256"] = "1" * 64
        review.reviewed_api(baseline, valid)
        for case in ("context", "declaration", "SDK-version", "extra-key"):
            candidate = copy.deepcopy(valid)
            if case == "context":
                candidate["sdk-context-sha256"] = "invalid"
            elif case == "declaration":
                candidate["declarations"][0]["signature"] = "unreviewed signature"
            elif case == "SDK-version":
                candidate["sdk-version"] = "unreviewed"
            else:
                candidate["unreviewed"] = True
            with self.assertRaises(ValueError, msg="FAIL unreviewed API accepted: " + case) as failure:
                review.reviewed_api(baseline, candidate)
            print("CONTROL FAIL", case, failure.exception)


if __name__ == "__main__":
    unittest.main()
