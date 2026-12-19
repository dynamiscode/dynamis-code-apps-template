#!/usr/bin/env bash
set -euo pipefail

if [[ $1 == setup ]]; then
    printf '%s' "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin
    go install github.com/google/go-containerregistry/cmd/crane@v0.22.1
    printf '%s\n' "$(go env GOPATH)/bin" >> "$GITHUB_PATH"
    exit
fi

image="ghcr.io/${GITHUB_REPOSITORY,,}${IMAGE_SUFFIX}"
checkpoint="sha-${GITHUB_SHA}"

resolve() {
    local message
    if message=$(crane digest "$1" 2>&1); then
        if [[ ! $message =~ ^sha256:[a-f0-9]{64}$ ]]; then
            printf 'Invalid registry digest for %s\n' "$1" >&2
            return 1
        fi
        printf '%s\n' "$message"
    elif [[ $message == *'MANIFEST_UNKNOWN:'* || $message == *'NAME_UNKNOWN:'* ]]; then
        return 0
    else
        printf '%s\n' "$message" >&2
        return 1
    fi
}

case $1 in
    lookup)
        digest=$(resolve "$image:$checkpoint")
        printf 'image=%s\ndigest=%s\n' "$image" "$digest" >> "$GITHUB_OUTPUT"
        ;;
    seal)
        [[ $DIGEST =~ ^sha256:[a-f0-9]{64}$ ]]
        ref="$image@$DIGEST"
        crane manifest "$ref" | jq -e '[.manifests[] | select(.platform.os == "linux") | .platform.architecture] | sort == ["amd64","arm64"]' >/dev/null
        docker buildx imagetools inspect "$ref" --format '{{json .SBOM}}' |
            jq -e '[to_entries[] |
                select(.key | test("^linux/(amd64|arm64)(/[^/]+)?$")) |
                select(.value.SPDX.spdxVersion | type == "string") |
                .key | split("/")[1]] | sort == ["amd64","arm64"]' >/dev/null
        identity="https://github.com/$GITHUB_REPOSITORY/.github/workflows/publish-release.yml@refs/heads/main"
        cosign verify --certificate-identity "$identity" --certificate-oidc-issuer https://token.actions.githubusercontent.com "$ref" >/dev/null
        gh attestation verify "oci://$ref" --repo "$GITHUB_REPOSITORY" --bundle-from-oci \
            --signer-workflow "$GITHUB_REPOSITORY/.github/workflows/publish-release.yml" \
            --source-digest "$GITHUB_SHA" --source-ref refs/heads/main >/dev/null
        existing=$(resolve "$image:$checkpoint")
        if [[ -z $existing ]]; then
            crane tag "$ref" "$checkpoint"
        elif [[ $existing != "$DIGEST" ]]; then
            printf 'Conflicting release candidate %s:%s\n' "$image" "$checkpoint" >&2
            exit 1
        fi
        [[ $(crane digest "$image:$checkpoint") == "$DIGEST" ]]
        jq -n --arg role "$ROLE" --arg ref "$ref" '{($role):$ref}' > candidate.json
        ;;
    *) exit 2 ;;
esac
