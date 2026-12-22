import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from dependency_update import is_dependency_update, main


SHA = "a" * 40
WORKFLOWS = Path(__file__).resolve().parent.parent / ".github/workflows"


def dependabot_pull(**overrides):
    pull = {
        "merged_at": "2026-12-18T22:11:18Z",
        "merge_commit_sha": SHA,
        "user": {"login": "dependabot[bot]", "type": "Bot"},
        "head": {"ref": "dependabot/go_modules/go-minor-and-patch-123"},
    }
    pull.update(overrides)
    return pull


class DependencyUpdateTests(unittest.TestCase):
    def test_skips_only_merged_dependabot_updates_at_the_push_commit(self):
        self.assertTrue(is_dependency_update([dependabot_pull()], SHA))
        cases = [
            [dependabot_pull(merged_at=None)],
            [dependabot_pull(merge_commit_sha="b" * 40)],
            [dependabot_pull(user={"login": "renovate[bot]", "type": "Bot"})],
            [dependabot_pull(user={"login": "dependabot[bot]", "type": "User"})],
            [dependabot_pull(head={"ref": "release/next"})],
            [],
        ]
        for pulls in cases:
            with self.subTest(pulls=pulls):
                self.assertFalse(is_dependency_update(pulls, SHA))

    def test_cli_writes_skip_output(self):
        for pulls, expected in [([dependabot_pull()], "true"), ([], "false")]:
            with self.subTest(expected=expected), tempfile.TemporaryDirectory() as temp:
                output = Path(temp) / "output"
                output.write_text("", encoding="utf-8")
                env = {"GITHUB_REPOSITORY": "acme/example", "GITHUB_SHA": SHA, "GITHUB_OUTPUT": str(output)}
                with patch.dict(os.environ, env, clear=False), patch(
                    "dependency_update.subprocess.check_output", return_value=json.dumps([pulls])
                ) as check:
                    main()
                self.assertEqual(output.read_text(encoding="utf-8"), f"skip={expected}\n")
                check.assert_called_once_with(
                    ["gh", "api", "--paginate", "--slurp", f"repos/acme/example/commits/{SHA}/pulls?per_page=100"],
                    text=True,
                )

    def test_release_workflows_checkout_before_dependency_gate_and_skip_release_work(self):
        for name in ("propose-release.yml", "publish-release.yml"):
            text = (WORKFLOWS / name).read_text(encoding="utf-8")
            with self.subTest(workflow=name):
                checkout = text.index("actions/checkout@")
                gate = text.index("python3 .release/dependency_update.py")
                self.assertLess(checkout, gate)
                self.assertIn("id: dependencies", text)
                self.assertIn("steps.dependencies.outputs.skip != 'true'", text)
                self.assertNotIn("if: steps.dependencies.outputs.skip != 'true'\n        with:", text)
        propose = (WORKFLOWS / "propose-release.yml").read_text(encoding="utf-8")
        self.assertIn("python3 .release/proposal.py", propose)
        self.assertIn("if: steps.dependencies.outputs.skip != 'true'", propose)
        self.assertIn("branches: [main]", propose)
        self.assertIn("repository_dispatch:", propose)
        publish = (WORKFLOWS / "publish-release.yml").read_text(encoding="utf-8")
        self.assertLess(
            publish.index("python3 .release/dependency_update.py"),
            publish.index("python3 .release/authorize.py"),
        )
        self.assertIn("steps.dependencies.outputs.skip != 'true'", publish)


if __name__ == "__main__":
    unittest.main()
