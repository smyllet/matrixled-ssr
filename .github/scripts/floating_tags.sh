#!/usr/bin/env bash
# Prints the floating image tags of a release: X.Y, X and latest, each only when
# the version is the highest stable one of the component it covers. They therefore
# never go back.
#
#   floating_tags.sh <webapp|renderer> <X.Y.Z[-pre]>
#
# Reads the git tags reachable from origin/main. A pre-release gets none, and
# major 0 has no X tag: any 0.Y may break the previous one.
set -euo pipefail

component="$1"
version="$2"
if [[ "$version" = *-* ]]; then exit 0; fi

versions="$("$(dirname "$0")/component_versions.sh" "$component" origin/main)"
versions="$(grep -v -e - <<<"$versions" || true)"

# Highest stable version that starts with $1.
highest() { awk -v prefix="$1" 'index($0, prefix) == 1' <<<"$versions" | tail -n 1; }

minor="${version%.*}"
major="${version%%.*}"
tags=()
if [ "$version" = "$(highest "$minor.")" ]; then tags+=("$minor"); fi
if [ "$major" != 0 ] && [ "$version" = "$(highest "$major.")" ]; then tags+=("$major"); fi
if [ "$version" = "$(tail -n 1 <<<"$versions")" ]; then tags+=(latest); fi
echo "${tags[*]}"
