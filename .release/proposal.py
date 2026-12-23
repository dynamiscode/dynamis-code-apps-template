"""Reconcile the bot's rolling release PR against the checked-out main tip."""

import base64
from dataclasses import dataclass
import json
import os
import re
import subprocess
import sys
from urllib.parse import urlencode

from authorize import is_release_bot


BRANCH = "release/next"
REF = f"refs/heads/{BRANCH}"
STAGING = "release/prepare"
STAGING_REF = f"refs/heads/{STAGING}"
RETIRED_PREFIX = "refs/heads/release-retired/"
BOOTSTRAP = (0, 1, 0)
SEMVER = r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"
OID = re.compile(r"[0-9a-f]{40}")
RELEASE_TITLE = re.compile(rf"chore\(release\): v{SEMVER}")
VERSION_HEADING = re.compile(rf"## {SEMVER}(?: - [0-9]{{4}}-[0-9]{{2}}-[0-9]{{2}})?")
HEADING = re.compile(r"^## [^\n]+\n?", re.MULTILINE)
CONVENTIONAL = re.compile(r"^([a-z]+)(?:\([^()\n]+\))?(!)?: (\S.*)$")
FOOTER = re.compile(r"^(?:BREAKING CHANGE|[A-Za-z0-9-]+)(?::(?:[ \t]|$)| #)")
REPOSITORY = re.compile(r"[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+")
REFS_QUERY = """
query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    main: ref(qualifiedName: "refs/heads/main") { target { oid } }
    release: ref(qualifiedName: "refs/heads/release/next") { target {
      oid
      ... on Commit {
        messageHeadline
        parents(first: 2) { nodes { oid } }
        signature { isValid wasSignedByGitHub }
      }
    } }
  }
}
"""
CREATE_COMMIT = """
mutation($input: CreateCommitOnBranchInput!) {
  createCommitOnBranch(input: $input) { commit {
    oid
    signature { isValid wasSignedByGitHub }
  } }
}
"""


@dataclass(frozen=True)
class Commit:
    oid: str
    day: str
    message: str


@dataclass(frozen=True)
class SupersededRelease:
    version: tuple[int, int, int]
    merge: str


@dataclass(frozen=True)
class Proposal:
    version: str
    files: dict[str, str]

    @property
    def title(self):
        return f"chore(release): v{self.version}"


def version_string(version):
    return ".".join(map(str, version))


def parse_version(text):
    match = re.fullmatch(SEMVER, text)
    if not match:
        raise ValueError("expected a stable major.minor.patch version")
    return tuple(map(int, match.groups()))


def commit_change(message):
    subject = message.partition("\n")[0]
    _, *rest = re.split(r"\n[ \t]*\n", message, maxsplit=1)
    body = rest[0] if rest else ""
    footer_blocks = []
    for block in reversed(re.split(r"\n[ \t]*\n", body.strip("\n"))):
        if not FOOTER.match(block):
            break
        footer_blocks.append(block)
    footers = "\n".join(reversed(footer_blocks))
    overrides = re.findall(r"^Release-As:[ \t]*(.*)$", footers, re.MULTILINE)
    conventional = CONVENTIONAL.fullmatch(subject)
    level = {"feat": 2, "fix": 1}.get(conventional[1], 0) if conventional else 0
    if re.search(r"^BREAKING(?: |-)CHANGE:", footers, re.MULTILINE) or (
        conventional and conventional[2]
    ):
        level = 3
    return level, conventional[3] if conventional else subject, overrides


def version_headings(changelog):
    return [tuple(map(int, match.groups())) for heading in HEADING.finditer(changelog)
            if (match := VERSION_HEADING.fullmatch(heading[0].rstrip("\n")))]


def freeze_changelog(changelog, version, day, notes):
    headings = list(HEADING.finditer(changelog))
    intro = changelog[:headings[0].start()] if headings else changelog
    history, unreleased, seeded = [], "", None
    for i, heading in enumerate(headings):
        end = headings[i + 1].start() if i + 1 < len(headings) else len(changelog)
        name = heading[0].rstrip("\n")
        stable = VERSION_HEADING.fullmatch(name)
        if name == "## Unreleased":
            if i != 0:
                raise ValueError("expected one leading Unreleased changelog section")
            unreleased = changelog[heading.end():end].strip("\n")
        elif stable and version_string(stable.groups()) == version:
            if seeded is not None:
                raise ValueError("duplicate release heading in the changelog")
            # Bootstrap files can already contain a heading and notes for 0.1.0.
            seeded = changelog[heading.end():end].strip("\n")
        else:
            history.append(changelog[heading.start():end])
    sections = [intro.rstrip("\n"), "## Unreleased", f"## {version} - {day}"]
    sections.extend(part for part in (unreleased, seeded, notes) if part)
    return "\n\n".join(sections) + ("\n\n" + "".join(history) if history else "\n")


