import base64
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from proposal import Commit, GitHub, Proposal, latest_stable, plan_release, reconcile, run


BOOTSTRAP = "0.1.0\n"
CHANGELOG = "# Changelog\n\n## Unreleased\n\n- Existing pending note.\n\n## 0.1.0 - 2026-08-25\n\n- Seeded note.\n"
DAY = "2026-08-28"


def change(message, oid="a", day=DAY):
    return Commit(oid * 40, day, message)


def release(tag, *, draft=False, prerelease=False, complete=True):
    return {"tag_name": tag, "draft": draft, "prerelease": prerelease,
            "published_at": None if draft else DAY,
            "assets": [{"name": "release.json", "state": "uploaded" if complete else "new"}]}


class VersionTests(unittest.TestCase):
    def test_first_release_keeps_both_bootstrap_note_sets_without_duplicate_heading(self):
        plan = plan_release(None, [change("fix: prevent startup loop")], BOOTSTRAP, CHANGELOG)
        self.assertEqual(plan.version, "0.1.0")
        self.assertEqual(set(plan.files), {"CHANGELOG.md"})
        notes = plan.files["CHANGELOG.md"]
        self.assertEqual(notes.count("## 0.1.0 - "), 1)
        self.assertIn("## Unreleased\n\n## 0.1.0 - 2026-08-28", notes)
        self.assertIn("- Existing pending note.\n\n- Seeded note.", notes)
        self.assertIn("- prevent startup loop (aaaaaaa)", notes)

    def test_highest_conventional_bump_and_breaking_before_one(self):
        for baseline, messages, want in (
            ((1, 2, 3), ["fix(api): retain errors"], "1.2.4"),
            ((1, 2, 3), ["fix(api): retain errors", "feat: add sort"], "1.3.0"),
            ((0, 2, 3), ["feat: add sort", "chore(cli)!: drop legacy flags"], "1.0.0"),
            ((1, 2, 3), ["docs: describe rename\n\nBREAKING CHANGE: old keys are gone"], "2.0.0"),
            (None, ["fix!: drop legacy defaults"], "1.0.0"),
        ):
            with self.subTest(messages=messages):
                plan = plan_release(baseline, map(change, messages), BOOTSTRAP, CHANGELOG)
                self.assertEqual(plan.version, want)
                self.assertIn("## 0.1.0 - 2026-08-25\n\n- Seeded note.", plan.files["CHANGELOG.md"])

    def test_docs_and_chores_without_breaking_footer_do_not_open_release(self):
        commits = [change("docs: describe upgrades\n\n```text\nBREAKING CHANGE: an example\n```"),
                   change("chore: refresh linters\nBREAKING CHANGE: no separating blank line")]
        self.assertIsNone(plan_release(None, commits, BOOTSTRAP, CHANGELOG))

    def test_release_as_correction_wins_and_survives_unrelated_push(self):
        feat = change("feat: enable sorting")
        first = change("chore: propose a different version\n\nRelease-As: 1.7.0", "b")
        correction = change("chore: correct version\n\nRelease-As: 1.2.4\n\nRefs: #12", "c")
        commits = [correction, first, feat]
        baseline = (1, 2, 3)
        corrected = plan_release(baseline, commits, BOOTSTRAP, CHANGELOG)
        self.assertEqual(corrected.version, "1.2.4")
        self.assertEqual(corrected, plan_release(baseline, [change("docs: explain sorting", "d", "2026-08-29"), *commits],
                                                 BOOTSTRAP, CHANGELOG))
        for invalid in ("1.2.3", "1.2.2", "1.2.4-rc.1", "01.2.4"):
            with self.subTest(invalid=invalid), self.assertRaises(ValueError):
                plan_release(baseline, [change(f"chore: correct version\n\nRelease-As: {invalid}"), feat],
                             BOOTSTRAP, CHANGELOG)

    def test_only_complete_stables_count_and_order_is_numeric(self):
        self.assertEqual(latest_stable([
            release("v2.0.0", draft=True), release("v1.19.0", prerelease=True),
            release("v1.14.0", complete=False), release("v1.10.0"), release("v1.9.9"),
        ]), (1, 10, 0))


