# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Read the specs first

`docs/` is the source of truth for where this project is going, and **it describes an architecture the code only
partly implements**. Reading the code alone will mislead you: the `Renderer` / `Device` / `Scene` model exists, but
the Go renderer draws nothing but text nodes and sends no status, the simulator sends no
`STATUS_UPDATE` and does not reconnect, and the firmware sends no `STATUS_UPDATE`, with its WiFi, platform address
and token compiled in.

Start with `docs/GLOSSARY.md` (short, and it prevents the main vocabulary confusion), then
`docs/ARCHITECTURE.md`. Decisions and their rejected alternatives live in `docs/adr/`.

The remaining work is tracked in GitHub issues, organised as 7 epics (#6–#12).

Specs are written in French; code, commits and issues are in English.

## Keep the specs and the issues current

The specs are deliberately **ahead** of the code. That only works if the gap closes over time instead of
widening, so treat documentation and issues as part of the change, not as follow-up work.

**When you change behaviour**, update the spec that describes it in the same change. If the code ends up
contradicting a spec, one of the two is wrong — decide which, and fix that one. Silently letting them diverge is
how the previous documentation ended up describing message formats that could not be implemented.

**When you make an architectural decision**, add an ADR in `docs/adr/` rather than burying the reasoning in a
commit message. Name the alternative you rejected and why. If the decision replaces an earlier one, mark the old
ADR `Remplacé par ADR-XXXX` instead of editing it — the point of the folder is that a decision can be reopened
by reading one file rather than redoing the analysis.

**When a piece of work is merged**, its sub-issue is closed and the matching checkbox ticked in the parent epic.
A pull request that covers every criterion says `Closes #N`, a partial one only `#N`. Sub-issues carry
`Depends on #N` lines and acceptance criteria; if the work turns out larger than the issue describes, it takes a
new issue rather than a quietly widened scope. An agent proposes to create an issue, close one or tick a
checkbox, and waits for the answer.

**The "Known hazards" section below is meant to shrink.** When you fix one of them, delete the entry and close
the issue it points at. An entry that stays after the problem is gone is worse than no entry.

## Commands

**There is no `package.json` at the repository root.** Each component has its own folder and its native tooling
([ADR-0025](docs/adr/0025-un-seul-depot.md)): `webapp/` is a pnpm + Turbo workspace, `renderer/` a Go module, `firmware/` a
PlatformIO project.
`hardware/` holds the 3D-printed parts of the enclosure, as CadQuery scripts run with `uv run`; see `hardware/README.md`.
`protocol/vectors/` holds the test vectors of the device protocol, shared by every implementation.
`protocol/control/` holds an example of each control-plane message, read by the tests of the backend and the renderer.

### Webapp

Run every command from `webapp/` — the only exception is `docker compose up -d`, which starts PostgreSQL from the
`compose.yml` at the root, on `127.0.0.1:5433`, and is a prerequisite to everything in this section.

```bash
cd webapp
pnpm install
pnpm dev          # backend (3333) + frontend (3000)
pnpm dev:lan      # same, with the frontend open to the local network; the backend stays on localhost
pnpm build
pnpm lint
pnpm typecheck
pnpm test
pnpm format        # rewrites
pnpm format:check  # reports, exits 1 — this is what CI runs
```

`typecheck`, `format:check` and `test` cover **both** packages; `lint` still only exercises the **backend**.
The frontend's `typecheck` runs `nuxt typecheck` (vue-tsc), which checks `.vue` templates as well as scripts —
that is what makes the end-to-end type safety below an actual check rather than a promise. It compiles the
backend sources the Tuyau registry pulls in, so it is a second, stricter reading of part of the backend too.
The `check` job of `.github/workflows/ci.yml` runs these four commands on every pull request, and fails when a committed generated
file (see below) is out of date. A green CI does not say the Nuxt app
*works* — the frontend tests cover plain TypeScript only, no component nor page — but it does say it compiles.

### Backend

From `webapp/apps/backend`, everything goes through `node ace`:

```bash
node ace serve --hmr
node ace migration:run
node ace generate:key
node ace user:create                       # prompts for an account; works even when sign-up is closed

node ace test                              # both suites
node ace test unit                         # one suite: unit | functional
node ace test --files="device"             # files matching a pattern
node ace test --tests="creates a device"   # a single test by title
```

Suites are declared in `adonisrc.ts`: `unit` (`tests/unit/**`, 2s timeout) and `functional`
(`tests/functional/**`, 30s timeout).

Tests run against `matrixled_test`, configured by `.env.test` — deliberately self-contained so the suite needs
no local `.env`. `tests/bootstrap.ts` refuses to start against a database whose name does not end in `_test`,
migrates once in `runnerHooks.setup` and truncates before every test.

Node 24.9 or later (`.nvmrc`; the control plane needs `shouldUpgradeCallback`), pnpm 10.

`minimumReleaseAge` in `pnpm-workspace.yaml` holds installs back to versions published at least three days ago.
A brand-new release therefore resolves to the previous one rather than failing — if a version you expect does
not appear, check its publication date before assuming the lockfile is stale.

### Frontend

From `webapp/apps/frontend`. Vitest runs the `app/**/*.spec.ts` files, without Nuxt, DOM nor PostgreSQL:

```bash
pnpm test                       # the whole suite
pnpm exec vitest run codec      # files matching a pattern
```

`docs/SIMULATOR.md` says how to run the simulator against the renderer. A new environment variable read by
`pnpm dev` must be added to `passThroughEnv` in `turbo.json`, or Turbo drops it.

### Renderer

From `renderer/`, with the Go version of `go.mod`. Its tests need neither PostgreSQL nor the webapp;
running it needs the platform, and the token declared as `PLATFORM_RENDERER_TOKEN` in the `.env` of the backend. The
`renderer` job of the CI runs the last four; `renderer/README.md` lists the environment variables.

```bash
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_... go run ./cmd/renderer   # listens on 127.0.0.1:8889
gofmt -l .                                            # lists the files to format, prints nothing when clean
go vet ./...
go test -race ./...
CGO_ENABLED=0 go build ./...
```

### Firmware

From `firmware/`, with the PlatformIO CLI. The tests run on the computer and need a C++ compiler, not a board. The
`firmware` job of the CI runs the first three; `firmware/README.md` covers flashing, the serial monitor and wiring.

```bash
pio test -e native                                    # lib/device_core; one suite: -f test_codec
cp include/settings.example.h include/settings.h      # ignored by git: WiFi, platform address, token
pio run                                               # builds the firmware
pio run -t upload && pio device monitor               # needs the board
```

Whatever can be decided without the board goes in `lib/device_core`, which includes no Arduino header; `src/` is a
thin adapter that no test covers. `include/settings.h` holds secrets: never print them to the serial log.

### Production images

`webapp/Dockerfile` and `renderer/Dockerfile`, run by `docker/compose.production.yml` behind a Traefik that is not part
of it. The smoke test runs that very file behind a throwaway Traefik, in its own Compose project; it needs Docker and
Node 24, and takes about 30 seconds once the build layers are cached:

```bash
docker/smoke_test.sh                                       # builds both images, checks them, removes everything
docker/smoke_test.sh <webapp version> <renderer version>   # same checks on existing images; `build` builds that one
.github/scripts/test.sh                                    # release scripts, without Docker nor network
```

The CI runs both on every pull request, and tests each changed component with the `latest` release of the other. `main.yml`
(push to `main`, both images) and `release.yml` (git tag `webapp-vX.Y.Z` or `renderer-vX.Y.Z`, that image only) call `ci.yml`,
then `publish.yml`, which tests the images before tagging them on GHCR
([ADR-0033](docs/adr/0033-images-publiees-par-la-ci.md), [ADR-0034](docs/adr/0034-une-version-par-composant.md)). Only the
latest webapp with the latest renderer is guaranteed: a breaking contract change accepts the old and the new, is released, then
drops the old. Their logic is in `.github/scripts/`. `docs/DEPLOYMENT.md` is the guide of the server and of releases.

The webapp image applies the migrations, then serves the API and the generated dashboard from `public/`
(`config/static.ts`, and `app/exceptions/handler.ts` for the pages). In development that folder does not exist, and `/`
is a 404.

## Definition of done

Implementation follows the [implement-feature](.claude/skills/implement-feature/SKILL.md) skill, review follows
[review-changes](.claude/skills/review-changes/SKILL.md). A change is done when:

- every acceptance criterion it covers has a test whose title starts with the criterion's identifier: `33-2` is
  the second criterion of issue #33, counted in the order of the issue. One that can only be checked by hand is
  named in the pull request;
- lint, format, typecheck and tests pass for every component it touches;
- interface strings exist in `en` and `fr`;
- specs, glossary and ADRs match the code, and the pull request names the issue it closes or advances.

## Architecture

### Generated files you must not hand-edit

Two code-generation mechanisms are active, and both produce **committed** files. Editing them by hand is always
wrong.

- **`database/schema.ts`** is generated from the migrations (Lucid `schemaGeneration`, configured in
  `config/database.ts`). Models do not declare their own columns — they extend the generated classes:
  `Device extends DeviceSchema`, `User extends compose(UserSchema, withAuthFinder(hash))`. After changing a
  migration, re-run `node ace migration:run` to regenerate it. Custom rules go in `database/schema_rules.ts`.
- **`.adonisjs/`** holds the Tuyau client registry and server-side controller/route manifests, regenerated on
  build and dev.

### End-to-end type safety

The frontend imports the backend as a workspace dependency (`@matrixled-ssr/backend`) and builds its API client
from the generated registry in `app/plugins/api.ts`. Calls are made by **route name**, not URL:

```ts
const { $api } = useNuxtApp()
const [data, error] = await $api.request('devices.index', {}).safe()
```

Route names come from the group/route `.as()` chain in `start/routes.ts`. Renaming a route breaks the frontend
at the type level; `pnpm typecheck` catches it, since Turbo rebuilds the backend registry first.

Turbo's `dependsOn: ["^build"]` exists precisely because the frontend cannot typecheck before the backend has
generated its registry.

The registry is exported as TypeScript **source**, and its types reach into the controllers, validators and
Lucid models — so a frontend typecheck compiles those backend files under the Nuxt program's own options. That
is why `nuxt.config.ts` sets `experimentalDecorators`, without which Lucid's decorators do not parse. See
[ADR-0023](docs/adr/0023-typecheck-du-frontend-par-vue-tsc.md).

### API response shape

`providers/api_provider.ts` installs a custom serializer on `HttpContext` that wraps every response in a `data`
key. Controllers are expected to return `serialize(SomeTransformer.transform(model))`, never a raw model —
transformers in `app/transformers/` control which fields are exposed.

### Renderer control plane

`/api/v1/renderer/control` is a WebSocket, and **it is not in `start/routes.ts`**. The Node server itself is
built by `createServerWithRendererControl` (`app/control_plane/renderer_control_server.ts`, on `ws`), which
diverts upgrades on that one path and leaves every other request to the router. Two places create the server
through it — `bin/server.ts` for the app, `tests/bootstrap.ts` for the functional suite — and anything that
changes how the HTTP server is created must keep both.

Three ordering constraints come with it:

- **Startup.** `bin/server.ts` imports the control plane from `app.starting`, never `app.booted`: it pulls in the
  models, and `User` captures the hash service at evaluation, before a `booted` hook has filled it. The suite has
  its own entrypoint, so `tests/functional/server_entrypoint.spec.ts` starts the real one.
- **Shutdown.** Node's `server.close()` waits for upgraded sockets, so the control connections must be closed
  first. `bin/server.ts` registers that close from `app.ready`, which makes it run before Adonis's own
  terminating hook. The event streams of the dashboards are closed there too, for the same reason.
- **Tests.** Presence, hellos and registries are handled off the request path. `tests/bootstrap.ts` waits for
  them before each test's migrations, whose Lucid advisory lock fails when a concurrent query splits it across two
  pooled connections.

After an accepted `renderer.hello`, `RegistrySync` (`app/control_plane/registry_sync.ts`) sends the renderer its whole
registry, then again on every change: the `SyncRendererRegistry` listener follows the domain events, and
`DeviceService.rotateCredential` calls it directly, because the new hash must leave before the secret is returned.

- A change that alters what `registry_reader.ts` reads must dispatch a device or scene event, after its commit.
  Otherwise the renderer keeps the old registry.
- Registries leave in the order they were read: always go through `RegistrySync`, never `socket.send`.
- A failed sync closes the connection with `1011`, so that the renderer reconnects and gets a fresh registry. It never
  fails the request that caused it.
- `providers/control_plane_provider.ts` imports the reader lazily, for the same reason as the startup constraint above.

Live connections are held in memory (`RendererConnections`), which is why the platform assumes a single Adonis
instance — see [ADR-0024](docs/adr/0024-canal-de-controle-sur-le-serveur-http.md).

### Backend conventions

- Subpath imports throughout: `#controllers/*`, `#models/*`, `#services/*`, `#validators/*`, `#policies/*`,
  `#transformers/*`, `#guards/*`, `#constants/*`, `#control_plane/*` (mapped in `package.json`).
- Controllers stay thin: validate with a VineJS validator, authorise with a Bouncer policy, delegate to a
  service. `app/controllers/devices_controller.ts` is the reference shape.
- Authorisation is owner-based via policies (`app/policies/device_policy.ts`).
- Three auth guards (`config/auth.ts`): `web` (session, the dashboard), `device` and `renderer` (bearer token,
  `app/guards/token_guard.ts`). Dashboard code reads the user through `auth.use('web')`, never `auth.user`,
  which is whichever guard authenticated last and is typed `User | Device | Renderer`.
- Primary keys are self-assigned UUIDs, generated in a `@beforeCreate` hook — `static selfAssignPrimaryKey = true`.
- The API is JSON-only: `force_json_response_middleware` is registered globally.

### Frontend

- **Nuxt runs as an SPA** (`ssr: false` in `nuxt.config.ts`), despite the project being named "SSR" — that name
  refers to server-side rendering of LED **frames**, not HTML.
- shadcn-nuxt components are auto-imported with a `Ui` prefix (`UiButton`, `UiTable`).
- In dev, `/api` is proxied to `http://localhost:3333/api` by Nitro; there is no CORS setup in dev.
- **The simulator** (`app/pages/simulator.vue`) sits on `app/lib/simulator/`: a pure codec, a WebSocket session, and
  the connection that leads to it — rotation, bootstrap, choice of the address —, none knowing Vue. The codec is
  written from the spec, never from the Go code: two independent implementations are what verifies the protocol.
  Frames go straight to the canvas, outside Vue's reactivity.
- All user-facing strings go through i18n (`i18n/locales/{en,fr}.json`).
- **A sheet holding a form must call `useReseedOnOpen(open, form[, seed])`.** A sheet unmounts its content when
  it closes and vee-validate drops the value of every field it sees unmount, so a form reopened comes back
  empty; the composable reseeds it — a creation form to its defaults, an edit form to the stored record.
- Cross-component refresh goes through the SSE notification channel, not a store and no longer Nuxt hooks:
  `useDashboardEvents()` (called once, in `layouts/default.vue`) subscribes to `users/<id>` and `platform`, and
  turns each event into a `refreshNuxtData()` of the matching list. It is the **only** refresh path — a
  component that mutates data must not invalidate anything locally. The stream opens and closes with that layout,
  never from a plugin: opened before the sign-in it is refused, and retries in vain. See
  `docs/PROTOCOL-DASHBOARD.md`.
- A submit button is disabled on `form.isSubmitting`, never `form.meta.value.pending`: the latter is also true
  while a blur validates, which swallows the very click that caused the blur.

## Known hazards

None open.

## Commits

Conventional commits, scoped by package: `feat(webapp.backend):`, `chore(webapp.frontend):`, `docs:`.
Git identity is configured at repository level only.
