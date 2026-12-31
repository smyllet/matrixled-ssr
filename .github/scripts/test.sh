#!/usr/bin/env bash
# Tests the release scripts in throwaway git repositories, with a fake docker and
# a fake gh. Needs neither the network nor Docker.
#
#   .github/scripts/test.sh
#
# Titles start with the criterion they check: 123-2 is the second one of #123.
set -euo pipefail

scripts="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
registry=ghcr.io/smyllet/matrixled-ssr

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.test
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.test
export GITHUB_REPOSITORY=smyllet/matrixled-ssr PARTNER_TRIES=1

# The fake registry is a folder: the file <image>:<tag> holds a digest and the
# commit it was built from. The file "down" makes every read fail.
mkdir "$work/bin"
export REGISTRY="$work/registry" CALLS="$work/calls" PATH="$work/bin:$PATH"
cat >"$work/bin/docker" <<'END'
#!/usr/bin/env bash
set -euo pipefail
file() { echo "$REGISTRY/${1##*/}"; }
case "$*" in
  "buildx imagetools inspect "*)
    if [ -e "$REGISTRY/down" ]; then echo "ERROR: unexpected status: 503" >&2; exit 1; fi
    if ! [ -e "$(file "$4")" ]; then echo "ERROR: $4: not found" >&2; exit 1; fi
    read -r digest revision <"$(file "$4")"
    case "$6" in
      *Manifest*) echo "{\"digest\":\"$digest\"}" ;;
      *) echo "$revision" ;;
    esac
    ;;
  "buildx imagetools create --tag "*)
    echo "tag ${5##*/} ${6##*@}" >>"$CALLS"
    echo "${6##*@} ${FAKE_REVISION:-none}" >"$(file "$5")"
    ;;
  "pull "*) echo "pull ${*: -1}" >>"$CALLS" ;;
  *) echo "unexpected: docker $*" >&2; exit 1 ;;
esac
END
cat >"$work/bin/gh" <<'END'
#!/usr/bin/env bash
if [ "$2" = view ]; then
  if [ -n "${FAKE_RELEASE:-}" ]; then echo "$FAKE_RELEASE"; exit 0; fi
  echo "${FAKE_GH_ERROR:-release not found}" >&2
  exit 1
fi
printf '%s\n' "$*" >>"$CALLS"
END
chmod +x "$work/bin/docker" "$work/bin/gh"

failures=0
# is <title> <actual> <expected>
is() {
  if [ "$2" = "$3" ]; then
    echo "  ok  $1"
  else
    printf 'FAILED  %s\n--- expected\n%s\n--- actual\n%s\n' "$1" "$3" "$2" >&2
    failures=$((failures + 1))
  fi
}
# has <title> <text> <part>
has() {
  if [[ "$2" = *"$3"* ]]; then is "$1" ok ok; else is "$1" "$2" "...$3..."; fi
}
# refuses <title> <part of the message> <command>...
refuses() {
  local title="$1" message="$2" output
  shift 2
  if output="$("$@" 2>&1)"; then is "$title" "succeeded: $output" "a failure"; else has "$title" "$output" "$message"; fi
}

# A new repository and an empty registry.
fresh() {
  rm -rf "$work/repository" "$REGISTRY"
  mkdir -p "$work/repository/docker" "$REGISTRY"
  : >"$CALLS"
  cd "$work/repository"
  git init --quiet --initial-branch=main
  cat >docker/smoke_test.sh <<'END'
#!/bin/sh
echo "smoke $*" >>"$CALLS"
END
  chmod +x docker/smoke_test.sh
  commit "chore: start" docker/start
}
# commit <subject> <file>...
commit() {
  local subject="$1" file
  shift
  for file in "$@"; do
    mkdir -p "$(dirname "$file")"
    echo "$subject" >>"$file"
  done
  git add .
  git commit --quiet --message "$subject"
  git update-ref refs/remotes/origin/main HEAD
}
publish() { echo "$2 ${3:-other}" >"$REGISTRY/$1"; }
revision() { git rev-parse HEAD; }

echo "Tags"
fresh
git tag webapp-v0.1.0
git tag renderer-v1.2.3-rc.1
is "123-1 a webapp tag releases the webapp" \
  "$("$scripts/release_tag.sh" webapp-v0.1.0)" $'component=webapp\nversion=0.1.0'
is "123-1 a renderer tag releases the renderer, pre-releases included" \
  "$("$scripts/release_tag.sh" renderer-v1.2.3-rc.1)" $'component=renderer\nversion=1.2.3-rc.1'
for tag in v1.2.3 firmware-v0.1.0 webapp-v01.2.3 webapp-v1.2.3-; do
  git tag "$tag"
  refuses "123-1 $tag is refused" "$tag" "$scripts/release_tag.sh" "$tag"
done
git switch --quiet --create elsewhere
git commit --quiet --allow-empty --message "not on main"
git tag webapp-v0.2.0
refuses "123-1 a tag outside main is refused" "is not on main" "$scripts/release_tag.sh" webapp-v0.2.0

