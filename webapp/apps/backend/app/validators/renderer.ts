import {
  HELLO_MAXIMUM_LIST_LENGTH,
  HELLO_MAXIMUM_PIXELS_PER_DEVICE,
  HELLO_MAXIMUM_VERSION_LENGTH,
} from '#constants/control'
import { RENDERER_ENDPOINT_MAXIMUM_LENGTH, RENDERER_MAXIMUM_ENDPOINTS } from '#constants/renderer'
import vine from '@vinejs/vine'
import type { Infer } from '@vinejs/vine/types'

const name = () => vine.string().minLength(3).maxLength(100)

/**
 * Text PostgreSQL can store: it refuses a NUL, and jsonb a lone surrogate.
 * Neither belongs in an identifier or an address, and letting one through would
 * read as a database failure, which the renderer retries forever.
 */
const printable = () => vine.string().regex(/^\P{C}+$/u)

/**
 * The transports a renderer announces itself on, bounded before persistence:
 * it is untrusted input, and Adonis cannot probe a NATed renderer to check
 * what it claims (docs/adr/0016-transports-declares-par-le-renderer.md).
 *
 * `require_tld` is off so that `ws://localhost:8889` — a renderer sharing the
 * host — is a legal declaration.
 *
 * A factory, like every other reusable piece here: a schema instance carries
 * the rules applied to it, so sharing one across validators shares state that
 * is meant to be per-validator.
 */
const rendererEndpoints = () =>
  vine
    .array(
      printable()
        .maxLength(RENDERER_ENDPOINT_MAXIMUM_LENGTH)
        .url({ protocols: ['ws', 'wss'], require_protocol: true, require_tld: false })
    )
    .minLength(1)
    .maxLength(RENDERER_MAXIMUM_ENDPOINTS)

/**
 * Types `renderers.endpoints` through database/schema_rules.ts, which is what
 * keeps the column off `any`. The list only ever arrives in a `renderer.hello`,
 * checked by `rendererHelloValidator`; on its own it is validated by the tests.
 */
export const rendererEndpointsValidator = vine.create(rendererEndpoints())

export type RendererEndpoints = Infer<ReturnType<typeof rendererEndpoints>>

/**
 * Strict: the message is JSON, where a number has no reason to be a string.
 */
const positiveInteger = () => vine.number({ strict: true }).min(1).withoutDecimals()

const rendererCapabilities = () =>
  vine.object({
    panel_types: vine.array(printable()).maxLength(HELLO_MAXIMUM_LIST_LENGTH),
    scene_schema_versions: vine.array(positiveInteger()).maxLength(HELLO_MAXIMUM_LIST_LENGTH),
    scene_nodes: vine.array(printable()).maxLength(HELLO_MAXIMUM_LIST_LENGTH),
    max_devices: positiveInteger(),
    max_pixels_per_device: positiveInteger().max(HELLO_MAXIMUM_PIXELS_PER_DEVICE),
  })

/**
 * Types `renderers.capabilities` through database/schema_rules.ts. Stored as
 * declared, snake_case included.
 */
export type RendererCapabilities = Infer<ReturnType<typeof rendererCapabilities>>

/**
 * The payload of `renderer.hello` (docs/PROTOCOL-CONTROL.md). Untrusted input,
 * bounded before persistence; an unknown field is dropped. What the spec leaves
 * unbounded — the length of a capability name — is bounded by the size of the
 * message (`CONTROL_MAXIMUM_PAYLOAD`).
 */
export const rendererHelloValidator = vine.create({
  version: printable().maxLength(HELLO_MAXIMUM_VERSION_LENGTH),
  protocol_versions: vine.array(positiveInteger()).maxLength(HELLO_MAXIMUM_LIST_LENGTH),
  capabilities: rendererCapabilities(),
  endpoints: rendererEndpoints(),
})

export type RendererHello = Infer<typeof rendererHelloValidator>

/**
 * `version`, `capabilities`, `endpoints`, `status` and `lastSeenAt` are
 * declared by the renderer on the control plane or derived from its
 * connection. None of them is accepted from an HTTP request. See
 * docs/DATA-MODEL.md.
 */
export const showRendererValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
})

export const createRendererValidator = vine.create({
  name: name(),
})

export const patchRendererValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
  name: name().optional(),
})

export const deleteRendererValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
})

export const rotateRendererTokenValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
})
