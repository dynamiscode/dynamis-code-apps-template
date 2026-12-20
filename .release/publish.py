#!/usr/bin/env python3
"""Stage a merge-authorized release and promote its exact image set."""

import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

from authorize import ASSISTANT_WORKER, checkout_profile, release_services


STABLE = re.compile(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
SHA = re.compile(r"[0-9a-f]{40}")
DIGEST = re.compile(r"sha256:[0-9a-f]{64}")
REPOSITORY = re.compile(r"[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+")
ISSUER = "https://token.actions.githubusercontent.com"
MAIN = "refs/heads/main"
WORKFLOW = ".github/workflows/publish-release.yml"
ARCHIVE = "release-assets.tar.gz"
SIGNATURE = ".sigstore.json"
CHECKSUMS = "SHA256SUMS"
MANIFEST = "release.json"
MARKER = "<!-- release-automation:v1 "


class Conflict(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise Conflict(message)


def version_key(version):
    require(isinstance(version, str) and len(version) < 128 and STABLE.fullmatch(version),
            f"expected bare stable SemVer within the OCI tag limit: {version!r}")
    return tuple(map(int, version.split(".")))


def digest(path):
    with path.open("rb") as stream:
        return "sha256:" + hashlib.file_digest(stream, "sha256").hexdigest()


def unique_pairs(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs), "JSON contains duplicate keys")
    return result


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=unique_pairs)


@dataclass(frozen=True)
class Release:
    repo: str
    version: str
    source: str
    run_id: str
    attempt: str
    app: bool
    appctl: bool
    worker: bool

    def __post_init__(self):
        require(REPOSITORY.fullmatch(self.repo) and not self.repo.endswith(("/.", "/..")),
                "invalid GITHUB_REPOSITORY")
        version_key(self.version)
        require(SHA.fullmatch(self.source), "invalid GITHUB_SHA")
        require(all(re.fullmatch(r"[1-9][0-9]*", value) for value in (self.run_id, self.attempt)),
                "invalid GITHUB_RUN_ID or GITHUB_RUN_ATTEMPT")

    @property
    def tag(self):
        return f"v{self.version}"

    @property
    def image_repos(self):
        return self.image_repos_for(self.worker)

    def image_repos_for(self, worker):
        base = f"ghcr.io/{self.repo.lower()}"
        return {service["role"]: base + service["suffix"] for service in release_services(self.app, worker)}

    @property
    def assets(self):
        commands = ("server", "appctl") if self.appctl else ("server",)
        return {CHECKSUMS, MANIFEST, "release.spdx.json"} | {
            f"{command}_{system}_{architecture}"
            for command in commands
            for system in ("linux", "darwin")
            for architecture in ("amd64", "arm64")
        }

    @property
    def asset_names(self):
        return self.assets | {name + SIGNATURE for name in self.assets}

    @property
    def notes(self):
        return (f"{MARKER}{self.source} {self.run_id} {self.attempt} -->\n\n"
                f"Release {self.tag} from `{self.source}`.")

    def owns_empty_draft(self, body):
        return re.fullmatch(re.escape(f"{MARKER}{self.source} ") + r"[1-9][0-9]* [1-9][0-9]* -->",
                            (body or "").split("\n", 1)[0]) is not None

    def validate_images(self, images, *, historical=False):
        require(isinstance(images, dict), "release images must be an object")
        repos = self.image_repos_for(ASSISTANT_WORKER in images if historical else self.worker)
        require(images.keys() == repos.keys(), f"expected image roles: {', '.join(repos)}")
        for role, repo in repos.items():
            ref = images[role]
            require(isinstance(ref, str) and ref.startswith(repo + "@") and
                    DIGEST.fullmatch(ref[len(repo) + 1:]), f"invalid exact {role} image reference")
        return images


