#!/usr/bin/env bash
# Prints the digest of the image a release is tested with: the latest of the
# other component or, while it has no stable release, its image from the same
# commit of main.
#
#   partner_digest.sh <webapp|renderer> <revision>
#
# That last image is published by main.yml, which may still be running: it is
# waited for, PARTNER_TRIES times 30 s, then the script fails.
set -euo pipefail

component="$1"
revision="$2"
case "$component" in
  webapp) other=renderer ;;
  renderer) other=webapp ;;
  *)
    echo "::error::Unknown component: $component" >&2
    exit 1
    ;;
esac

published="$(dirname "$0")/published_digest.sh"
image="ghcr.io/smyllet/matrixled-ssr/$other"

digest="$("$published" "$image:latest")"
if [ -n "$digest" ]; then
  echo "Tested with $image:latest" >&2
  echo "$digest"
  exit 0
fi

tries="${PARTNER_TRIES:-40}"
for ((try = 1; try <= tries; try++)); do
  digest="$("$published" "$image:sha-${revision::7}" "$revision")"
  if [ -n "$digest" ]; then
    echo "The $other has no release: tested with $image:sha-${revision::7}" >&2
    echo "$digest"
    exit 0
  fi
  if ((try < tries)); then
    echo "Waiting for $image:sha-${revision::7}" >&2
    sleep 30
  fi
done
echo "::error::The $other has no release, and $image:sha-${revision::7} is not published." \
  "Once the Main workflow has succeeded on this commit, re-run this one." >&2
exit 1