def plan_release(baseline, commits, version_file, changelog, *, superseded=None):
    """Compute changed release files from commits in newest-first Git topo order."""
    bump = 0
    correction = None
    read_correction = True
    day = None
    notes = {3: [], 2: [], 1: []}
    for commit in commits:
        if superseded and commit.oid == superseded.merge:
            read_correction = False
        level, summary, overrides = commit_change(commit.message)
        if level or (overrides and read_correction):
            day = day or commit.day
        if overrides and read_correction and correction is None:
            if len(overrides) != 1:
                raise ValueError("expected one Release-As footer in the correction commit")
            correction = parse_version(overrides[0].strip())
        if level:
            bump = max(bump, level)
            notes[level].append(f"- {summary} ({commit.oid[:7]})")
    if not bump:
        return None
    major, minor, patch = baseline or (0, 0, 0)
    if correction is not None:
        if correction <= (superseded.version if superseded else (major, minor, patch)):
            raise ValueError("Release-As must exceed the last published or superseded version")
        next_version = correction
    elif bump == 3:
        next_version = major + 1, 0, 0
    elif baseline is None:
        next_version = BOOTSTRAP
    elif bump == 2:
        next_version = major, minor + 1, 0
    else:
        next_version = major, minor, patch + 1
    if superseded and next_version <= superseded.version:
        major, minor, patch = superseded.version
        next_version = major, minor, patch + 1
    version = version_string(next_version)
    entries = "\n\n".join(f"### {label}\n\n" + "\n".join(notes[level])
                            for level, label in ((3, "Breaking changes"), (2, "Features"), (1, "Fixes"))
                            if notes[level])
    if superseded:
        entries = f"Supersedes unpublished v{version_string(superseded.version)}.\n\n{entries}"
    contents = {"VERSION": version + "\n", "CHANGELOG.md": freeze_changelog(changelog, version, day, entries)}
    files = {path: contents[path] for path, old in (("VERSION", version_file), ("CHANGELOG.md", changelog))
             if contents[path] != old}
    return Proposal(version, files)


def latest_stable(releases):
    """A complete image set is advertised by a published release manifest, not a tag or draft."""
    versions = []
    for release in releases:
        if release["draft"] or release["prerelease"] or not release["published_at"]:
            continue
        match = re.fullmatch(rf"v{SEMVER}", release["tag_name"])
        if match and any(a["name"] == "release.json" and a["state"] == "uploaded"
                         for a in release["assets"]):
            versions.append(tuple(map(int, match.groups())))
    return max(versions, default=None)


def stamped_pending(baseline, version_file, changelog):
    floor = baseline or BOOTSTRAP
    return parse_version(version_file.strip()) > floor or any(v > floor for v in version_headings(changelog))


def run(*args, input=None, statuses=(0,)):
    # Suppress verbose subprocess diagnostics that could expose checkout credentials.
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("GH_DEBUG", "GIT_TRACE", "GIT_CURL_VERBOSE"))}
    env["GIT_TERMINAL_PROMPT"] = "0"
    result = subprocess.run(args, input=input, capture_output=True, text=True, encoding="utf-8", env=env)
    if result.returncode not in statuses:
        raise ValueError(f"{args[0]} {args[1]} exited {result.returncode}")
    return result


def git(*args, input=None):
    return run("git", *args, input=input).stdout


def ancestor(oid, tip):
    if not OID.fullmatch(oid):
        raise ValueError("invalid commit SHA")
    return run("git", "merge-base", "--is-ancestor", oid, tip, statuses=(0, 1)).returncode == 0


def read_commits(base, tip):
    log = git("log", "--topo-order", "--format=%H%x00%cs%x00%B", "-z", f"{base}..{tip}" if base else tip, "--")
    if log:
        fields = log[:-1].split("\x00")
        for pos in range(0, len(fields), 3):
            yield Commit(*fields[pos:pos + 3])


