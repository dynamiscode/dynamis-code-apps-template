"""Detect merged Dependabot updates so release workflows can skip them."""

import json
import os
import subprocess


DEPENDENCY_AUTHOR = "dependabot[bot]"


def is_dependency_update(pulls, sha):
    for pull in pulls:
        user = pull.get("user") or {}
        head = pull.get("head") or {}
        if (
            pull.get("merged_at")
            and pull.get("merge_commit_sha") == sha
            and user.get("login") == DEPENDENCY_AUTHOR
            and user.get("type") == "Bot"
            and str(head.get("ref", "")).startswith("dependabot/")
        ):
            return True
    return False


def main():
    repo = os.environ["GITHUB_REPOSITORY"]
    sha = os.environ["GITHUB_SHA"]
    output = subprocess.check_output(
        ["gh", "api", "--paginate", "--slurp", f"repos/{repo}/commits/{sha}/pulls?per_page=100"],
        text=True,
    )
    pages = json.loads(output)
    pulls = [pull for page in pages for pull in (page if isinstance(page, list) else [page])]
    skip = is_dependency_update(pulls, sha)
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as stream:
        stream.write(f"skip={'true' if skip else 'false'}\n")
    print("Skipping release workflow for auto-merged dependency update." if skip
          else "Release workflow applies to this push.")


if __name__ == "__main__":
    main()
