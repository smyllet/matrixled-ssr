#!/usr/bin/env bash
# Runs compose.production.yml behind a throwaway Traefik and checks issue #109.
#
#   docker/smoke_test.sh                                builds both images
#   docker/smoke_test.sh <webapp version> <renderer version>
#
# A version is the tag of an image already built or published, or "build" for the
# working copy. An image already on this machine is not pulled again, and those it
# builds are removed on exit.
#
# Needs Docker and Node 24. Everything lives in a Compose project of its own,
# removed on exit with its volumes. SMOKE_PORT changes the port of the proxy.
set -euo pipefail
cd "$(dirname "$0")"

export COMPOSE_PROJECT_NAME="matrixled-smoke-$$"
export SMOKE_PORT="${SMOKE_PORT:-18443}"
export WEBAPP_VERSION="${1:-build}"
export RENDERER_VERSION="${2:-build}"
if [ $# -ne 0 ] && [ $# -ne 2 ]; then
  echo "usage: smoke_test.sh [<webapp version> <renderer version>]" >&2
  exit 2
fi
to_build=()
if [ "$WEBAPP_VERSION" = build ]; then
  WEBAPP_VERSION="smoke-$$"
  to_build+=(webapp)
fi
if [ "$RENDERER_VERSION" = build ]; then
  RENDERER_VERSION="smoke-$$"
  to_build+=(renderer)
fi

export MATRIXLED_DOMAIN=localhost
export RENDERER_DOMAIN=renderer.localhost
export TRAEFIK_NETWORK="$COMPOSE_PROJECT_NAME-traefik"
export SIGNUP_ENABLED=true
APP_KEY="$(openssl rand -hex 32)"
DB_PASSWORD="$(openssl rand -hex 16)"
PLATFORM_RENDERER_TOKEN="mxr_$(openssl rand -hex 6)_$(openssl rand -hex 32)"
export APP_KEY DB_PASSWORD PLATFORM_RENDERER_TOKEN

webapp_image="ghcr.io/smyllet/matrixled-ssr/webapp:$WEBAPP_VERSION"
renderer_image="ghcr.io/smyllet/matrixled-ssr/renderer:$RENDERER_VERSION"
work="$(mktemp -d)"

compose() { docker compose -f compose.production.yml -f compose.smoke.yml "$@"; }

client() {
  # The certificate of the proxy is self-signed.
  SMOKE_ORIGIN="https://localhost:$SMOKE_PORT" SMOKE_STATE="$work/state.json" \
    NODE_TLS_REJECT_UNAUTHORIZED=0 NODE_NO_WARNINGS=1 node smoke_client.mjs "$@"
}

passed() { echo "  ok  $*"; }

failed() {
  echo "FAILED  $*" >&2
  exit 1
}

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then compose logs --tail 40 >&2 || true; fi
  compose down --volumes --remove-orphans >/dev/null 2>&1 || true
  docker network rm "$TRAEFIK_NETWORK" >/dev/null 2>&1 || true
  for component in "${to_build[@]}"; do
    docker image rm "ghcr.io/smyllet/matrixled-ssr/$component:smoke-$$" >/dev/null 2>&1 || true
  done
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT

# Waits for the proxy to route to a container that has just become healthy. Each
# try is short: the proxy may still be dialling the container it replaces.
wait_for() {
  for _ in $(seq 100); do
    if curl -ksf --max-time 2 -o /dev/null "https://localhost:$SMOKE_PORT$1"; then return; fi
    sleep 0.2
  done
  failed "$1 does not answer through the proxy"
}

# The renderer answers 503 until it has a registry, then 426 to a plain request.
wait_for_renderer() {
  for _ in $(seq 100); do
    code="$(curl -ks --max-time 2 -o /dev/null -w '%{http_code}' \
      --resolve "$RENDERER_DOMAIN:$SMOKE_PORT:127.0.0.1" "https://$RENDERER_DOMAIN:$SMOKE_PORT/" || true)"
    if [ "$code" = 426 ]; then return; fi
    sleep 0.2
  done
  failed "the renderer answers $code through the proxy"
}

start() {
  compose up --detach --wait --quiet-pull "$@" 2>"$work/up.log" || {
    cat "$work/up.log" >&2
    failed "docker compose up $*"
  }
}

default_images="$(
  unset WEBAPP_VERSION RENDERER_VERSION
  MATRIXLED_VERSION=old compose config --images
)"
chosen_images="$(WEBAPP_VERSION=1.2.3 RENDERER_VERSION=4.5.6 compose config --images)"
for image in webapp:latest renderer:latest; do
  grep -qx "ghcr.io/smyllet/matrixled-ssr/$image" <<<"$default_images" || failed "123-5: $image is not the default"
done
for image in webapp:1.2.3 renderer:4.5.6; do
  grep -qx "ghcr.io/smyllet/matrixled-ssr/$image" <<<"$chosen_images" || failed "123-5: $image is not used"
done
passed "123-5: each image has its own version, latest by default"

