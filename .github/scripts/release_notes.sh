#!/usr/bin/env bash
# Prints the notes of a release: the commits since the previous one of the same
# component that touch its folder or protocol/, and its Compose file.
#
#   release_notes.sh <webapp|renderer> <X.Y.Z[-pre]>
#
# The previous release of a stable version is a stable one: its notes repeat
# those of its pre-releases.
set -euo pipefail

component="$1"
version="$2"
tag="$component-v$version"
repository="${GITHUB_REPOSITORY:-smyllet/matrixled-ssr}"

versions="$("$(dirname "$0")/component_versions.sh" "$component" "refs/tags/$tag")"
if [[ "$version" != *-* ]]; then versions="$(grep -v -e - <<<"$versions")"; fi
previous="$(awk -v version="$version" '$0 == version { exit } { print }' <<<"$versions" | tail -n 1)"

if [ -z "$previous" ]; then
  echo "First release of the $component."
else
  echo "## Changes since $component-v$previous"
  echo
  # The subject of a merged pull request ends with its number. A package name
  # such as @types/node must not notify the account of that name.
  changes="$(git log --format='- %s' "refs/tags/$component-v$previous..refs/tags/$tag" -- ":/$component" :/protocol |
    sed -E -e 's/@/@\&#8203;/g' -e "s|\(#([0-9]+)\)\$|([#\1](https://github.com/$repository/pull/\1))|")"
  echo "${changes:-No change in the $component.}"
fi

cat <<END

## Compose file

https://raw.githubusercontent.com/$repository/$tag/docker/compose.production.yml
END
