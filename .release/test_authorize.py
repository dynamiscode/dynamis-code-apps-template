import copy
from pathlib import Path
import subprocess
import tempfile
import unittest

from authorize import authorize, checkout_profile, release_services, require_checks


class ReleaseAuthorizationTests(unittest.TestCase):
    def setUp(self):
        self.repo = "acme/example"
        self.sha = "a" * 40
        self.head = "b" * 40
        actor = {"type": "Bot", "login": "github-actions[bot]", "id": 41898282}
        self.pull = {
            "merged": True, "merge_commit_sha": self.sha, "merged_at": "2026-01-02T01:00:00Z",
            "base": {"ref": "main", "repo": {"full_name": self.repo}},
            "head": {"sha": self.head, "ref": "release/next", "repo": {"full_name": self.repo}},
            "user": actor.copy(),
        }
        self.commit = {"sha": self.head, "author": actor.copy(), "commit": {"verification": {"verified": True}}}
        self.review = {"id": 1, "user": {"id": 12, "type": "User"}, "commit_id": self.head,
                       "state": "APPROVED", "submitted_at": "2026-01-02T00:00:00Z"}

    def check(self, reviews=None, head_version="1.5.0"):
        authorize(self.pull, self.commit, [self.review] if reviews is None else reviews,
                  self.repo, self.sha, 12, "1.5.0", head_version)

    def test_approves_only_exact_pr_merge_and_version(self):
        self.check()
        with self.assertRaises(ValueError):
            self.check(head_version="1.4.3")
        self.pull["merge_commit_sha"] = "c" * 40
        with self.assertRaises(ValueError):
            self.check()

    def test_rejects_untrusted_pr_authors_heads_and_reviewers(self):
        pull = copy.deepcopy(self.pull)
        self.pull["user"]["type"] = "User"
        with self.assertRaises(ValueError):
            self.check()
        self.pull = pull
        self.commit["commit"]["verification"]["verified"] = False
        with self.assertRaises(ValueError):
            self.check()
        self.commit["commit"]["verification"]["verified"] = True
        self.review["user"]["id"] = 13
        with self.assertRaises(ValueError):
            self.check()

    def test_rejects_dependabot_update_as_release(self):
        pull = copy.deepcopy(self.pull)
        pull["user"] = {"type": "Bot", "login": "dependabot[bot]", "id": 49699333}
        pull["head"]["ref"] = "dependabot/go_modules/example"
        with self.assertRaises(ValueError):
            authorize(pull, self.commit, [self.review], self.repo, self.sha, 12, "1.5.0", "1.5.0")

    def test_requires_builtin_actions_account_for_both_pr_and_signed_head(self):
        for actor in (self.pull["user"], self.commit["author"]):
            with self.subTest(actor=actor):
                actor["id"] = 99
                with self.assertRaisesRegex(ValueError, "signed bot head is not authorized"):
                    self.check()
                actor["id"] = 41898282

    def test_rejects_missing_stale_late_or_dismissed_approval(self):
        cases = [[], [dict(self.review, commit_id="c" * 40)],
                 [dict(self.review, submitted_at="2026-01-03T00:00:00Z")],
                 [self.review, dict(self.review, id=2, state="DISMISSED")]]
        for reviews in cases:
            with self.subTest(reviews=reviews), self.assertRaises(ValueError):
                self.check(reviews)

    def test_critical_checks_must_be_present_and_successful(self):
        expected = {"container"}
        for status, conclusion in [("in_progress", None), ("completed", "skipped"), ("completed", "failure")]:
            with self.subTest(status=status, conclusion=conclusion), self.assertRaises(ValueError):
                require_checks([{"name": "container", "status": status, "conclusion": conclusion}], expected)
        with self.assertRaises(ValueError):
            require_checks([], expected)
        require_checks([{"name": "container", "status": "completed", "conclusion": "success"}], expected)


class ReleaseProfileTests(unittest.TestCase):
    def test_services_follow_the_authorized_commit_not_the_working_tree(self):
        backend = {"role": "backend", "file": "Dockerfile", "context": ".", "suffix": ""}
        frontend = {"role": "frontend", "file": "frontend/Dockerfile", "context": "frontend", "suffix": "-frontend"}
        worker = {"role": "assistant-worker", "file": "Dockerfile.assistant-worker",
                  "context": ".", "suffix": "-assistant-worker"}
        app_services = [
            dict(backend, file="Dockerfile.backend"),
            dict(frontend, file="Dockerfile.frontend", context="."),
            {"role": "edge", "file": "Dockerfile.edge", "context": ".", "suffix": "-edge"},
        ]
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)

            def git(*args):
                return subprocess.check_output([
                    "git", "-C", temp, "-c", "user.name=Release Test", "-c", "user.email=release@example.test",
                    "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", *args,
                ], text=True).strip()

            def commit():
                git("commit", "--quiet", "--allow-empty", "-m", "Test release profile")
                return git("rev-parse", "HEAD")

            git("init", "--quiet")
            template = commit()
            marker = root / ".release/include-assistant-worker"
            marker.parent.mkdir()
            marker.touch()
            self.assertEqual(release_services(*checkout_profile(root, template)), [backend, frontend])
            git("add", ".release/include-assistant-worker")
            template_worker = commit()

            manifest = root / "capabilities/manifest.json"
            manifest.parent.mkdir()
            manifest.write_text('["Core", "Identity"]', encoding="utf-8")
            git("add", "capabilities/manifest.json")
            app = commit()
            manifest.write_text('["Core", "Identity", "AI"]', encoding="utf-8")
            git("add", "capabilities/manifest.json")
            app_worker = commit()

            for sha, expected in (
                (template, [backend, frontend]),
                (template_worker, [backend, frontend, worker]),
                (app, app_services),
                (app_worker, app_services + [worker]),
            ):
                with self.subTest(sha=sha):
                    self.assertEqual(release_services(*checkout_profile(root, sha)), expected)


if __name__ == "__main__":
    unittest.main()