def github_signed(commit):
    signature = commit.get("signature") or {}
    return signature.get("isValid") is True and signature.get("wasSignedByGitHub") is True


class GitHub:
    def __init__(self, repo):
        self.repo = repo
        self.endpoint = f"repos/{repo}"

    def api(self, endpoint, *, method="GET", payload=None, pages=False):
        flags = ("--paginate", "--slurp") if pages else ()
        data = ("--input", "-") if payload is not None else ()
        output = run("gh", "api", "--hostname", "github.com", "--method", method, *flags, *data,
                     endpoint, input=json.dumps(payload) if data else None).stdout
        result = json.loads(output) if output.strip() else None
        return [item for page in result for item in page] if pages else result

    def graphql(self, query, variables):
        result = self.api("graphql", method="POST", payload={"query": query, "variables": variables})
        if result.get("errors"):
            raise ValueError("GitHub GraphQL rejected the operation")
        return result["data"]

    def refs(self):
        owner, name = self.repo.split("/")
        repo = self.graphql(REFS_QUERY, {"owner": owner, "name": name})["repository"]
        main = repo["main"]["target"]["oid"]
        release = repo["release"]["target"] if repo["release"] else None
        return main, release

    def pull_requests(self):
        query = urlencode({"state": "all", "head": f"{self.repo.split('/')[0]}:{BRANCH}",
                           "base": "main", "per_page": 100})
        return self.api(f"{self.endpoint}/pulls?{query}", pages=True)

    def releases(self):
        return self.api(f"{self.endpoint}/releases?per_page=100", pages=True)

    def publish_runs(self, sha):
        query = urlencode({"head_sha": sha, "per_page": 100})
        output = run("gh", "api", "--hostname", "github.com", "--method", "GET", "--paginate", "--slurp",
                     f"{self.endpoint}/actions/workflows/publish-release.yml/runs?{query}").stdout
        pages = json.loads(output)
        if not isinstance(pages, list) or any(
            not isinstance(page, dict) or not isinstance(page.get("workflow_runs"), list) for page in pages
        ):
            raise ValueError("unexpected workflow run listing")
        return [row for page in pages for row in page["workflow_runs"]]

    def retirement_marker(self, tag):
        ref = f"{RETIRED_PREFIX}{tag}"
        rows = self.api(f"{self.endpoint}/git/matching-refs/heads/release-retired/{tag}")
        return next((row["object"]["sha"] for row in rows if row["ref"] == ref), None)

    def create_retirement_marker(self, tag, merge):
        ref = f"{RETIRED_PREFIX}{tag}"
        created = self.api(f"{self.endpoint}/git/refs", method="POST", payload={"ref": ref, "sha": merge})
        if (not isinstance(created, dict) or created.get("ref") != ref
                or (created.get("object") or {}).get("sha") != merge):
            raise ValueError("release retirement marker was not created")

    @staticmethod
    def retirable_runs(runs):
        return bool(runs) and all(
            row.get("status") == "completed"
            and row.get("conclusion") in {"failure", "cancelled", "timed_out", "startup_failure"}
            for row in runs
        )

    def retired_tag(self, tag, merge=None):
        name = f"Retire unpublished {tag}"
        ref = f"refs/tags/{tag}"
        rulesets = self.api(f"{self.endpoint}/rulesets?targets=tag&per_page=100", pages=True)
        ids = [row["id"] for row in rulesets if row["name"] == name
               and row["target"] == "tag" and row["enforcement"] == "active"]
        if ids:
            if len(ids) != 1:
                return False
            rule = self.api(f"{self.endpoint}/rulesets/{ids[0]}")
            if not (rule["name"] == name and rule["target"] == "tag" and rule["enforcement"] == "active"
                    and rule.get("current_user_can_bypass") == "never" and not rule.get("bypass_actors")
                    and rule.get("conditions", {}).get("ref_name") == {"include": [ref], "exclude": []}
                    and any(r["type"] == "creation" for r in rule["rules"])):
                return False
            # Publication creates this ref before any durable release or stable image tags.
            return not any(row["ref"] == ref
                           for row in self.api(f"{self.endpoint}/git/matching-refs/tags/{tag}"))
        if merge is None or not OID.fullmatch(merge):
            return False
        # Publication creates this ref before any durable release or stable image tags.
        if any(row["ref"] == ref for row in self.api(f"{self.endpoint}/git/matching-refs/tags/{tag}")):
            return False
        marker = self.retirement_marker(tag)
        if marker is not None:
            if marker != merge:
                return False
        else:
            if not self.retirable_runs(self.publish_runs(merge)):
                return False
            # Persist retirement first so a concurrent main push cannot lose the deletion record.
            self.create_retirement_marker(tag, merge)
        runs = self.publish_runs(merge)
        if runs and not self.retirable_runs(runs):
            return False
        for row in runs:
            self.api(f"{self.endpoint}/actions/runs/{row['id']}", method="DELETE")
        return not self.publish_runs(merge)

    def update_ref(self, ref, source, previous):
        git("-c", "push.followTags=false", "push", f"--force-with-lease={ref}:{previous or ''}",
            f"https://github.com/{self.repo}.git", f"{source}:{ref}")

    def stage(self, source):
        refs = self.api(f"{self.endpoint}/git/matching-refs/heads/{STAGING}")
        previous = next((r["object"]["sha"] for r in refs if r["ref"] == STAGING_REF), None)
        if previous != source:
            self.update_ref(STAGING_REF, source, previous)

    def install(self, previous, signed):
        git("fetch", "--no-tags", f"https://github.com/{self.repo}.git", STAGING_REF)
        if git("rev-parse", "FETCH_HEAD").strip() != signed:
            raise ValueError("staged signed release commit moved before installation")
        self.update_ref(REF, signed, previous)

    def commit(self, source, plan):
        additions = [{"path": name, "contents": base64.b64encode(contents.encode("utf-8")).decode("ascii")}
                     for name, contents in plan.files.items()]
        payload = {"branch": {"repositoryNameWithOwner": self.repo, "branchName": STAGING},
                   "expectedHeadOid": source, "message": {"headline": plan.title},
                   "fileChanges": {"additions": additions}}
        return self.graphql(CREATE_COMMIT, {"input": payload})["createCommitOnBranch"]["commit"]

    def commit_info(self, oid):
        return self.api(f"{self.endpoint}/commits/{oid}")

    def open_pull(self, plan):
        return self.api(f"{self.endpoint}/pulls", method="POST", payload={
            "head": BRANCH, "base": "main", "title": plan.title,
            "body": "Rolling release of the source, release artifacts, and compatible image set. "
                    "Review the exact bot head before merging; each bot update requires fresh approval.",
        })

    def retitle_pull(self, number, plan):
        self.api(f"{self.endpoint}/pulls/{number}", method="PATCH", payload={"title": plan.title})


