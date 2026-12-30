# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

# The compiled backend and the generated dashboard, served on one origin.
# Everything runs on the platform of the builder: the final stage only copies,
# so an arm64 image needs no emulation.

FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS build
WORKDIR /src
ENV CI=true NUXT_TELEMETRY_DISABLED=1
RUN corepack enable

# Downloaded from the lockfile alone, so that this layer survives code changes.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm fetch

COPY . .
RUN pnpm install --frozen-lockfile --offline

# NODE_ENV=test loads .env.test: the build boots the application, which refuses
# to start without its environment. Nothing of it reaches the build folder.
RUN cd apps/backend && NODE_ENV=test node ace build
RUN pnpm --filter @matrixled-ssr/frontend generate

# Nuxt prerenders one HTML file per page, in a folder that would redirect
# `/login` to `/login/`. The backend answers every page with a single one: the
# fallback, which preloads no page in particular.
RUN cd apps/frontend/.output/public \
  && mv 200.html index.html \
  && rm 404.html \
  && find . -mindepth 2 -name index.html -delete \
  && find . -type d -empty -delete

FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS dependencies
WORKDIR /src
ENV CI=true
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/backend/package.json apps/backend/
# @ast-grep/napi comes with the assembler, a build tool, and is the only native
# binary. Any other would be built for the wrong platform: fail rather than ship it.
RUN pnpm install --frozen-lockfile --prod --filter @matrixled-ssr/backend \
  && rm -rf node_modules/.pnpm/@ast-grep+napi* \
  && test -z "$(find node_modules -name '*.node' | tee /dev/stderr)"

FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f
# The links between the packages are relative: the tree of the workspace is kept.
WORKDIR /app/apps/backend
ENV NODE_ENV=production HOST=0.0.0.0 PORT=3333 TZ=UTC LOG_LEVEL=info SESSION_DRIVER=cookie

# Owned by root, and run by another user who cannot change it.
COPY --from=dependencies /src/node_modules /app/node_modules
COPY --from=dependencies /src/apps/backend/node_modules ./node_modules
COPY --from=build /src/apps/backend/build ./
COPY --from=build /src/apps/frontend/.output/public ./public
COPY --chmod=755 docker-entrypoint.sh /usr/local/bin/matrixled-entrypoint

USER node
EXPOSE 3333
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --start-interval=2s \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:3333/health/live"]
ENTRYPOINT ["matrixled-entrypoint"]
