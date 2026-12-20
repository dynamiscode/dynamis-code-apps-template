"""Authorize an approved release PR and require CI from its exact main commit."""

import json
import os
from pathlib import Path
import re
import subprocess
import sys


STABLE = re.compile(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
CHECKS = {
    "ci.yml": {"go", "postgres", "accessibility", "source-vulnerabilities", "secrets-and-workflows", "container"},
    "source-security.yml": {"CodeQL (Go)", "CodeQL (JavaScript)", "Fuzz smoke"},
}
STARTER_CHECKS = {"ci.yml": {"generated-app"}}
ASSISTANT_WORKER = "assistant-worker"


def run(*args):
    return subprocess.check_output(args, text=True)


def checkout_profile(root, sha):
    manifest = "capabilities/manifest.json"
    marker = ".release/include-assistant-worker"
    git = ("git", "-C", str(root))
    entries = {}
    for line in run(*git, "ls-tree", "--full-tree", sha, "--", manifest, marker).splitlines():
        metadata, path = line.split("\t", 1)
        entries[path] = metadata.split()[0]
    path = manifest if manifest in entries else marker
    if path in entries and entries[path] not in {"100644", "100755"}:
        raise ValueError(f"{path} must be a regular file")
    if path == marker:
        return False, marker in entries
    capabilities = json.loads(run(*git, "show", f"{sha}:{manifest}"))
    if not isinstance(capabilities, list) or not all(isinstance(name, str) for name in capabilities):
        raise ValueError(f"{manifest} must contain an array of capability names")
    return True, "AI" in capabilities


def release_services(app, worker):
    services = [
        {"role": "backend", "file": "Dockerfile.backend" if app else "Dockerfile", "context": ".", "suffix": ""},
        {"role": "frontend", "file": "Dockerfile.frontend" if app else "frontend/Dockerfile",
         "context": "." if app else "frontend", "suffix": "-frontend"},
    ]
    if app:
        services.append({"role": "edge", "file": "Dockerfile.edge", "context": ".", "suffix": "-edge"})
    if worker:
        services.append({"role": ASSISTANT_WORKER, "file": "Dockerfile.assistant-worker",
                         "context": ".", "suffix": "-assistant-worker"})
    return services


def api(path):
    return json.loads(run("gh", "api", path))


def pages(path):
    separator = "&" if "?" in path else "?"
    return json.loads(run("gh", "api", "--paginate", "--slurp", path + separator + "per_page=100"))


def is_release_bot(actor):
    return bool(actor and actor.get("id") == 41898282
                and actor.get("login") == "github-actions[bot]" and actor.get("type") == "Bot")


def authorize(pull, commit, reviews, repo, sha, approver, version, head_version):
    head = pull["head"]
    if (
        not pull["merged"] or pull["merge_commit_sha"] != sha
        or pull["base"]["ref"] != "main" or pull["base"]["repo"]["full_name"].lower() != repo.lower()
        or (head.get("repo") or {}).get("full_name", "").lower() != repo.lower()
        or head["ref"] != "release/next" or not is_release_bot(pull.get("user"))
        or commit["sha"] != head["sha"] or not is_release_bot(commit.get("author"))
        or commit["commit"]["verification"]["verified"] is not True
    ):
        raise ValueError("release merge or signed bot head is not authorized")
    if not STABLE.fullmatch(version) or version != head_version:
        raise ValueError("merge VERSION differs from stable VERSION on approved head")
    decisions = [r for r in reviews if (r.get("user") or {}).get("id") == approver
                 and r["user"]["type"] == "User" and r["state"] in {"APPROVED", "CHANGES_REQUESTED", "DISMISSED"}]
    latest = max(decisions, key=lambda r: (r["submitted_at"] or "", r["id"]), default=None)
    if (not latest or latest["state"] != "APPROVED" or latest["commit_id"] != head["sha"]
            or not latest["submitted_at"] or latest["submitted_at"] > pull["merged_at"]):
        raise ValueError("the designated reviewer did not approve the exact bot head before merge")


def require_checks(jobs, expected):
    successful = {job["name"] for job in jobs if job["status"] == "completed" and job["conclusion"] == "success"}
    missing = expected - successful
    if missing:
        raise ValueError(f"required release checks did not pass: {', '.join(sorted(missing))}")


def verify_ci(repo, sha, workflows):
    for workflow, checks in workflows.items():
        runs = [r for page in pages(f"repos/{repo}/actions/workflows/{workflow}/runs?head_sha={sha}&branch=main&event=push")
                for r in page["workflow_runs"] if r["head_sha"] == sha and r["head_branch"] == "main"
                and r["event"] == "push" and r["head_repository"]["full_name"].lower() == repo.lower()]
        if not runs:
            raise ValueError(f"missing {workflow} push run for {sha}; retry after GitHub registers the checks")
        latest = max(runs, key=lambda r: r["id"])
        subprocess.run(["gh", "run", "watch", str(latest["id"]), "--exit-status", "--repo", repo], check=True)
        jobs = [job for page in pages(f"repos/{repo}/actions/runs/{latest['id']}/jobs?filter=latest") for job in page["jobs"]]
        require_checks(jobs, checks)


def branch_rules(repo, expected_checks):
    rules = api(f"repos/{repo}/rules/branches/main")
    types = {r["type"] for r in rules}
    contexts = {check["context"] for rule in rules if rule["type"] == "required_status_checks"
                for check in rule["parameters"]["required_status_checks"]}
    if not {"deletion", "non_fast_forward"} <= types or not expected_checks <= contexts or not any(
        r["type"] == "pull_request" and r["parameters"].get("dismiss_stale_reviews_on_push")
        and r["parameters"].get("require_code_owner_review") for r in rules
    ):
        raise ValueError("main lacks required release ruleset protection")


def main():
    repo = os.environ["GITHUB_REPOSITORY"]
    sha = os.environ["GITHUB_SHA"]
    if os.environ["GITHUB_REF"] != "refs/heads/main" or run("git", "rev-parse", "HEAD").strip() != sha:
        raise ValueError("expected the exact main push commit")
    pulls = [p for page in pages(f"repos/{repo}/commits/{sha}/pulls") for p in page
             if p["head"]["ref"] == "release/next" and p["merge_commit_sha"] == sha]
    if not pulls:
        print("No release PR merged at this commit.")
        return
    if len(pulls) != 1:
        raise ValueError("multiple release PRs matched the merge commit")
    base = f"repos/{repo}"
    pull = api(f"{base}/pulls/{pulls[0]['number']}")
    head_sha = pull["head"]["sha"]
    if not re.fullmatch(r"[0-9a-f]{40}", head_sha):
        raise ValueError("invalid release head SHA")
    commit = api(f"{base}/commits/{head_sha}")
    reviews = [r for page in pages(f"{base}/pulls/{pull['number']}/reviews") for r in page]
    version = Path("VERSION").read_text().strip()
    head_version = run("gh", "api", "-H", "Accept: application/vnd.github.raw+json", f"{base}/contents/VERSION?ref={head_sha}").strip()
    authorize(pull, commit, reviews, repo, sha, int(os.environ["RELEASE_APPROVER_ID"]), version, head_version)
    files = {f["filename"] for page in pages(f"{base}/pulls/{pull['number']}/files") for f in page}
    heading = re.compile(rf"^## {re.escape(version)} - \d{{4}}-\d{{2}}-\d{{2}}$", re.MULTILINE)
    head_changelog = run("gh", "api", "-H", "Accept: application/vnd.github.raw+json", f"{base}/contents/CHANGELOG.md?ref={head_sha}")
    if (pull["title"] != f"chore(release): v{version}"
            or not {"CHANGELOG.md"} <= files <= {"VERSION", "CHANGELOG.md"}
            or head_changelog != Path("CHANGELOG.md").read_text() or not heading.search(head_changelog)):
        raise ValueError("release PR must only change approved version and changelog content")
    generated, worker = checkout_profile(Path.cwd(), sha)
    workflows = STARTER_CHECKS if generated else CHECKS
    branch_rules(repo, set().union(*workflows.values()))
    verify_ci(repo, sha, workflows)
    services = release_services(generated, worker)
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        print("authorized=true", f"version={version}", f"services={json.dumps(services)}", sep="\n", file=output)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
