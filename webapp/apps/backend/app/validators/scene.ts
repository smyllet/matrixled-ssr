import { boundedByProtocolMaximum } from '#validators/geometry'
import vine from '@vinejs/vine'
import type { Infer } from '@vinejs/vine/types'

const name = () => vine.string().minLength(3).maxLength(100)
const dimension = () => vine.number().positive().withoutDecimals()
const targetFps = () => vine.number().min(1).max(60)

/**
 * Strict: the configuration is JSON, where a number has no reason to be a string.
 */
const integer = () => vine.number({ strict: true }).withoutDecimals()

/**
 * Stores the NFC form, and bounds that form. Characters are code points: the
 * `maxLength` of VineJS counts an emoji twice.
 */
const normalizedText = vine.createRule<{ max: number }>((value, { max }, field) => {
  const text = (value as string).normalize('NFC')

  if ([...text].length > max) {
    field.report(
      'The {{ field }} field must not be greater than {{ max }} characters',
      'maxLength',
      field,
      { max }
    )
    return
  }

  field.mutate(text, field)
})

/**
 * No control character, line or paragraph separator, nor lone surrogate:
 * PostgreSQL refuses a NUL and a lone surrogate in jsonb.
 */
const singleLine = () =>
  vine
    .string()
    .regex(/^[^\p{Cc}\p{Zl}\p{Zp}\p{Cs}]+$/u)
    .use(normalizedText({ max: 500 }))

const color = () => vine.string().regex(/^#[0-9a-f]{6}$/i)

/**
 * The default of an absent `size` or `scroll` belongs to the renderer: neither
 * is filled in here.
 */
const textNode = () => ({
  type: vine.literal('text'),
  text: singleLine(),
  x: integer().range([-65_536, 65_536]),
  y: integer().range([-65_536, 65_536]),
  color: color(),
  size: vine.enum(['small', 'medium', 'large']).optional(),
  scroll: vine
    .object({
      direction: vine.enum(['left', 'right']),
      speed: integer().range([1, 200]),
    })
    .optional(),
})

/**
 * The node catalogue (docs/DATA-MODEL.md § Scene). A primitive is one more name
 * in the enum and one more branch in the group. An unknown type is reported by
 * the enum, on `type`, so the group has nothing to add.
 */
const sceneNode = () =>
  vine
    .object({ type: vine.enum(['text']) })
    .merge(
      vine.group([vine.group.if((node) => node.type === 'text', textNode())]).otherwise(() => {})
    )

/**
 * A factory, like every other reusable piece here: a schema instance carries
 * the rules applied to it, so sharing one across validators shares state that
 * is meant to be per-validator.
 */
const sceneConfig = () =>
  vine.object({
    version: vine.literal(1),
    nodes: vine.array(sceneNode()),
  })

export type SceneConfig = Infer<ReturnType<typeof sceneConfig>>

const sceneGeometrySchema = vine
  .object({
    width: dimension(),
    height: dimension(),
  })
  .use(boundedByProtocolMaximum())

/**
 * Pre-compiled once: `vine.validate({ schema })` rebuilds the validation
 * function on every call, and SceneService re-runs this on every geometry
 * patch.
 */
export const sceneGeometryValidator = vine.create(sceneGeometrySchema)

/**
 * `version` on the row and `status`-like observed fields don't exist on
 * Scene: everything here is genuinely settable by the owner.
 */
export const showSceneValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
})

export const createSceneValidator = vine.create(
  vine
    .object({
      name: name(),
      width: dimension(),
      height: dimension(),
      targetFps: targetFps().optional(),
      config: sceneConfig().optional(),
    })
    .use(boundedByProtocolMaximum())
)

export const patchSceneValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
  name: name().optional(),
  width: dimension().optional(),
  height: dimension().optional(),
  targetFps: targetFps().optional(),
  config: sceneConfig().optional(),
})

export const deleteSceneValidator = vine.create({
  params: vine.object({
    id: vine.string().uuid(),
  }),
})
