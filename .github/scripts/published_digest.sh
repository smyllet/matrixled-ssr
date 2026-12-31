#!/usr/bin/env bash
# Prints the digest an image tag points to, or nothing when it is not published.
#
#   published_digest.sh <image>:<tag> [<revision>]
#
# Fails when the tag was built from another commit than the revision, and on any error other than
# "not found": taking one for an absent image would rebuild a published version.
set -euo pipefail

ref="$1"
revision="${2:-}"

if ! manifest="$(docker buildx imagetools inspect "$ref" --format '{{json .Manifest}}' 2>&1)"; then
  case "$manifest" in
    *": not found") exit 0 ;;
    *)
      echo "$manifest" >&2
      echo "::error::Cannot inspect $ref" >&2
      exit 1
      ;;
  esac
fi

if [ -n "$revision" ]; then
  built_from="$(docker buildx imagetools inspect "$ref" \
    --format '{{ index (index .Image "linux/amd64").Config.Labels "org.opencontainers.image.revision" }}')"
  if [ "$built_from" != "$revision" ]; then
    echo "::error::$ref is already published from $built_from, not from $revision" >&2
    exit 1
  fi
fi

jq -r .digest <<<"$manifest"