def verify_assets(directory, release, tag, source, remote, provenance, *, fetch_bundles=False, historical=False):
    entries = {entry.name: entry for entry in directory.iterdir()}
    require(entries.keys() == release.asset_names, "release asset set differs from expected binaries and metadata")
    require(all(entry.is_file() and not entry.is_symlink() for entry in entries.values()),
            "release assets must be regular files")
    manifest = read_json(entries[MANIFEST])
    require(isinstance(manifest, dict) and manifest.keys() == {"version", "source_sha", "images"}
            and manifest["version"] == tag[1:] and manifest["source_sha"] == source,
            f"release manifest does not match {tag} at {source}")
    images = release.validate_images(manifest["images"], historical=historical)
    hashes = {name: digest(path) for name, path in entries.items()}
    expected = release.assets - {CHECKSUMS}
    recorded = set()
    for line in entries[CHECKSUMS].read_text(encoding="utf-8").splitlines():
        match = re.fullmatch(r"([0-9a-f]{64}) [ *]([A-Za-z0-9_.-]+)", line)
        require(match is not None, "invalid SHA256SUMS entry")
        checksum, name = match.groups()
        require(name in expected and name not in recorded and hashes[name] == f"sha256:{checksum}",
                f"unexpected, duplicate, or mismatched checksum: {name}")
        recorded.add(name)
    require(recorded == expected, "SHA256SUMS does not cover every unsigned asset except itself")
    for name in sorted(release.assets):
        asset = entries[name]
        bundle = provenance / (name + ".jsonl")
        if fetch_bundles:
            remote.download_provenance(asset, hashes[name], bundle)
        remote.verify_blob(asset, entries[name + SIGNATURE], bundle, source)
    return entries, hashes, images


def make_archive(path, entries, provenance, release):
    with tarfile.open(path, "w:gz", compresslevel=3) as archive:
        for name, entry in sorted(entries.items()):
            archive.add(entry, arcname=f"assets/{name}", recursive=False)
        for name in sorted(release.assets):
            bundle = name + ".jsonl"
            archive.add(provenance / bundle, arcname=f"provenance/{bundle}", recursive=False)


def unpack_archive(path, directory, release):
    expected = ({f"assets/{name}" for name in release.asset_names} |
                {f"provenance/{name}.jsonl" for name in release.assets})
    assets, provenance = directory / "assets", directory / "provenance"
    assets.mkdir()
    provenance.mkdir()
    with tarfile.open(path, "r|gz") as archive:
        for member in archive:
            require(member.name in expected and member.isfile(), f"unexpected archive entry: {member.name!r}")
            expected.remove(member.name)
            with archive.extractfile(member) as source, (directory / member.name).open("xb") as target:
                shutil.copyfileobj(source, target)
    require(not expected, "staged archive is missing release assets or provenance bundles")
    return assets, provenance


def run(*args, cwd=None, output=None):
    completed = subprocess.run(args, cwd=cwd, stdout=subprocess.PIPE if output is None else output,
                               stderr=subprocess.PIPE, check=False)
    if completed.returncode:
        raise Conflict(f"{args[0]} failed ({completed.returncode}): {completed.stderr.decode(errors='replace').strip()}")
    return completed.stdout


