package releaseassets

import "embed"

// ReleaseAssets contains the release tooling copied into generated applications.
//
//go:embed .github/workflows/propose-release.yml .github/workflows/publish-release.yml .release/authorize.py .release/proposal.py .release/publish.py .release/registry.sh .release/smoke.sh docs/release.md
var ReleaseAssets embed.FS
