#!/usr/bin/env bash
# Reads the git tag of a release, and prints it as step outputs: component and
# version. Fails when the tag is malformed or its commit is not on main.
#
#   release_tag.sh <webapp|renderer>-v<X.Y.Z[-pre]>
set -euo pipefail

tag="$1"
component="${tag%%-v*}"

case "$component" in
  webapp | renderer) ;;
  *)
    echo "::error::$tag does not start with webapp-v nor renderer-v" >&2
    exit 1
    ;;
esac
if ! git merge-base --is-ancestor "refs/tags/$tag" origin/main; then
  echo "::error::$tag is not on main" >&2
  exit 1
fi
if ! grep -qxF -- "${tag#*-v}" <<<"$("$(dirname "$0")/component_versions.sh" "$component" "refs/tags/$tag")"; then
  echo "::error::$tag is not $component-vX.Y.Z nor $component-vX.Y.Z-pre" >&2
  exit 1
fi

echo "component=$component"
echo "version=${tag#*-v}"
