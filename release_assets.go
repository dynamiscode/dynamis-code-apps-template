package releaseassets

import "embed"

// ReleaseAssets contains the release tooling copied into generated applications.
//
//go:embed .github/workflows/propose-release.yml .github/workflows/publish-release.yml .release/authorize.py .release/dependency_update.py .release/proposal.py .release/publish.py .release/registry.sh .release/smoke.sh docs/template/release.md
var ReleaseAssets embed.FS

// AIDeploymentAssets contains deployment files shared by the template and apps that select AI.
//
//go:embed Dockerfile.assistant-worker compose.ai-services.yaml deploy/ai/temporal-schema.sh deploy/ai/temporal-namespace.sh deploy/ai/temporal-dynamicconfig.yaml
var AIDeploymentAssets embed.FS