class GitHub:
    def __init__(self, release):
        self.release = release
        self.repo = release.repo
        self.identity = ("--certificate-identity", f"https://github.com/{self.repo}/{WORKFLOW}@{MAIN}",
                         "--certificate-oidc-issuer", ISSUER)

    def api(self, endpoint, *args):
        return json.loads(run("gh", "api", f"repos/{self.repo}/{endpoint}", *args))

    def list_pages(self, endpoint):
        return [row for page in self.api(f"{endpoint}?per_page=100", "--paginate", "--slurp") for row in page]

    def tag_source(self, tag):
        name = f"refs/tags/{tag}"
        matches = [ref for ref in self.api(f"git/matching-refs/tags/{tag}") if ref["ref"] == name]
        if not matches:
            return None
        ref = matches[0]["object"]
        require(len(matches) == 1 and ref["type"] == "tag" and SHA.fullmatch(ref["sha"]),
                f"remote {tag} is not an annotated tag")
        annotation = self.api(f"git/tags/{ref['sha']}")
        target = annotation["object"]
        require(annotation["tag"] == tag and target["type"] == "commit" and SHA.fullmatch(target["sha"]),
                f"remote {tag} does not directly annotate a commit")
        return target["sha"]

    def create_tag(self):
        release = self.release
        tag = self.api("git/tags", "--method", "POST", "-f", f"tag={release.tag}",
                       "-f", f"message=Release {release.tag}", "-f", f"object={release.source}",
                       "-f", "type=commit", "-f", "tagger[name]=github-actions[bot]",
                       "-f", "tagger[email]=41898282+github-actions[bot]@users.noreply.github.com")
        require(SHA.fullmatch(tag["sha"]) and tag["object"]["sha"] == release.source,
                "created annotation does not match release source")
        self.api("git/refs", "--method", "POST", "-f", f"ref=refs/tags/{release.tag}", "-f", f"sha={tag['sha']}")

    def records(self):
        return self.list_pages("releases")

    def assets(self, record):
        rows = self.list_pages(f"releases/{record['id']}/assets")
        assets = {asset["name"]: asset for asset in rows}
        require(len(assets) == len(rows), f"duplicate asset names for {record['tag_name']}")
        return assets

    def create_draft(self):
        release = self.release
        return self.api("releases", "--method", "POST", "-f", f"tag_name={release.tag}",
                        "-f", f"target_commitish={release.source}", "-f", f"name={release.tag}",
                        "-f", f"body={release.notes}", "-F", "draft=true", "-f", "make_latest=false")

    def publish_draft(self, record):
        return self.api(f"releases/{record['id']}", "--method", "PATCH", "-F", "draft=false",
                        "-f", "make_latest=false")

    def upload(self, paths):
        run("gh", "release", "upload", self.release.tag, "--repo", self.repo, *paths)

    def download(self, asset, target):
        with target.open("xb") as stream:
            run("gh", "api", f"repos/{self.repo}/releases/assets/{asset['id']}",
                "-H", "Accept: application/octet-stream", output=stream)

    def download_provenance(self, asset, checksum, bundle):
        with tempfile.TemporaryDirectory(dir=bundle.parent) as temp:
            run("gh", "attestation", "download", asset.resolve(), "--repo", self.repo,
                "--predicate-type", "https://slsa.dev/provenance/v1", cwd=temp)
            (Path(temp) / f"{checksum}.jsonl").rename(bundle)

    def verify_provenance(self, subject, source, *bundle):
        run("gh", "attestation", "verify", subject, "--repo", self.repo,
            "--signer-workflow", f"{self.repo}/{WORKFLOW}", "--source-ref", MAIN,
            "--source-digest", source, *bundle)

    def verify_blob(self, asset, signature, bundle, source):
        run("cosign", "verify-blob", "--bundle", signature, *self.identity, asset)
        self.verify_provenance(asset, source, "--bundle", bundle)

    def verify_image(self, reference, source):
        run("cosign", "verify", *self.identity, reference)
        self.verify_provenance(f"oci://{reference}", source, "--bundle-from-oci")

    def list_tags(self, repo):
        return set(run("crane", "ls", repo).decode().splitlines())

    def image_digest(self, repo, tag):
        result = run("crane", "digest", f"{repo}:{tag}").decode().strip()
        require(DIGEST.fullmatch(result), f"invalid registry digest for {repo}:{tag}")
        return result

    def set_image_tag(self, reference, tag):
        run("crane", "tag", reference, tag)


def check_registered(assets, hashes, *, complete):
    require(assets.keys() <= hashes.keys() and (not complete or assets.keys() == hashes.keys()),
            "unexpected or missing uploaded release assets")
    for name, asset in assets.items():
        require(asset["state"] == "uploaded" and asset["digest"] == hashes[name],
                f"uploaded release asset conflicts with staged data: {name}")


