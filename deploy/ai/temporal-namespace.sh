#!/bin/sh
set -eu

if [ "$TEMPORAL_NAMESPACE" = default ]; then
    echo 'AI_TEMPORAL_NAMESPACE must name a non-default namespace' >&2
    exit 1
fi

# Probe the gRPC frontend before attempting a namespace write.
temporal operator cluster health
if temporal operator namespace describe --namespace "$TEMPORAL_NAMESPACE" >/dev/null 2>&1; then
    exit 0
fi
temporal operator namespace create --namespace "$TEMPORAL_NAMESPACE" --retention 72h