class LocalRemote:
    repo = "example/project"
    actor = {"login": "github-actions[bot]", "id": 41898282, "type": "Bot"}

    def __init__(self, git):
        self.git = git
        self.main = None
        self.head = None
        self.pulls = []
        self.published = []
        self.retired = set()
        self.objects = {}
        self.writes = []

    def refs(self):
        return self.main, self.head

    def releases(self):
        return self.published

    def retired_tag(self, tag, merge=None):
        return tag in self.retired

    def pull_requests(self):
        return self.pulls

    def stage(self, source):
        self.writes.append(("stage", source))
        self.staged = {"oid": source}

    def commit(self, source, plan):
        if source != self.staged["oid"]:
            raise AssertionError("server rejected expected head")
        oid = str(1 + len(self.objects)) * 40
        self.staged = {"oid": oid, "messageHeadline": plan.title, "parents": {"nodes": [{"oid": source}]},
                       "signature": {"isValid": True, "wasSignedByGitHub": True}}
        files = [{"filename": name, "status": "modified", "sha": self.git("hash-object", "--stdin", input=content).strip()}
                 for name, content in plan.files.items()]
        self.objects[oid] = {"author": self.actor, "files": files}
        self.writes.append(("commit", source, plan))
        return self.staged

    def install(self, previous, signed):
        self.writes.append(("install", previous, signed))
        self.head = self.staged
        for pull in self.pulls:
            if pull["state"] == "open":
                pull["head"]["sha"] = signed

    def commit_info(self, oid):
        return self.objects[oid]

    def open_pull(self, plan):
        self.writes.append(("open", plan.title))
        pull = {"number": 42 + len(self.pulls), "user": self.actor, "title": plan.title, "state": "open", "merged_at": None,
                "base": {"ref": "main"}, "head": {"repo": {"full_name": self.repo},
                                                  "ref": "release/next", "sha": self.head["oid"]}}
        self.pulls.append(pull)
        return pull

    def retitle_pull(self, number, plan):
        self.writes.append(("title", number, plan.title))
        next(pull for pull in self.pulls if pull["number"] == number)["title"] = plan.title