def recover(remote, release, record, assets, source, directory, *, historical=False):
    path = directory / ARCHIVE
    archive = assets[ARCHIVE]
    require(archive["state"] == "uploaded", f"staged archive upload is incomplete for {record['tag_name']}")
    remote.download(archive, path)
    archive_hash = digest(path)
    require(archive["digest"] == archive_hash, f"staged archive readback differs for {record['tag_name']}")
    data, provenance = unpack_archive(path, directory, release)
    files, hashes, images = verify_assets(data, release, record["tag_name"], source, remote, provenance,
                                         historical=historical)
    hashes[ARCHIVE] = archive_hash
    check_registered(assets, hashes, complete=not record["draft"])
    return files, hashes, images


def checked_versions(remote, release, records, directory, image_tags):
    verified = {}
    for row in records:
        tag = row["tag_name"]
        if row["draft"] or row["prerelease"] or not tag.startswith("v") or not STABLE.fullmatch(tag[1:]):
            continue
        # Legacy releases have no durable record and cannot authorize an alias.
        if not ((row.get("body") or "").startswith(MARKER) or
                any(asset["name"] == ARCHIVE for asset in row["assets"])):
            continue
        source = remote.tag_source(tag)
        require(row["published_at"] and source is not None and tag not in verified,
                f"missing published record, source, or unique tag for {tag}")
        assets = remote.assets(row)
        require(ARCHIVE in assets, f"published release has no durable archive: {tag}")
        with tempfile.TemporaryDirectory(dir=directory) as temp:
            _, _, images = recover(remote, release, row, assets, source, Path(temp), historical=True)
        for role, reference in images.items():
            repo, checksum = reference.split("@", 1)
            if role not in image_tags:
                image_tags[role] = remote.list_tags(repo)
            require(tag in image_tags[role] and remote.image_digest(repo, tag) == checksum,
                    f"published image version diverges for {repo}:{tag}")
            remote.verify_image(reference, source)
        verified[tag] = images
    return verified


def plan_aliases(remote, release, repos, verified, desired, image_tags):
    versions = {tag: version_key(tag[1:]) for tag in desired}
    major = versions[release.tag][0]
    majors = {tag for tag in desired if versions[tag][0] == major}
    updates = []
    for alias, eligible in (("latest", desired.keys()), (f"v{major}", majors)):
        for role, repo in repos.items():
            target = max((tag for tag in eligible if role in desired[tag]), key=versions.__getitem__)
            reference = desired[target][role]
            current = None
            if alias in image_tags[role]:
                current = remote.image_digest(repo, alias)
                require(any(verified[tag].get(role) == f"{repo}@{current}" for tag in eligible if tag in verified),
                        f"cannot verify current alias {repo}:{alias} against any eligible published release")
            if reference != f"{repo}@{current}":
                updates.append((repo, alias, current, reference))
    return updates


def current_digest(remote, repo, tag):
    return remote.image_digest(repo, tag) if tag in remote.list_tags(repo) else None


