#!/usr/bin/env bash
# Creates the GitHub Release of a git tag, unless it exists. It gets the Latest
# badge when it is the highest stable version of its component: the badge is then
# on the most recent release, whichever the component.
#
#   create_release.sh <webapp|renderer> <X.Y.Z[-pre]>
#
# Needs GH_TOKEN and GH_REPO.
set -euo pipefail

component="$1"
version="$2"
tag="$component-v$version"
scripts="$(dirname "$0")"

if output="$(gh release view "$tag" --json url --jq .url 2>&1)"; then
  echo "::notice::Already created: $output"
  exit 0
elif [ "$output" != "release not found" ]; then
  echo "::error::Cannot read the release: $output" >&2
  exit 1
fi

# Read now and not when the images were tagged: this job can be re-run alone.
floating="$("$scripts/floating_tags.sh" "$component" "$version")"
notes="$("$scripts/release_notes.sh" "$component" "$version")"

options=(--latest=false)
case " $floating " in *" latest "*) options=(--latest) ;; esac
case "$version" in *-*) options+=(--prerelease) ;; esac
gh release create "$tag" --verify-tag --title "$tag" --notes "$notes" "${options[@]}"