class ReconciliationTests(unittest.TestCase):
    def setUp(self):
        fixture = tempfile.TemporaryDirectory()
        self.addCleanup(fixture.cleanup)
        self.root = Path(fixture.name)
        self.git("init", "--initial-branch=main")
        (self.root / "VERSION").write_text(BOOTSTRAP, encoding="utf-8")
        (self.root / "CHANGELOG.md").write_text(CHANGELOG, encoding="utf-8")
        self.git("add", "VERSION", "CHANGELOG.md")
        self.remote = LocalRemote(self.git)
        self.initial = self.merge("chore: initialize")
        patcher = patch("proposal.run", side_effect=self.fixture_run)
        self.addCleanup(patcher.stop)
        patcher.start()

    def fixture_run(self, executable, *args, **kwargs):
        if executable != "git":
            raise AssertionError("fixture must not contact GitHub")
        return run("git", "-C", str(self.root), "-c", "user.name=Local Fixture", "-c", "user.email=test@example.invalid",
                   "-c", "core.hooksPath=/dev/null", *args, **kwargs)

    def git(self, *args, **kwargs):
        return self.fixture_run("git", *args, **kwargs).stdout

    def merge(self, message):
        self.git("commit", "--allow-empty", "--no-gpg-sign", "-m", message)
        self.remote.main = self.git("rev-parse", "HEAD").strip()
        return self.remote.main

    def test_refresh_reparents_same_pr_on_docs_push_and_retry_keeps_reviewable_head(self):
        source = self.merge("feat: add native inventory")
        reconcile(self.remote, source)
        first_head = self.remote.head["oid"]
        first_plan = self.remote.writes[1][2]
        reconcile(self.remote, source)
        self.assertEqual([op[0] for op in self.remote.writes], ["stage", "commit", "install", "open"])

        docs = self.merge("docs: explain native inventory")
        reconcile(self.remote, docs)
        self.assertEqual(self.remote.writes[4:], [
            ("stage", docs), ("commit", docs, first_plan), ("install", first_head, self.remote.head["oid"]),
        ])
        self.assertNotEqual(first_head, self.remote.head["oid"])
        self.assertEqual(self.remote.pulls[0]["number"], 42)

        corrected = self.merge("chore: correct the release version\n\nRelease-As: 0.1.1")
        reconcile(self.remote, corrected)
        self.assertEqual(self.remote.writes[-1], ("title", 42, "chore(release): v0.1.1"))
        self.assertEqual(len(self.remote.pulls), 1)

    def test_first_merged_release_blocks_new_proposal_until_complete(self):
        feature = self.merge("feat: add inventory")
        reconcile(self.remote, feature)
        plan = self.remote.writes[1][2]
        (self.root / "CHANGELOG.md").write_text(plan.files["CHANGELOG.md"], encoding="utf-8")
        self.git("add", "CHANGELOG.md")
        merged = self.merge(plan.title)
        self.remote.pulls[0].update(state="closed", merged_at=DAY, merge_commit_sha=merged)
        self.git("tag", "-a", "v0.1.0", "-m", "release")
        fix = self.merge("fix: correct inventory count")
        self.remote.published = [release("v0.1.0", draft=True)]
        self.remote.writes.clear()
        self.assertIn("waiting for complete publication", reconcile(self.remote, fix))
        self.assertEqual(self.remote.writes, [])

        self.remote.published = [release("v0.1.0")]
        self.remote.head = None  # GitHub automatic deletion after merge.
        self.assertIn("v0.1.1", reconcile(self.remote, fix))
        released_changelog = self.remote.writes[1][2].files["CHANGELOG.md"]
        self.assertIn("correct inventory count", released_changelog)
        self.assertEqual(released_changelog.count("add inventory"), 1)

    def merge_proposal(self, plan):
        for name, contents in plan.files.items():
            (self.root / name).write_text(contents, encoding="utf-8")
        self.git("add", *plan.files)
        source = self.merge(plan.title)
        pull = next(pull for pull in self.remote.pulls if pull["state"] == "open")
        pull.update(state="closed", merged_at=DAY, merge_commit_sha=source)

    def test_retired_unpublished_release_opens_next_version_once(self):
        feature = self.merge("feat: add inventory\n\nRelease-As: 0.1.0")
        reconcile(self.remote, feature)
        self.merge_proposal(self.remote.writes[1][2])
        fix = self.merge("fix: correct inventory count")
        self.remote.writes.clear()
        self.assertIn("waiting for complete publication", reconcile(self.remote, fix))
        self.assertEqual(self.remote.writes, [])

        self.remote.retired.add("v0.1.0")
        self.assertIn("v0.1.1", reconcile(self.remote, fix))
        replacement = self.remote.writes[1][2]
        self.assertIn("Supersedes unpublished v0.1.0.", replacement.files["CHANGELOG.md"])
        self.assertIn("correct inventory count", replacement.files["CHANGELOG.md"])
        self.assertEqual(self.remote.pulls[0]["state"], "closed")
        self.assertEqual(self.remote.pulls[1]["title"], "chore(release): v0.1.1")
        self.assertEqual(self.remote.pulls[1]["user"], self.remote.actor)
        writes = list(self.remote.writes)
        reconcile(self.remote, fix)
        self.assertEqual(writes, self.remote.writes)

        self.merge_proposal(replacement)
        newer = self.merge("fix: handle empty inventory")
        self.assertIn("waiting for complete publication", reconcile(self.remote, newer))
        self.assertEqual(writes, self.remote.writes)

    def test_retirement_refuses_to_propose_the_same_version_again(self):
        source = self.merge("feat: add inventory")
        reconcile(self.remote, source)
        self.merge_proposal(self.remote.writes[1][2])
        self.remote.retired.add("v0.1.0")
        self.remote.writes.clear()
        fix = self.merge("fix: correct inventory count\n\nRelease-As: 0.1.0")
        with self.assertRaisesRegex(ValueError, "must exceed"):
            reconcile(self.remote, fix)
        self.assertEqual(self.remote.writes, [])

    def test_merged_release_is_not_superseded_on_its_own_merge_commit(self):
        feature = self.merge("feat: add inventory")
        reconcile(self.remote, feature)
        self.merge_proposal(self.remote.writes[1][2])
        self.remote.retired.add("v0.1.0")
        self.remote.writes.clear()
        self.assertIn("waiting for complete publication", reconcile(self.remote, self.remote.main))
        self.assertEqual(self.remote.writes, [])

    def test_retirement_refuses_an_existing_release_record(self):
        source = self.merge("feat: add inventory")
        reconcile(self.remote, source)
        self.merge_proposal(self.remote.writes[1][2])
        fix = self.merge("fix: correct inventory count")
        self.remote.retired.add("v0.1.0")
        self.remote.writes.clear()
        for record in (release("v0.1.0", draft=True), release("v0.1.0", complete=False)):
            with self.subTest(record=record):
                self.remote.published = [record]
                self.assertIn("waiting for complete publication", reconcile(self.remote, fix))
                self.assertEqual(self.remote.writes, [])

    def test_version_stamp_blocks_release_when_pr_record_is_unavailable(self):
        (self.root / "VERSION").write_text("0.2.0\n", encoding="utf-8")
        self.git("add", "VERSION")
        source = self.merge("fix: any ordinary change after release merge")
        self.assertIn("waiting for complete publication", reconcile(self.remote, source))
        self.assertEqual(self.remote.writes, [])

    def test_nonrelease_push_leaves_branch_and_pr_absent(self):
        docs = self.merge("docs: explain setup")
        self.assertEqual(reconcile(self.remote, docs), "No releasable changes.")
        self.assertEqual(self.remote.writes, [])

    def test_unowned_branch_is_not_overwritten(self):
        source = self.merge("feat: add inventory")
        foreign = self.git("commit-tree", f"{self.initial}^{{tree}}", "-p", self.initial,
                           "-m", "human commit on release branch").strip()
        self.remote.head = {"oid": foreign}
        with self.assertRaisesRegex(ValueError, "not owned by the release bot"):
            reconcile(self.remote, source)
        self.assertEqual(self.remote.writes, [])

    def test_changed_refs_fail_before_bot_branch_mutation(self):
        stale = self.merge("feat: add inventory")
        current = self.merge("docs: explain inventory")
        with patch.object(self.remote, "refs", side_effect=[(stale, None), (current, None)]):
            with self.assertRaisesRegex(ValueError, "moved during proposal"):
                reconcile(self.remote, stale)
        self.assertEqual(self.remote.writes, [])