def promote(remote, release, dist, images, directory):
    tag = release.tag
    images = release.validate_images(images)
    records = remote.records()
    current = [record for record in records if record["tag_name"] == tag]
    require(len(current) <= 1, f"multiple GitHub release records for {tag}")
    record = current[0] if current else None
    source = remote.tag_source(tag)
    require(source in (None, release.source), f"existing version tag targets a different merge: {tag}")
    assets = remote.assets(record) if record else {}
    if record:
        require(source == release.source and not record["prerelease"] and
                (record["draft"] or record["published_at"]), f"conflicting GitHub release for {tag}")

    if ARCHIVE in assets:
        paths, hashes, recorded = recover(remote, release, record, assets, release.source, directory)
    else:
        require(not record or (record["draft"] and not assets and release.owns_empty_draft(record.get("body"))),
                f"existing release without an authoritative archive conflicts: {tag}")
        provenance = directory / "provenance"
        provenance.mkdir()
        paths, hashes, recorded = verify_assets(dist, release, tag, release.source, remote, provenance,
                                                fetch_bundles=True)
    require(recorded == images, f"release manifest differs from smoke-tested candidates for {tag}")

    repos = release.image_repos
    image_tags = {role: remote.list_tags(repo) for role, repo in repos.items()}
    for role, repo in repos.items():
        if tag in image_tags[role]:
            require(remote.image_digest(repo, tag) == images[role].split("@", 1)[1],
                    f"immutable image tag conflicts: {repo}:{tag}")
        elif record and not record["draft"]:
            raise Conflict(f"published release lacks immutable image tag: {repo}:{tag}")
        remote.verify_image(images[role], release.source)

    verified = checked_versions(remote, release, (row for row in records if row["tag_name"] != tag),
                                directory, image_tags)
    if record and not record["draft"]:
        verified[tag] = images
    desired = verified | {tag: images}
    # The proposed release cannot explain an existing alias until it is published.
    plan_aliases(remote, release, repos, verified, desired, image_tags)

    if ARCHIVE not in assets:
        archive = directory / ARCHIVE
        make_archive(archive, paths, provenance, release)
        hashes[ARCHIVE] = digest(archive)
    if source is None:
        remote.create_tag()
        require(remote.tag_source(tag) == release.source, f"source tag readback failed: {tag}")
    if record is None:
        record = remote.create_draft()
        require(record["tag_name"] == tag and record["draft"] and not record["prerelease"],
                f"GitHub did not create the requested draft: {tag}")
    if record["draft"]:
        if ARCHIVE not in assets:
            remote.upload([archive])
            assets = remote.assets(record)
            require(assets.keys() == {ARCHIVE}, f"unexpected release assets after archive staging: {tag}")
            check_registered(assets, hashes, complete=False)
            readback = directory / "readback.tar.gz"
            remote.download(assets[ARCHIVE], readback)
            require(digest(readback) == hashes[ARCHIVE], f"durable archive readback differs: {tag}")
        missing = paths.keys() - assets.keys()
        if missing:
            remote.upload([paths[name] for name in sorted(missing)])
        check_registered(remote.assets(record), hashes, complete=True)
        for role, repo in repos.items():
            expected = images[role].split("@", 1)[1]
            before = current_digest(remote, repo, tag)
            require(before in (None, expected), f"immutable image tag changed: {repo}:{tag}")
            if before is None:
                remote.set_image_tag(images[role], tag)
            require(remote.image_digest(repo, tag) == expected, f"image promotion changed digest: {repo}:{tag}")
        require(remote.tag_source(tag) == release.source, f"source tag changed before publishing: {tag}")
        check_registered(remote.assets(record), hashes, complete=True)
        record = remote.publish_draft(record)
        require(record["tag_name"] == tag and not record["draft"] and not record["prerelease"] and
                record["published_at"], f"GitHub release was not published: {tag}")

    image_tags = {role: remote.list_tags(repo) for role, repo in repos.items()}
    updates = plan_aliases(remote, release, repos, desired, desired, image_tags)
    for repo, alias, before, target in updates:
        require(current_digest(remote, repo, alias) == before, f"alias changed during publication: {repo}:{alias}")
        remote.set_image_tag(target, alias)
        require(remote.image_digest(repo, alias) == target.split("@", 1)[1],
                f"alias promotion changed digest: {repo}:{alias}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("candidates", type=Path)
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    try:
        require(bool(os.environ.get("GH_TOKEN")), "GH_TOKEN must be set")
        source = os.environ["GITHUB_SHA"]
        require(run("git", "rev-parse", "HEAD", cwd=root).decode().strip() == source,
                "expected the exact main push commit")
        app, worker = checkout_profile(root, source)
        release = Release(os.environ["GITHUB_REPOSITORY"], os.environ["RELEASE_VERSION"],
                          source, os.environ["GITHUB_RUN_ID"], os.environ["GITHUB_RUN_ATTEMPT"],
                          app=app, appctl=(root / "cmd/appctl").is_dir(), worker=worker)
        with tempfile.TemporaryDirectory(prefix="release-") as directory:
            promote(GitHub(release), release, args.dist, read_json(args.candidates), Path(directory))
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, tarfile.TarError) as error:
        sys.exit(f"Publication stopped: {error}")


if __name__ == "__main__":
    main()