echo "Images of a release"
fresh
publish renderer:latest sha256:renderer-latest
is "123-1 a webapp release builds the webapp only" \
  "$("$scripts/select_images.sh" 0.1.0 "$(revision)" webapp 2>/dev/null)" $'webapp=\nrenderer=sha256:renderer-latest'
publish webapp:latest sha256:webapp-latest
is "123-1 a renderer release builds the renderer only" \
  "$("$scripts/select_images.sh" 0.1.0 "$(revision)" renderer 2>/dev/null)" $'webapp=sha256:webapp-latest\nrenderer='
is "123-1 a commit of main builds both" \
  "$("$scripts/select_images.sh" sha-1234567 "$(revision)" "" 2>/dev/null)" $'webapp=\nrenderer='
publish webapp:0.1.0 sha256:webapp-kept "$(revision)"
is "123-1 a version already published is not built again" \
  "$("$scripts/select_images.sh" 0.1.0 "$(revision)" webapp 2>/dev/null)" \
  $'webapp=sha256:webapp-kept\nrenderer=sha256:renderer-latest'
publish webapp:0.1.0 sha256:webapp-kept another-commit
refuses "123-1 a version published from another commit is refused" "already published" \
  "$scripts/select_images.sh" 0.1.0 "$(revision)" webapp

echo "Tags of the images"
export WEBAPP_DIGEST=sha256:w RENDERER_DIGEST=sha256:r
fresh
publish renderer:latest sha256:r
COMPONENT=webapp "$scripts/tag_images.sh" 0.1.0 "$(revision)" 0.1 latest 2>/dev/null
is "123-1 a webapp release tags the webapp only" "$(cat "$CALLS")" \
  $'tag webapp:0.1.0 sha256:w\ntag webapp:0.1 sha256:w\ntag webapp:latest sha256:w'
fresh
COMPONENT="" "$scripts/tag_images.sh" sha-1234567 "$(revision)" main
is "123-1 a commit of main tags both, the fixed tag first" "$(cat "$CALLS")" \
  $'tag webapp:sha-1234567 sha256:w\ntag renderer:sha-1234567 sha256:r\ntag webapp:main sha256:w\ntag renderer:main sha256:r'
fresh
publish renderer:latest sha256:newer
refuses "123-3 no tag is set when the other component was released since the test" "Re-run all the jobs" \
  env COMPONENT=webapp "$scripts/tag_images.sh" 0.1.0 "$(revision)" latest
is "123-3 and the registry is untouched" "$(cat "$CALLS")" ""
fresh
publish renderer:latest sha256:r
publish webapp:0.1.0 sha256:first "$(revision)"
refuses "123-1 a fixed tag is never moved" "already published as sha256:first" \
  env COMPONENT=webapp "$scripts/tag_images.sh" 0.1.0 "$(revision)" latest
is "123-1 and no floating tag moves either" "$(cat "$CALLS")" ""

echo "Floating tags"
fresh
floating() { "$scripts/floating_tags.sh" "$@"; }
for tag in webapp-v0.1.0 webapp-v0.1.1 webapp-v0.2.0-rc.1 renderer-v0.1.0 renderer-v2.0.0 v9.0.0; do git tag "$tag"; done
is "123-2 the versions of the other component do not count" "$(floating webapp 0.1.1)" "0.1 latest"
is "123-2 an older version takes nothing back" "$(floating webapp 0.1.0)" ""
is "123-2 a pre-release gets none" "$(floating webapp 0.2.0-rc.1)" ""
is "123-2 an older line keeps its own tag, without 0" "$(floating renderer 0.1.0)" "0.1"
for tag in webapp-v1.0.0 webapp-v1.0.1 webapp-v1.1.0 webapp-v1.10.0; do git tag "$tag"; done
is "123-2 a fix of an older minor only gets X.Y" "$(floating webapp 1.0.1)" "1.0"
is "123-2 the highest version gets X.Y, X and latest" "$(floating webapp 1.10.0)" "1.10 1 latest"
git switch --quiet --create elsewhere
git commit --quiet --allow-empty --message "not on main"
git tag webapp-v3.0.0
is "123-2 a tag outside main does not count" "$(floating webapp 1.10.0)" "1.10 1 latest"

echo "Image of the other component"
partner() { "$scripts/partner_digest.sh" "$@" 2>/dev/null; }
fresh
short="$(git rev-parse HEAD | cut -c 1-7)"
refuses "123-3 without release nor image of the commit, the release fails" "is not published" \
  "$scripts/partner_digest.sh" webapp "$(revision)"
publish "renderer:sha-$short" sha256:commit "$(revision)"
is "123-3 without release, the image of the same commit is used" "$(partner webapp "$(revision)")" sha256:commit
publish renderer:latest sha256:latest
is "123-3 with a release, its latest image is used" "$(partner webapp "$(revision)")" sha256:latest
touch "$REGISTRY/down"
refuses "123-3 an error of the registry is not taken for no release" "Cannot inspect" \
  "$scripts/partner_digest.sh" webapp "$(revision)"

