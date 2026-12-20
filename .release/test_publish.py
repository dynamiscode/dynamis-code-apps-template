from dataclasses import replace
import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from publish import ARCHIVE, CHECKSUMS, MANIFEST, SIGNATURE, Conflict, Release, promote


def sum256(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


class Remote:
    """In-memory GitHub and registry. No command in these scenarios can reach a remote."""

    def __init__(self):
        self.tags = {}
        self.releases = {}
        self.files = {}
        self.registry = {}
        self.candidates = {}
        self.writes = []
        self.downloads = []
        self.fail_image = None
        self.bad_readback = False
        self.bundle_requests = []

    def records(self):
        return [{**row, "assets": list(self.assets(row).values())} for row in self.releases.values()]

    def assets(self, row):
        return {name: {"id": (row["id"], name), "name": name, "state": "uploaded", "digest": sum256(data)}
                for name, data in self.files.get(row["id"], {}).items()}

    def tag_source(self, tag):
        return self.tags.get(tag)

    def create_tag(self):
        tag = self.release.tag
        if tag in self.tags:
            raise AssertionError("attempted to replace Git tag")
        self.writes.append(("git tag", tag))
        self.tags[tag] = self.release.source

    def create_draft(self):
        release = self.release
        self.writes.append(("draft", release.tag))
        if release.tag in self.releases:
            raise AssertionError("attempted to replace release")
        row = {"tag_name": release.tag, "id": release.tag, "draft": True, "prerelease": False,
               "body": release.notes}
        self.releases[release.tag] = row
        return dict(row)

    def publish_draft(self, row):
        tag = row["tag_name"]
        for repo in self.release.image_repos.values():
            if tag not in self.registry[repo]:
                raise AssertionError("published before immutable image set was complete")
        self.writes.append(("publish", tag))
        published = {**row, "draft": False, "published_at": "2026-01-01T00:00:00Z"}
        self.releases[tag] = published
        return dict(published)

    def upload(self, paths):
        tag = self.release.tag
        if not self.releases[tag]["draft"]:
            raise AssertionError("attempted to modify a published release")
        files = self.files.setdefault(tag, {})
        if any(path.name in files for path in paths):
            raise AssertionError("attempted to overwrite existing release asset")
        for path in paths:
            self.writes.append(("upload", path.name))
            files[path.name] = path.read_bytes()

    def download(self, asset, target):
        release, name = asset["id"]
        self.downloads.append((release, name))
        target.write_bytes(self.files[release][name] + (b"wrong bytes" if self.bad_readback else b""))

    def download_provenance(self, asset, checksum, bundle):
        self.bundle_requests.append(asset.name)
        bundle.write_text(f"{self.release.source} {checksum}\n", encoding="utf-8")

    def verify_blob(self, asset, signature, bundle, source):
        checksum = sum256(asset.read_bytes())
        if signature.read_text() != checksum or bundle.read_text() != f"{source} {checksum}\n":
            raise Conflict(f"invalid signature or provenance for {asset.name}")

    def verify_image(self, reference, source):
        if self.candidates[reference] != source:
            raise Conflict("invalid image provenance")

    def list_tags(self, repo):
        return set(self.registry[repo])

    def image_digest(self, repo, tag):
        return self.registry[repo][tag]

    def set_image_tag(self, reference, tag):
        if self.fail_image == (reference, tag):
            self.fail_image = None
            raise Conflict("interrupted image promotion")
        if tag == self.release.tag and (tag, ARCHIVE) not in self.downloads:
            raise AssertionError("promoted before durable archive readback")
        if tag != self.release.tag and self.releases[self.release.tag]["draft"]:
            raise AssertionError("moved alias before release was public")
        repo, checksum = reference.split("@", 1)
        self.writes.append(("image tag", f"{repo}:{tag}", checksum))
        self.registry[repo][tag] = checksum


class PromotionTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.remote = Remote()

    def prepare(self, version="1.2.3", source="a" * 40, *, app=False, worker=False):
        release = Release("owner/project", version, source, "7", "1", app=app, appctl=not app, worker=worker)
        images = {role: f"{repo}@{sum256((source + role).encode())}" for role, repo in release.image_repos.items()}
        self.remote.candidates.update((ref, source) for ref in images.values())
        for repo in release.image_repos.values():
            self.remote.registry.setdefault(repo, {})
        dist = self.root / version
        dist.mkdir(exist_ok=True)
        self.make_dist(dist, release, images)
        return release, dist, images

    def make_dist(self, dist, release, images, build="original"):
        for name in release.assets - {CHECKSUMS}:
            (dist / name).write_text(f"{name} {build}\n", encoding="utf-8")
        (dist / MANIFEST).write_text(json.dumps({"version": release.version, "source_sha": release.source,
                                                "images": images}) + "\n", encoding="utf-8")
        (dist / CHECKSUMS).write_text("".join(f"{sum256((dist / name).read_bytes())[7:]}  {name}\n"
                                               for name in sorted(release.assets - {CHECKSUMS})), encoding="utf-8")
        for name in release.assets:
            (dist / (name + SIGNATURE)).write_text(sum256((dist / name).read_bytes()), encoding="utf-8")

    def publish(self, release, dist, images):
        self.remote.release = release
        with tempfile.TemporaryDirectory(dir=self.root) as temp:
            promote(self.remote, release, dist, images, Path(temp))

    def test_retry_uses_the_staged_original_binaries_and_bundles(self):
        release, dist, images = self.prepare(app=True)
        self.remote.fail_image = (images["frontend"], release.tag)
        with self.assertRaisesRegex(Conflict, "interrupted image promotion"):
            self.publish(release, dist, images)
        self.assertTrue(self.remote.releases[release.tag]["draft"])
        previous = dict(self.remote.files[release.tag])
        self.assertIn(ARCHIVE, previous)
        self.assertNotIn("latest", self.remote.registry[release.image_repos["backend"]])
        release = replace(release, attempt="2")
        self.make_dist(dist, release, images, build="regenerated differs")
        self.remote.bundle_requests.clear()
        self.remote.writes.clear()
        self.publish(release, dist, images)
        self.assertFalse(self.remote.releases[release.tag]["draft"])
        self.assertEqual(self.remote.files[release.tag], previous)
        self.assertEqual(self.remote.bundle_requests, [])
        self.assertNotIn(("upload", ARCHIVE), self.remote.writes)
        for role, repo in release.image_repos.items():
            checksum = images[role].split("@", 1)[1]
            self.assertEqual(self.remote.registry[repo], {release.tag: checksum, "latest": checksum, "v1": checksum})
        self.remote.writes.clear()
        self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_immutable_image_conflict_prevents_all_writes(self):
        release, dist, images = self.prepare(app=True)
        self.remote.registry[release.image_repos["edge"]][release.tag] = "sha256:" + "f" * 64
        with self.assertRaisesRegex(Conflict, "immutable image tag conflicts"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_conflicting_git_tag_prevents_all_writes(self):
        release, dist, images = self.prepare()
        self.remote.tags[release.tag] = "b" * 40
        with self.assertRaisesRegex(Conflict, "different merge"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_foreign_empty_draft_prevents_all_writes(self):
        release, dist, images = self.prepare()
        self.remote.release = release
        self.remote.create_tag()
        self.remote.create_draft()
        self.remote.releases[release.tag]["body"] = "manual draft"
        self.remote.writes.clear()
        with self.assertRaisesRegex(Conflict, "without an authoritative archive"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_archive_readback_failure_leaves_draft_without_immutable_images(self):
        release, dist, images = self.prepare()
        self.remote.bad_readback = True
        with self.assertRaisesRegex(Conflict, "durable archive readback differs"):
            self.publish(release, dist, images)
        self.assertTrue(self.remote.releases[release.tag]["draft"])
        self.assertEqual(set(self.remote.files[release.tag]), {ARCHIVE})
        self.assertTrue(all(not tags for tags in self.remote.registry.values()))
        self.remote.bad_readback = False
        self.publish(release, dist, images)
        self.assertFalse(self.remote.releases[release.tag]["draft"])

    def test_corrupt_existing_asset_is_not_replaced(self):
        release, dist, images = self.prepare()
        self.remote.fail_image = (images["backend"], release.tag)
        with self.assertRaisesRegex(Conflict, "interrupted image promotion"):
            self.publish(release, dist, images)
        self.remote.files[release.tag][MANIFEST] = b"wrong manifest"
        self.remote.writes.clear()
        with self.assertRaisesRegex(Conflict, "uploaded release asset conflicts"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])
        self.assertTrue(self.remote.releases[release.tag]["draft"])
        self.assertEqual(self.remote.files[release.tag][MANIFEST], b"wrong manifest")

    def test_aliases_follow_numeric_order_across_major_lines(self):
        for version, source in (("1.10.0", "a"), ("2.0.0", "b"), ("1.9.9", "c"), ("1.11.0", "d")):
            release, dist, images = self.prepare(version, source * 40)
            self.publish(release, dist, images)
            for role, repo in release.image_repos.items():
                aliases = self.remote.registry[repo]
                latest = "a" if version == "1.10.0" else "b"
                major_one = "d" if version == "1.11.0" else "a"
                self.assertEqual(aliases["latest"], sum256(((latest * 40) + role).encode()))
                self.assertEqual(aliases["v1"], sum256(((major_one * 40) + role).encode()))

    def test_worker_aliases_stay_on_latest_worker_release_across_default_releases(self):
        self.publish(*self.prepare("1.2.3", "a" * 40, app=True))
        worker_release = self.prepare("1.2.4", "b" * 40, app=True, worker=True)
        self.publish(*worker_release)

        worker_repo = "ghcr.io/owner/project-assistant-worker"
        worker_checksum = worker_release[2]["assistant-worker"].split("@", 1)[1]
        self.assertEqual(self.remote.registry[worker_repo], {
            "v1.2.4": worker_checksum, "latest": worker_checksum, "v1": worker_checksum,
        })
        del self.remote.registry[worker_repo]["v1"]

        default_release, dist, images = self.prepare("1.2.5", "c" * 40, app=True)
        self.publish(default_release, dist, images)
        for role, repo in default_release.image_repos.items():
            checksum = images[role].split("@", 1)[1]
            self.assertEqual(self.remote.registry[repo]["latest"], checksum)
            self.assertEqual(self.remote.registry[repo]["v1"], checksum)
        self.assertEqual(self.remote.registry[worker_repo], {"v1.2.4": worker_checksum, "latest": worker_checksum})

        self.remote.writes.clear()
        self.publish(*worker_release)
        self.assertEqual(self.remote.writes, [("image tag", f"{worker_repo}:v1", worker_checksum)])

    def test_alias_to_unpublished_candidate_blocks_before_writes(self):
        release, dist, images = self.prepare()
        backend = release.image_repos["backend"]
        self.remote.registry[backend]["latest"] = images["backend"].split("@", 1)[1]
        with self.assertRaisesRegex(Conflict, "cannot verify current alias"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_major_alias_to_published_other_major_blocks_before_writes(self):
        release, dist, images = self.prepare("2.0.0", "a" * 40)
        self.publish(release, dist, images)
        backend = release.image_repos["backend"]
        self.remote.registry[backend]["v1"] = self.remote.registry[backend]["v2"]
        self.remote.writes.clear()
        release, dist, images = self.prepare("1.9.0", "b" * 40)
        with self.assertRaisesRegex(Conflict, "cannot verify current alias"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_candidate_ref_must_match_its_service_repository(self):
        release, dist, images = self.prepare(app=True)
        images["edge"] = images["backend"]
        self.make_dist(dist, release, images)
        with self.assertRaisesRegex(Conflict, "invalid exact edge image reference"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_invalid_signature_prevents_staging(self):
        release, dist, images = self.prepare()
        (dist / (MANIFEST + SIGNATURE)).write_text("invalid signature", encoding="utf-8")
        with self.assertRaisesRegex(Conflict, "invalid signature or provenance"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])

    def test_candidate_mismatch_on_retry_does_not_replace_the_archive(self):
        release, dist, images = self.prepare()
        self.remote.fail_image = (images["backend"], release.tag)
        with self.assertRaisesRegex(Conflict, "interrupted image promotion"):
            self.publish(release, dist, images)
        images["backend"] = release.image_repos["backend"] + "@sha256:" + "f" * 64
        self.make_dist(dist, release, images, build="different candidate")
        self.remote.writes.clear()
        with self.assertRaisesRegex(Conflict, "differs from smoke-tested candidates"):
            self.publish(release, dist, images)
        self.assertEqual(self.remote.writes, [])


    def test_retry_rejects_candidate_and_archived_role_mismatches(self):
        release, dist, images = self.prepare(app=True, worker=True)
        self.remote.fail_image = (images["assistant-worker"], release.tag)
        with self.assertRaisesRegex(Conflict, "interrupted image promotion"):
            self.publish(release, dist, images)
        before = dict(self.remote.files[release.tag])
        self.remote.writes.clear()

        missing_worker = {role: reference for role, reference in images.items() if role != "assistant-worker"}
        for retry, candidates in (
            (replace(release, attempt="2"), missing_worker),
            (replace(release, attempt="2", worker=False), missing_worker),
            (replace(release, attempt="2"), dict(images, unknown=images["assistant-worker"])),
        ):
            with self.subTest(worker=retry.worker, roles=candidates.keys()):
                with self.assertRaisesRegex(Conflict, "expected image roles"):
                    self.publish(retry, dist, candidates)
                self.assertEqual(self.remote.writes, [])
                self.assertEqual(self.remote.files[release.tag], before)


if __name__ == "__main__":
    unittest.main()
