#!/usr/bin/env bash
# Tests each component changed since a commit with the latest release of the
# other. A change in docker/ counts for both.
#
#   smoke_with_latest.sh <base commit>
#
# Reads the registry anonymously: a pull request from a fork has no secret.
set -euo pipefail

base="$1"
scripts="$(dirname "$0")"
registry=ghcr.io/smyllet/matrixled-ssr

for component in webapp renderer; do
  if git diff --quiet "$base" HEAD -- ":/$component" :/docker; then
    echo "The $component has not changed"
    continue
  fi
  other=webapp
  versions=(latest build)
  if [ "$component" = webapp ]; then
    other=renderer
    versions=(build latest)
  fi
  digest="$("$scripts/published_digest.sh" "$registry/$other:latest")"
  if [ -z "$digest" ]; then
    echo "::notice::The $component is not tested with the latest $other, which has no release yet"
    continue
  fi
  echo "The $component of this commit with the latest $other"
  docker pull --quiet "$registry/$other:latest"
  docker/smoke_test.sh "${versions[@]}"
done
