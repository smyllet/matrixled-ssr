#!/usr/bin/env bash
# Prints the images to test together as step outputs: webapp and renderer, each a
# digest, or empty when the image is to be built.
#
#   select_images.sh <fixed tag> <revision> [<released component>]
#
# A fixed tag never changes: an image already published under it, by a run that
# failed later, is kept. A release only builds its own component.
set -euo pipefail

fixed_tag="$1"
revision="$2"
released="${3:-}"
scripts="$(dirname "$0")"

for component in webapp renderer; do
  if [ -z "$released" ] || [ "$released" = "$component" ]; then
    digest="$("$scripts/published_digest.sh" "ghcr.io/smyllet/matrixled-ssr/$component:$fixed_tag" "$revision")"
  else
    digest="$("$scripts/partner_digest.sh" "$released" "$revision")"
  fi
  echo "$component: ${digest:-to build}" >&2
  echo "$component=$digest"
done
