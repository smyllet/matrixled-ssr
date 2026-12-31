#!/usr/bin/env bash
# Sets the tags on the tested digests: those of the released component, or both
# images for a commit of main.
#
#   tag_images.sh <fixed tag> <revision> [<floating tag>...]
#
# Reads WEBAPP_DIGEST and RENDERER_DIGEST, the images tested together, and
# COMPONENT, the released one, empty for a commit of main.
set -euo pipefail

fixed_tag="$1"
revision="$2"
shift 2
scripts="$(dirname "$0")"
registry=ghcr.io/smyllet/matrixled-ssr

declare -A digests=([webapp]="$WEBAPP_DIGEST" [renderer]="$RENDERER_DIGEST")
components=(webapp renderer)
if [ -n "${COMPONENT:-}" ]; then
  components=("$COMPONENT")
  # Re-running a failed job keeps the digests of the earlier ones, and another
  # release may have taken place in between.
  other=webapp
  if [ "$COMPONENT" = webapp ]; then other=renderer; fi
  partner="$("$scripts/partner_digest.sh" "$COMPONENT" "$revision")"
  if [ "$partner" != "${digests[$other]}" ]; then
    echo "::error::The $other has been released since the smoke test. Re-run all the jobs." >&2
    exit 1
  fi
fi

for component in "${components[@]}"; do
  ref="$registry/$component:$fixed_tag"
  published="$("$scripts/published_digest.sh" "$ref" "$revision")"
  if [ -n "$published" ] && [ "$published" != "${digests[$component]}" ]; then
    echo "::error::$ref is already published as $published" >&2
    exit 1
  fi
done

# The fixed tag goes on every image before any floating one moves.
for tag in "$fixed_tag" "$@"; do
  for component in "${components[@]}"; do
    docker buildx imagetools create --tag "$registry/$component:$tag" \
      "$registry/$component@${digests[$component]}"
  done
done