echo "Pull requests"
smoke() { "$scripts/smoke_with_latest.sh" HEAD^1; }
fresh
commit "feat: webapp" webapp/a
has "123-4 skipped with a message while the other has no release" "$(smoke)" "::notice::The webapp is not tested"
is "123-4 and nothing runs" "$(cat "$CALLS")" ""
publish webapp:latest sha256:w
publish renderer:latest sha256:r
smoke >/dev/null
is "123-4 a change of the webapp is tested with the latest renderer" "$(cat "$CALLS")" \
  "pull $registry/renderer:latest"$'\nsmoke build latest'
: >"$CALLS"
commit "feat: renderer" renderer/a
smoke >/dev/null
is "123-4 a change of the renderer is tested with the latest webapp" "$(cat "$CALLS")" \
  "pull $registry/webapp:latest"$'\nsmoke latest build'
: >"$CALLS"
commit "fix: docker" docker/a
smoke >/dev/null
is "123-4 a change in docker/ tests both" "$(grep smoke "$CALLS")" $'smoke build latest\nsmoke latest build'
: >"$CALLS"
commit "docs: other" docs/a renderer-notes/a
smoke >/dev/null
is "123-4 another change tests none" "$(cat "$CALLS")" ""
commit "feat: webapp again" webapp/a
touch "$REGISTRY/down"
refuses "123-4 an error of the registry is not taken for no release" "Cannot inspect" smoke

echo "Notes"
fresh
commit "feat: before (#1)" webapp/a
git tag webapp-v0.1.0
notes() { "$scripts/release_notes.sh" "$@"; }
compose() { printf '## Compose file\n\nhttps://raw.githubusercontent.com/smyllet/matrixled-ssr/%s/docker/compose.production.yml' "$1"; }
is "123-6 a first release says so" "$(notes webapp 0.1.0)" \
  $'First release of the webapp.\n\n'"$(compose webapp-v0.1.0)"
commit "feat: dashboard (#2)" webapp/a
git tag webapp-v0.2.0-rc.1
git tag renderer-v0.1.0
commit "feat: drawing (#3)" renderer/a
commit "feat: message (#4)" protocol/a renderer/a
commit "chore: bump @types/node" webapp/a
commit "docs: guide (#5)" docs/a
git tag webapp-v0.2.0
is "123-6 commits of the component and of protocol/ since its previous stable version, with their pull request" \
  "$(notes webapp 0.2.0)" "## Changes since webapp-v0.1.0

- chore: bump @&#8203;types/node
- feat: message ([#4](https://github.com/smyllet/matrixled-ssr/pull/4))
- feat: dashboard ([#2](https://github.com/smyllet/matrixled-ssr/pull/2))

$(compose webapp-v0.2.0)"
git tag webapp-v0.3.0-rc.2
commit "fix: last (#6)" webapp/a
git tag webapp-v0.3.0-rc.10
has "123-6 a pre-release starts from the previous one" "$(notes webapp 0.3.0-rc.10)" \
  $'since webapp-v0.3.0-rc.2\n\n- fix: last ([#6]'
git tag renderer-v0.1.1 webapp-v0.2.0
git tag renderer-v0.1.2 webapp-v0.2.0
has "123-6 a release without change says so" "$(notes renderer 0.1.2)" "No change in the renderer."

echo "GitHub Release"
fresh
release() {
  : >"$CALLS"
  "$scripts/create_release.sh" "$@"
  tail -n 1 "$CALLS" | sed 's/.* --latest/--latest/;s/^.*production.yml *//'
}
for tag in webapp-v0.1.0 webapp-v0.2.0 webapp-v0.3.0-rc.1 renderer-v0.1.0; do git tag "$tag"; done
is "123-7 the highest webapp gets the badge" "$(release webapp 0.2.0)" "--latest"
is "123-7 so does the highest renderer, whatever its number" "$(release renderer 0.1.0)" "--latest"
is "123-7 an older version does not" "$(release webapp 0.1.0)" "--latest=false"
is "123-7 nor a pre-release" "$(release webapp 0.3.0-rc.1)" "--latest=false --prerelease"
: >"$CALLS"
has "123-1 a release already created is left alone" \
  "$(FAKE_RELEASE=https://example.test "$scripts/create_release.sh" webapp 0.2.0)" "Already created"
refuses "123-1 an error of GitHub is not taken for no release" "HTTP 502" \
  env FAKE_GH_ERROR="HTTP 502" "$scripts/create_release.sh" webapp 0.2.0
is "123-1 and neither creates anything" "$(cat "$CALLS")" ""

if [ "$failures" -gt 0 ]; then
  echo "$failures failed" >&2
  exit 1
fi
echo "All checks passed"