def stable_source(baseline, source):
    if baseline is None:
        return None
    version = version_string(baseline)
    ref = f"refs/tags/v{version}"
    if git("cat-file", "-t", ref).strip() != "tag":
        raise ValueError("stable release does not have an annotated tag")
    base = git("rev-parse", f"{ref}^{{commit}}").strip()
    if not ancestor(base, source) or git("show", f"{base}:VERSION").strip() != version:
        raise ValueError("stable release tag does not match the released version on main")
    if baseline not in version_headings(git("show", f"{base}:CHANGELOG.md")):
        raise ValueError("stable release tag is missing its changelog entry")
    return base


def require_refs(remote, source, expected):
    main, head = remote.refs()
    if main != source or (head and head["oid"]) != expected:
        raise ValueError("main or the release branch moved during proposal reconciliation")


def synchronize(remote, source, head, pull, plan):
    previous = head["oid"] if head else None
    if head and not OID.fullmatch(previous):
        raise ValueError("invalid release head SHA")
    info = None
    if head and github_signed(head) and RELEASE_TITLE.fullmatch(head["messageHeadline"]):
        info = remote.commit_info(previous)
    owned = info and is_release_bot(info["author"])
    if previous and not owned and not ancestor(previous, source):
        raise ValueError("release branch contains a commit not owned by the release bot")
    if pull and (not is_release_bot(pull["user"]) or not head or pull["head"]["sha"] != previous):
        raise ValueError("open release PR is not synchronized with the bot branch")

    reusable = owned and head["parents"]["nodes"] == [{"oid": source}] and head["messageHeadline"] == plan.title
    if reusable:
        files = info["files"]
        observed = {f["filename"]: f["sha"] for f in files if f["status"] == "modified"}
        expected = {name: git("hash-object", "--stdin", input=contents).strip() for name, contents in plan.files.items()}
        if observed != expected or len(files) != len(expected):
            raise ValueError("existing signed release head does not match the release plan")
    else:
        require_refs(remote, source, previous)
        remote.stage(source)
        commit = remote.commit(source, plan)
        signed = commit["oid"]
        if not OID.fullmatch(signed) or not github_signed(commit) or not is_release_bot(remote.commit_info(signed)["author"]):
            raise ValueError("GitHub did not return a verified release-bot commit")
        require_refs(remote, source, previous)
        remote.install(previous, signed)
        previous = signed
    require_refs(remote, source, previous)
    if not pull:
        created = remote.open_pull(plan)
        if not is_release_bot(created["user"]) or created["head"]["sha"] != previous:
            raise ValueError("GitHub did not return the expected bot-authored release PR")
    elif pull["title"] != plan.title:
        remote.retitle_pull(pull["number"], plan)


