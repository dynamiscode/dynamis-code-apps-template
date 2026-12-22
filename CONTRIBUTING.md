# Contributing

Read [AGENTS.md](AGENTS.md) and follow the task route in
[docs/README.md](docs/README.md). Keep each change independently reviewable;
preserve architecture boundaries and unrelated work.

Read [governance](docs/governance.md) for maintainer responsibilities, MIT
licensing, and dependency attribution. Use the repository issue and
pull-request templates for public work.

Before submitting, run the default fast checks:

```sh
make fast-check
```

Use `make full-check` for the full local pre-PR set: race, Go and frontend
tests, workflow syntax and action pins, generated OpenAPI, scaffold smoke,
frontend build, and local secret scanning. `make verify` is the verification
gate used by `scripts/verify-commit.sh` and runs the same local checks except
`secret-check`. Neither local target runs PostgreSQL, container builds, browser
smoke/regression, hosted vulnerability/fuzz/CodeQL scans, or the rendered UX
review. Apply the `full-ci` PR label, or push to `main` for release checks, to
run the full hosted tier: PostgreSQL, container/SBOM, source vulnerability and
CodeQL/fuzz scans, secrets/workflow checks, and browser smoke/regression when
affected paths change (browser jobs also run on `main` pushes). The `full-ci`
label also enables rendered UX review for PRs that touch UX paths; release
publication and manual dispatch run the UX review workflow, while `main` pushes
do not enforce rendered UX review. Run `make accessibility-smoke`,
`make test-postgres`, `make docker-smoke`, `make vuln-check`, and
`make fuzz-smoke` locally when the change touches those paths. Update generated
contracts, migrations, behavior docs, capability
evidence, and `CHANGELOG.md` only when affected. Explain failed, blocked, and
not-applicable checks instead of weakening them. Enable auto-merge
(`gh pr merge <pr-number> --squash --delete-branch --auto`) to sequence clean
merges once required checks pass, preserving all concurrent unreleased
`CHANGELOG.md` entries during rebases.

Dependabot opens weekly updates for Go, npm, Docker, and GitHub Actions. Minor
and patch updates are grouped per ecosystem into one PR, and CodeQL action
updates (including majors) are grouped into one PR; other major updates stay
separate for review.
Review dependency changes through CI; keep workflow actions pinned to full
commit SHAs with the release version in a comment. Do not merge an update that
introduces a vulnerability or generated drift.

Do not add dependencies or deferred capabilities without an accepted trigger
and decision. Report vulnerabilities through [SECURITY.md](SECURITY.md), not a
public issue.
