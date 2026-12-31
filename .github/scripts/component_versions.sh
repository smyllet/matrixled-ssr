#!/usr/bin/env bash
# Prints the versions of a component, from the lowest to the highest: those of
# its git tags <component>-vX.Y.Z[-pre] reachable from a commit.
#
#   component_versions.sh <webapp|renderer> <commit>
set -euo pipefail

component="$1"
commit="$2"

number='(0|[1-9][0-9]*)'
version="^$number\.$number\.$number(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?\$"

# sort -V only puts 1.0.0-rc.1 before 1.0.0 when it is written 1.0.0~rc.1.
git tag --merged "$commit" --list "$component-v*" | sed "s/^$component-v//" |
  { grep -E "$version" || true; } | sed 's/-/~/' | sort -V | sed 's/~/-/'
