import type { TypedSchema } from 'vee-validate'
import z from 'zod'

/**
 * The bounds of the API (`app/validators/scene.ts` in the backend), described in
 * docs/DATA-MODEL.md § Le nœud `text`.
 */
export const TEXT_MAXIMUM_LENGTH = 500
export const COORDINATE_LIMIT = 65_536
export const MAXIMUM_SPEED = 200

export const SIZES = ['small', 'medium', 'large'] as const
export const SCROLLS = ['fixed', 'left', 'right'] as const

type Size = (typeof SIZES)[number]
type Scroll = (typeof SCROLLS)[number]

/** A scene configuration as the API returns it: an optional field may also be `null`. */
export interface SceneConfig {
  version: 1
  nodes: {
    type: 'text'
    text: string
    x: number
    y: number
    color: string
    size?: Size | null
    scroll?: { direction: 'left' | 'right'; speed: number } | null
  }[]
}

export interface TextValues {
  text: string
  x: number
  y: number
  color: string
  size: Size
  scroll: Scroll
  /** Kept while the text is fixed, so that scrolling it again finds its speed back. */
  speed: number
}

export const NEW_TEXT: Readonly<TextValues> = {
  text: '',
  x: 0,
  y: 0,
  color: '#ffffff',
  size: 'medium',
  scroll: 'fixed',
  speed: 20,
}

export function toFormValues(config: SceneConfig): { nodes: TextValues[] } {
  return {
    nodes: config.nodes.map(({ text, x, y, color, size, scroll }) => ({
      text,
      x,
      y,
      color,
      size: size ?? 'medium',
      scroll: scroll?.direction ?? 'fixed',
      speed: scroll?.speed ?? NEW_TEXT.speed,
    })),
  }
}

const COLOR = /^#[0-9a-f]{6}$/i

export function isColor(value: unknown): value is string {
  return typeof value === 'string' && COLOR.test(value)
}

export interface SceneFormMessages {
  required: string
  textTooLong: string
  textCharacters: string
  color: string
}

/**
 * The rules of the API, so that a refusal by the server stays the exception.
 */
export function sceneFormSchema(messages: SceneFormMessages) {
  const text = z
    .string()
    .trim()
    .normalize('NFC')
    .superRefine((value, context) => {
      const refuse = (message: string) => context.addIssue({ code: 'custom', message })

      if (value === '') return refuse(messages.required)

      if (/[\p{Cc}\p{Zl}\p{Zp}\p{Cs}]/u.test(value)) refuse(messages.textCharacters)

      // Code points, as the API counts them: `length` counts an emoji twice.
      if ([...value].length > TEXT_MAXIMUM_LENGTH) refuse(messages.textTooLong)
    })

  const coordinate = z.number().int().min(-COORDINATE_LIMIT).max(COORDINATE_LIMIT)

  const common = {
    text,
    x: coordinate,
    y: coordinate,
    color: z.string().trim().regex(COLOR, messages.color),
    size: z.enum(SIZES),
  }

  /**
   * A union rather than a refinement of the whole node, which Zod would skip as
   * long as another field is invalid. The speed of a fixed text is not checked,
   * being neither visible nor sent, but it is declared: Zod would strip it from
   * the initial values, which vee-validate passes through this schema.
   */
  const node = z.discriminatedUnion('scroll', [
    z.object({ ...common, scroll: z.literal('fixed'), speed: z.unknown() }),
    z.object({
      ...common,
      scroll: z.enum(['left', 'right']),
      speed: z.number().int().min(1).max(MAXIMUM_SPEED),
    }),
  ])

  return z.object({ nodes: z.array(node) })
}

export type ValidSceneForm = z.output<ReturnType<typeof sceneFormSchema>>

type TypedSceneForm = TypedSchema<
  Partial<z.input<ReturnType<typeof sceneFormSchema>>>,
  ValidSceneForm
>

export function toSceneConfig({ nodes }: ValidSceneForm): SceneConfig {
  return {
    version: 1,
    nodes: nodes.map((node) => ({
      type: 'text',
      text: node.text,
      x: node.x,
      y: node.y,
      color: node.color,
      size: node.size,
      ...(node.scroll !== 'fixed' && { scroll: { direction: node.scroll, speed: node.speed } }),
    })),
  }
}

const FORM_FIELDS: Record<string, keyof TextValues> = {
  'text': 'text',
  'x': 'x',
  'y': 'y',
  'color': 'color',
  'size': 'size',
  'scroll': 'scroll',
  'scroll.direction': 'scroll',
  'scroll.speed': 'speed',
}

/**
 * The form field showing what the API calls `config.nodes.1.scroll.speed`, or
 * null when the form shows none.
 */
function formFieldOf(apiField: string, nodes: ValidSceneForm['nodes']): string | null {
  const [, index, name] = /^config\.nodes\.(\d+)\.(.+)$/.exec(apiField) ?? []
  const node = nodes[Number(index)]
  const field = name === undefined ? undefined : FORM_FIELDS[name]

  if (!node || !field || (field === 'speed' && node.scroll === 'fixed')) return null

  return `nodes[${index}].${field}`
}

/**
 * Sorts the errors of a refused configuration between the fields of the form and
 * the messages that belong to none of them.
 */
export function placeErrors(
  errors: { field: string; message: string }[],
  nodes: ValidSceneForm['nodes']
) {
  const fields: Record<string, string> = {}
  const others: string[] = []

  for (const { field, message } of errors) {
    const formField = formFieldOf(field, nodes)

    if (formField) fields[formField] ??= message
    else others.push(message)
  }

  return { fields, others }
}

/** What the API refused, text by text: a text that moves takes its refusals along. */
export type Refusals = { field: keyof TextValues; value: unknown; message: string }[][]

/** Reads the `fields` of `placeErrors` against the values the form holds at that time. */
export function toRefusals(
  fields: Record<string, string>,
  nodes: Partial<Record<keyof TextValues, unknown>>[]
): Refusals {
  return nodes.map((node, index) =>
    (Object.keys(node) as (keyof TextValues)[]).flatMap((field) => {
      const message = fields[`nodes[${index}].${field}`]

      return message === undefined ? [] : [{ field, value: node[field], message }]
    })
  )
}

/**
 * The refusals whose field still holds the refused value, by form field. The speed
 * of a fixed text is left out: its field is hidden, and it is not sent.
 */
export function standingRefusals(
  refusals: Refusals,
  nodes: Partial<Record<keyof TextValues, unknown>>[]
): Record<string, string> {
  return Object.fromEntries(
    refusals.flatMap((refused, index) =>
      refused
        .filter(({ field, value }) => nodes[index]?.[field] === value)
        .filter(({ field }) => field !== 'speed' || nodes[index]?.scroll !== 'fixed')
        .map(({ field, message }) => [`nodes[${index}].${field}`, message])
    )
  )
}

/**
 * Makes a schema report the refusals of the API too, each one as long as its field
 * holds the refused value. vee-validate replaces the messages of the whole form
 * at every change: a schema ignoring the refusals would erase them all.
 */
export function withRefusals(schema: TypedSceneForm, refusals: () => Refusals): TypedSceneForm {
  return {
    ...schema,

    async parse(values, context) {
      const result = await schema.parse(values, context)
      const standing = Object.entries(standingRefusals(refusals(), values.nodes ?? [])).map(
        ([path, message]) => ({ path, errors: [message] })
      )

      return standing.length === 0 ? result : { errors: [...result.errors, ...standing] }
    },
  }
}
