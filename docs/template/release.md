# Release

Keep `VERSION`, the annotated `vX.Y.Z` tag, and the changelog entry on the same
semantic version. Each repository owns its release PR, tags, and GHCR packages.

## Approve a release

The release bot refreshes one PR on each push to `main`. A `fix:` earns a
patch bump, a `feat:` earns a minor bump, and a breaking change earns a major
bump. The highest bump since the last stable release wins. A docs-only push
does not create a release PR or change the proposed version.

On a bot-created or updated release PR, select **Approve workflows to run** if
GitHub is waiting for CI approval. That action starts checks. It does not approve
the release. Review the version and changelog, approve the final bot update,
then merge the release PR. The publisher checks the exact merge commit before building the
images. An ordinary merge or a version-tag push does not publish. If a merged
release has not been published, the bot does not open the next release PR.

The template publishes the Go backend and TanStack frontend. A generated app
also publishes its Caddy edge. The default template release does not include
an assistant worker. To opt in to the worker for the template, commit the
marker `.release/include-assistant-worker` before approving the release.
Generated apps include the worker when `capabilities/manifest.json` selects
`AI`. Both choices are read from the approved source commit, so changing
repository settings cannot change the image set on a retry.

A published release contains a manifest with the source commit and exact
digest of each compatible image. If included, the worker uses the same
version and source commit as the backend and is tested with the optional AI
Compose stack. Temporal Server and PostgreSQL are pinned deployment
dependencies, not application images that we publish.

A cross-platform frontend build fails if its output contains a native binary,
Node addon, or symbolic link. If the frontend requires one of these files,
build each target on native hardware before creating the multi-platform image.

## Enable publication

Publication is disabled unless the repository variable `RELEASE_ENABLED` is
`true`. Do not enable it in the template until the release controls in #355
and the isolated publication and recovery evidence in #357 are reviewed.
Remote publication, tag writes, credentials, and production changes require
separate explicit authorization.

Before enabling a repository:

- In **Settings → Actions → General → Workflow permissions**, enable
  **Allow GitHub Actions to create and approve pull requests**. Keep the
  repository-wide token default read-only. The proposal job requests only
  `contents: write` and `pull-requests: write` and uses the built-in
  `GITHUB_TOKEN`. No custom GitHub App, private key, or PAT is required.
- Reserve `release/next` and `release/prepare` for the proposal job. GitHub
  Actions jobs share a bot identity, so limit write permissions in other
  workflows. The publisher accepts only a signed `github-actions[bot]` head
  and a fresh approval from the designated human reviewer.
- Set `RELEASE_APPROVER_ID` to the designated human reviewer's GitHub user ID.
  Require PRs, code-owner review, stale-review dismissal, and CI on `main`.
  Block branch deletion, force pushes, and routine bypasses. Protect the
  workflows, release scripts, `VERSION`, and `CHANGELOG.md`.
- Protect stable version tags against modification and deletion. Give the
  publishing workflow access to its GHCR packages and GitHub attestations.
  Verify native Linux amd64 and arm64 runners are available.

## Resume a release

Rerun the failed publication workflow for the original merge commit after
resolving the cause. Do not move version tags, delete draft evidence, or use a
new commit for the same version. The publisher verifies existing digests and
uses the original signed assets from the draft before filling missing state.
If an existing asset or immutable tag conflicts, stop and resolve the conflict
before attempting a new version.

### Supersede a release that cannot be retried

Use this only when the original run has stopped, a source fix is needed, and
neither the version tag nor any GitHub release record (including a draft)
exists. Once the source fix is on `main`, the proposal workflow verifies the
absence of the tag and release record, records retirement on the
`release-retired/vX.Y.Z` branch, deletes the completed failed
`publish-release.yml` runs for the release merge commit, verifies that no run
can publish that commit again, and proposes a higher version without modifying
the old one. The marker makes retirement idempotent across concurrent main
pushes. It waits while a publication run is active or successful. Approve the
new bot revision and let the usual checks run before merging it. If a tag or
draft already exists, recover the original release instead.

The proposal workflow also accepts an **active tag ruleset** named
`Retire unpublished vX.Y.Z`, with the exact ref `refs/tags/vX.Y.Z`,
**Restrict creations** enabled, and no bypass actors. Keep such a rule in place:
an older workflow run still has its original source and permissions.

## Verify a published release

Download `release-assets.tar.gz` from a published release. After extraction,
run `sha256sum --check SHA256SUMS` in the `assets` directory. Set `repository` to
the GitHub `owner/repo`, `sha` to `source_sha` from `release.json`, and `image`
to an image reference from `release.json`. Verify each image before deployment:

```sh
identity="https://github.com/$repository/.github/workflows/publish-release.yml@refs/heads/main"
cosign verify-blob --bundle release.json.sigstore.json \
  --certificate-identity "$identity" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com release.json
cosign verify --certificate-identity "$identity" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com "$image"
gh attestation verify "oci://$image" --repo "$repository" --bundle-from-oci \
  --signer-workflow "$repository/.github/workflows/publish-release.yml" \
  --source-ref refs/heads/main --source-digest "$sha"
```

Inspect `release.spdx.json` for the binary distribution and the SBOMs embedded
in the image indexes. Deploy the verified digest set, not moving image tags.