class GitHubContractTests(unittest.TestCase):
    def test_retired_tag_requires_an_exact_active_creation_block_and_absent_ref(self):
        remote = GitHub("example/project")
        tag = "v0.1.0"
        ref = f"refs/tags/{tag}"
        rule = {"id": 7, "name": f"Retire unpublished {tag}", "target": "tag", "enforcement": "active",
                "current_user_can_bypass": "never", "conditions": {"ref_name": {"include": [ref], "exclude": []}},
                "rules": [{"type": "creation"}]}
        for detail, refs, expected in (
            (rule, [], True),
            (rule, [{"ref": ref + "-other"}], True),
            (rule, [{"ref": ref}], False),
            ({**rule, "enforcement": "evaluate"}, [], False),
            ({**rule, "current_user_can_bypass": "always"}, [], False),
            ({**rule, "bypass_actors": [{"actor_type": "Integration"}]}, [], False),
            ({**rule, "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}}}, [], False),
            ({**rule, "rules": [{"type": "deletion"}]}, [], False),
        ):
            with self.subTest(detail=detail, refs=refs), patch.object(remote, "api", side_effect=[[rule], detail, refs]):
                self.assertEqual(remote.retired_tag(tag), expected)

    def test_retired_tag_deletes_stopped_failed_publication_runs(self):
        remote = GitHub("example/project")
        merge = "c" * 40
        for conclusion in ("success", "neutral"):
            with self.subTest(conclusion=conclusion), patch.object(
                remote, "api", side_effect=[[], []]
            ), patch.object(remote, "retirement_marker", return_value=None), patch.object(
                remote, "publish_runs", return_value=[
                    {"id": 9, "status": "completed", "conclusion": conclusion}
                ]
            ):
                self.assertFalse(remote.retired_tag("v0.1.2", merge))
        failed = [{"id": 9, "status": "completed", "conclusion": "failure"}]
        with patch.object(remote, "api", side_effect=[[], [], None]) as api, patch.object(
            remote, "retirement_marker", return_value=None
        ), patch.object(remote, "create_retirement_marker") as marker, patch.object(
            remote, "publish_runs", side_effect=[failed, failed, []]
        ):
            self.assertTrue(remote.retired_tag("v0.1.2", merge))
            marker.assert_called_once_with("v0.1.2", merge)
            api.assert_any_call("repos/example/project/actions/runs/9", method="DELETE")
        with patch.object(remote, "api", side_effect=[[], []]), patch.object(
            remote, "retirement_marker", return_value=None
        ), patch.object(remote, "publish_runs", return_value=[{"id": 9, "status": "in_progress"}]):
            self.assertFalse(remote.retired_tag("v0.1.2", merge))

    def test_retirement_marker_makes_deletion_idempotent_after_race(self):
        remote = GitHub("example/project")
        merge = "c" * 40
        with patch.object(remote, "api", side_effect=[[], []]) as api, patch.object(
            remote, "retirement_marker", return_value=merge
        ), patch.object(remote, "publish_runs", return_value=[]):
            self.assertTrue(remote.retired_tag("v0.1.2", merge))
            self.assertEqual(api.call_count, 2)
        with patch.object(remote, "api", side_effect=[[], []]), patch.object(
            remote, "retirement_marker", return_value="d" * 40
        ), patch.object(remote, "publish_runs") as runs:
            self.assertFalse(remote.retired_tag("v0.1.2", merge))
            runs.assert_not_called()

    def test_publish_runs_flattens_workflow_run_pages(self):
        remote = GitHub("example/project")
        output = '[{"workflow_runs":[{"id":1}]},{"workflow_runs":[{"id":2}]}]'
        with patch("proposal.run") as run:
            run.return_value.stdout = output
            self.assertEqual([row["id"] for row in remote.publish_runs("c" * 40)], [1, 2])
            self.assertTrue(any("workflows/publish-release.yml/runs" in arg for arg in run.call_args.args))

    def test_install_is_leased_and_uses_the_verified_staging_commit(self):
        remote = GitHub("example/project")
        signed, previous = "a" * 40, "b" * 40
        with patch("proposal.git", side_effect=["", signed, ""]) as git:
            remote.install(previous, signed)
            self.assertEqual(git.call_args_list[-1].args, (
                "-c", "push.followTags=false", "push", f"--force-with-lease=refs/heads/release/next:{previous}",
                "https://github.com/example/project.git", f"{signed}:refs/heads/release/next",
            ))

    def test_signed_commit_mutation_uses_exact_parent_and_proposed_bytes(self):
        remote = GitHub("example/project")
        source = "a" * 40
        plan = Proposal("0.1.1", {"VERSION": "0.1.1\n", "CHANGELOG.md": "# Changelog\n\n- café\n"})
        with patch.object(remote, "graphql", return_value={"createCommitOnBranch": {"commit": {}}}) as gql:
            remote.commit(source, plan)
        query, variables = gql.call_args.args
        inputs = variables["input"]
        self.assertIn("createCommitOnBranch", query)
        self.assertEqual(inputs["expectedHeadOid"], source)
        self.assertEqual(inputs["branch"], {"repositoryNameWithOwner": "example/project", "branchName": "release/prepare"})
        self.assertEqual({a["path"]: base64.b64decode(a["contents"]).decode("utf-8")
                          for a in inputs["fileChanges"]["additions"]}, plan.files)


if __name__ == "__main__":
    unittest.main()