if [ ${#to_build[@]} -gt 0 ]; then
  echo "Building: ${to_build[*]}"
  builds=()
  for component in "${to_build[@]}"; do
    # As the CI does. The value is constant, to keep the layers cached.
    options=(--label org.opencontainers.image.version=smoke)
    if [ "$component" = renderer ]; then options+=(--build-arg VERSION=smoke); fi
    docker buildx build --quiet --load --tag "ghcr.io/smyllet/matrixled-ssr/$component:smoke-$$" \
      "${options[@]}" "../$component" >/dev/null &
    builds+=($!)
  done
  for build in "${builds[@]}"; do wait "$build"; done
fi

echo "Images"
for image in "$webapp_image" "$renderer_image"; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull --quiet "$image" >/dev/null
  mkdir "$work/image"
  docker save "$image" | tar -x -C "$work/image"
  # Every layer, and not only the final files: a deleted file stays in its layer.
  find "$work/image/blobs" -type f | while read -r blob; do
    tar -tf "$blob" 2>/dev/null || true
  done | grep -v '^usr/local/lib/node_modules/npm/' >"$work/files" # From the base image.
  rm -rf "$work/image"
  [ "$(wc -l <"$work/files")" -gt 10 ] || failed "109-7: could not list the files of $image"
  if grep -E '(^|/)(\.env[^/]*|\.git|settings\.h|\.npmrc|id_[a-z0-9]+|[^/]+\.key)/?$' "$work/files"; then
    failed "109-7: $image contains the files above"
  fi
  if docker history --no-trunc --format '{{.CreatedBy}}' "$image" |
    grep -iE '(app_key|password|token|secret)[a-z_]*='; then
    failed "109-7: the history of $image sets a secret"
  fi
  if docker image inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$image" |
    grep -iE '^[a-z_]*(key|password|token|secret)'; then
    failed "109-7: $image declares a secret"
  fi
  user="$(docker image inspect --format '{{.Config.User}}' "$image")"
  case "$user" in '' | root | 0 | 0:*) failed "$image runs as root" ;; esac
done
passed "109-7: no secret in the files, layers, history and environment of the images"

echo "First deployment"
docker network create "$TRAEFIK_NETWORK" >/dev/null
start
webapp="$(compose ps -q matrixled-webapp)"
docker logs "$webapp" >"$work/webapp.log" 2>&1
migrated="$(grep -n 'Migrated in' "$work/webapp.log" | head -1 | cut -d: -f1 || true)"
serving="$(grep -n 'started HTTP server' "$work/webapp.log" | head -1 | cut -d: -f1 || true)"
[ -n "$migrated" ] && [ -n "$serving" ] && [ "$migrated" -lt "$serving" ] ||
  failed "109-4: migrations (line $migrated) then server (line $serving) expected in the log"
passed "109-4: the migrations ran before the server"

if compose run --rm --no-deps -e DB_PORT=1 matrixled-webapp >"$work/refused.log" 2>&1; then
  failed "109-4: the webapp started without its database"
elif grep -q 'started HTTP server' "$work/refused.log"; then
  failed "109-4: the server started after a failed migration"
fi
passed "109-4: a failed migration keeps the server from starting"

wait_for /health/live
client origin
wait_for_renderer
client device
# The CI and this script label an image with its version. Any other local build has no label.
renderer_version="$(docker image inspect \
  --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$renderer_image")"
client renderer-version "${renderer_version:-dev}"

for service in matrixled-webapp matrixled-renderer matrixled-postgres; do
  container="$(compose ps -q "$service")"
  [ -z "$(docker port "$container")" ] || failed "109-6: $service publishes a port"
done
networks="$(docker inspect -f '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}' \
  "$(compose ps -q matrixled-postgres)")"
[ "$networks" = "${COMPOSE_PROJECT_NAME}_default " ] || failed "109-6: PostgreSQL is on $networks"
passed "109-6: only the proxy publishes a port, and PostgreSQL is not on its network"

echo "Stop"
client stop "$webapp"

echo "Recreation"
# The webapp is still stopped: the renderer has nothing but its state folder.
start --force-recreate --no-deps matrixled-renderer
wait_for_renderer
client device-offline
start --force-recreate
wait_for /health/live
grep -q 'Already up to date' < <(docker logs "$(compose ps -q matrixled-webapp)" 2>&1) ||
  failed "109-4: the second deployment did not run the migrations"
passed "109-4: the second deployment ran them again, with nothing to apply"
client resources 109-5 "the account, the device and the scene survive the recreation"

echo "Backup and restoration"
compose exec -T matrixled-postgres \
  pg_dump --username=matrixled --dbname=matrixled --format=custom >"$work/matrixled.dump"
compose down --volumes >/dev/null 2>&1
start matrixled-postgres
compose exec -T matrixled-postgres \
  pg_restore --username=matrixled --dbname=matrixled --exit-on-error <"$work/matrixled.dump"
start
wait_for /health/live
client resources 109-8 "the backup restored in an empty database has the device and the scene"
wait_for_renderer
client device

echo "All checks passed in $SECONDS s"