def superseded_release(remote, pending, releases, version_file, source):
    if not pending:
        return None
    recorded = {release["tag_name"] for release in releases}
    versions = {}
    for pull in pending:
        merge = pull["merge_commit_sha"]
        if merge == source:
            return None
        version = parse_version(git("show", f"{merge}:VERSION").strip())
        tag = f"v{version_string(version)}"
        if (version in versions or not is_release_bot(pull.get("user"))
                or pull["title"] != f"chore(release): {tag}" or tag in recorded
                or not remote.retired_tag(tag, merge)):
            return None
        versions[version] = merge
    newest = max(versions)
    if parse_version(version_file.strip()) != newest:
        return None
    return SupersededRelease(newest, versions[newest])


def reconcile(remote, source):
    main, head = remote.refs()
    if main != source:
        return "Main advanced after checkout; skipping the superseded run."
    releases = remote.releases()
    baseline = latest_stable(releases)
    base = stable_source(baseline, source)
    version_file = git("show", f"{source}:VERSION")
    changelog = git("show", f"{source}:CHANGELOG.md")
    open_pulls, pending = [], []
    for pull in remote.pull_requests():
        if (pull["head"]["ref"] != BRANCH or pull["base"]["ref"] != "main"
                or (pull["head"]["repo"] or {}).get("full_name", "").lower() != remote.repo.lower()):
            continue
        if pull["merged_at"]:
            merge = pull["merge_commit_sha"]
            if not ancestor(merge, source):
                raise ValueError("release PR merge is not on the checked-out main history")
            if base is None or not ancestor(merge, base):
                pending.append(pull)
        elif pull["state"] == "open":
            open_pulls.append(pull)
    superseded = superseded_release(remote, pending, releases, version_file, source)
    floor = superseded.version if superseded else baseline
    if (pending and not superseded) or stamped_pending(floor, version_file, changelog):
        return "Release already merged; waiting for complete publication."
    if len(open_pulls) > 1:
        raise ValueError("multiple open rolling release PRs")
    plan = plan_release(baseline, read_commits(base, source), version_file, changelog, superseded=superseded)
    if not plan:
        return "No releasable changes."
    if not plan.files:
        raise ValueError("release proposal has no changes")
    synchronize(remote, source, head, open_pulls[0] if open_pulls else None, plan)
    return f"Release proposal v{plan.version} is current."


def main():
    repo = os.environ.get("GITHUB_REPOSITORY", "")
    if not REPOSITORY.fullmatch(repo) or not os.environ.get("GH_TOKEN"):
        raise ValueError("GITHUB_REPOSITORY and the workflow's GITHUB_TOKEN as GH_TOKEN are required")
    source = git("rev-parse", "HEAD").strip()
    if not OID.fullmatch(source) or git("rev-parse", "--is-shallow-repository").strip() != "false":
        raise ValueError("expected a full checkout of main")
    print(reconcile(GitHub(repo), source))


if __name__ == "__main__":
    try:
        main()
    except ValueError as error:
        if isinstance(error, (json.JSONDecodeError, UnicodeError)):
            sys.exit("Release proposal could not decode repository data.")
        sys.exit(str(error))
    except (KeyError, TypeError, OSError):
        sys.exit("Release proposal could not read expected repository data.")
