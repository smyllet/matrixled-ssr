import { describe, expect, it } from 'vitest'
import type { SceneConfig, TextValues, ValidSceneForm } from './form'
import { toTypedSchema } from '../../utils/typedSchema'
import {
  NEW_TEXT,
  placeErrors,
  sceneFormSchema,
  toFormValues,
  toRefusals,
  toSceneConfig,
  withRefusals,
} from './form'

const schema = sceneFormSchema({
  required: 'required',
  textTooLong: 'too long',
  textCharacters: 'characters',
  color: 'color',
})

const valid: TextValues = { ...NEW_TEXT, text: 'Clock' }

/** The first message of each invalid field, by path. */
function errorsOf(...nodes: object[]) {
  const { error } = schema.safeParse({ nodes })

  return Object.fromEntries(
    (error?.issues ?? []).map(({ path, message }) => [path.join('.'), message])
  )
}

describe('conversion', () => {
  it('108-2 shows again exactly what was saved', () => {
    const config: SceneConfig = {
      version: 1,
      nodes: [
        { type: 'text', text: 'Cœur', x: -3, y: 9, color: '#40D0ff', size: 'large' },
        {
          type: 'text',
          text: 'Été à Nîmes',
          x: 64,
          y: 16,
          color: '#ffb020',
          size: 'small',
          scroll: { direction: 'right', speed: 35 },
        },
      ],
    }

    expect(toSceneConfig(schema.parse(toFormValues(config)))).toEqual(config)
  })

  it.each([{}, { size: null, scroll: null }])('108-2 reads %o as medium and fixed', (absent) => {
    const { nodes } = toFormValues({
      version: 1,
      nodes: [{ type: 'text', text: 'Clock', x: 0, y: 0, color: '#ffffff', ...absent }],
    })

    expect(nodes[0]).toMatchObject({ size: 'medium', scroll: 'fixed' })
  })

  it('sends a fixed text without its speed, whatever is left in it', () => {
    const form = schema.parse({ nodes: [{ ...valid, speed: undefined }] })

    expect(toSceneConfig(form).nodes[0]).not.toHaveProperty('scroll')
  })
})

describe('validation', () => {
  it('keeps the speed of a fixed text in the form', () => {
    expect(schema.parse({ nodes: [valid] }).nodes[0]).toEqual(valid)
  })

  it('trims and normalizes the text as the API does', () => {
    const { nodes } = schema.parse({ nodes: [{ ...valid, text: ' \tE\u0301te\u0301\n' }] })

    expect(nodes[0]!.text).toBe('\u00c9t\u00e9')
  })

  it.each([
    ['500 emojis', '😀'.repeat(500)],
    ['500 decomposed letters', 'e\u0301'.repeat(500)],
    ['a joined emoji', '👩‍🚀'],
  ])('accepts %s', (_, text) => {
    expect(errorsOf({ ...valid, text })).toEqual({})
  })

  it.each([
    ['an empty text', '', 'required'],
    ['spaces', ' \n ', 'required'],
    ['501 characters', 'a'.repeat(501), 'too long'],
    ['a line break', 'a\nb', 'characters'],
    ['a NUL', 'a\0b', 'characters'],
    ['a line separator', 'a\u2028b', 'characters'],
    ['a paragraph separator', 'a\u2029b', 'characters'],
    ['a lone surrogate', 'a\ud800b', 'characters'],
  ])('refuses %s', (_, text, message) => {
    expect(errorsOf({ ...valid, text })).toEqual({ 'nodes.0.text': message })
  })

  it.each([
    { x: -65_536, y: 65_536 },
    { scroll: 'left', speed: 1 },
    { scroll: 'right', speed: 200 },
    { color: '#FFb020' },
  ])('accepts %o', (fields) => {
    expect(errorsOf({ ...valid, ...fields })).toEqual({})
  })

  it.each([
    ['x', { x: -65_537 }],
    ['x', { x: 1.5 }],
    ['y', { y: 65_537 }],
    ['y', { y: undefined }],
    ['color', { color: '#fff' }],
    ['color', { color: 'red' }],
    ['speed', { scroll: 'left', speed: 0 }],
    ['speed', { scroll: 'left', speed: 201 }],
    ['speed', { scroll: 'right', speed: undefined }],
  ])('refuses, on %s, %o', (field, fields) => {
    expect(Object.keys(errorsOf({ ...valid, ...fields }))).toEqual([`nodes.0.${field}`])
  })

  it('reports every invalid field of every text at once', () => {
    const errors = errorsOf(
      { ...valid, text: '', scroll: 'left', speed: 0 },
      { ...valid, color: '' }
    )

    expect(Object.keys(errors).toSorted()).toEqual([
      'nodes.0.speed',
      'nodes.0.text',
      'nodes.1.color',
    ])
  })
})

describe('placeErrors', () => {
  const nodes: ValidSceneForm['nodes'] = [
    { ...valid, scroll: 'fixed' },
    { ...valid, scroll: 'left' },
  ]

  it.each([
    ['config.nodes.0.text', 'nodes[0].text'],
    ['config.nodes.0.x', 'nodes[0].x'],
    ['config.nodes.1.color', 'nodes[1].color'],
    ['config.nodes.1.scroll', 'nodes[1].scroll'],
    ['config.nodes.1.scroll.direction', 'nodes[1].scroll'],
    ['config.nodes.1.scroll.speed', 'nodes[1].speed'],
  ])('108-3 shows an error on %s under %s', (field, formField) => {
    expect(placeErrors([{ field, message: 'Refused' }], nodes)).toEqual({
      fields: { [formField]: 'Refused' },
      others: [],
    })
  })

  it.each([
    'config',
    'config.version',
    'config.nodes',
    'config.nodes.1.type',
    'config.nodes.2.text',
    'config.nodes.0.scroll.speed',
    'params.id',
  ])('108-3 keeps an error on %s, which no field shows', (field) => {
    expect(placeErrors([{ field, message: 'Refused' }], nodes)).toEqual({
      fields: {},
      others: ['Refused'],
    })
  })
})

describe('withRefusals', () => {
  const refused = [valid, { ...valid, text: 'Date', x: 7 }]
  const refusals = toRefusals({ 'nodes[0].text': 'no clock', 'nodes[1].x': 'no 7' }, refused)

  const errorsWith = async (nodes: Partial<TextValues>[], known = refusals) => {
    const { errors } = await withRefusals(toTypedSchema(schema), () => known).parse({
      nodes: nodes as TextValues[],
    })

    return Object.fromEntries(errors.map(({ path, errors: [message] }) => [path, message]))
  }

  it('108-3 keeps every refusal when another field changes', async () => {
    const nodes = [valid, { ...refused[1], y: 5 }]

    expect(await errorsWith(nodes)).toEqual({ 'nodes[0].text': 'no clock', 'nodes[1].x': 'no 7' })
  })

  it('108-3 drops only the refusal of the field that changes', async () => {
    expect(await errorsWith([{ ...valid, text: 'Hour' }, refused[1]!])).toEqual({
      'nodes[1].x': 'no 7',
    })
  })

  it('108-3 keeps the refusals while another field is invalid', async () => {
    expect(await errorsWith([{ ...valid, y: undefined }, refused[1]!])).toMatchObject({
      'nodes[0].text': 'no clock',
      'nodes[0].y': expect.any(String),
      'nodes[1].x': 'no 7',
    })
  })

  it('108-3 forgets the refused speed of a text made fixed, not of a scrolling one', async () => {
    const scrolling: TextValues = { ...valid, scroll: 'left', speed: 35 }
    const known = toRefusals({ 'nodes[0].speed': 'too fast' }, [scrolling])

    expect(await errorsWith([{ ...scrolling, scroll: 'right' }], known)).toEqual({
      'nodes[0].speed': 'too fast',
    })
    expect(await errorsWith([{ ...scrolling, scroll: 'fixed' }], known)).toEqual({})
  })

  it('108-3 lets a corrected form through, with its values', async () => {
    const nodes = [{ ...valid, text: 'Hour' }]
    const result = await withRefusals(toTypedSchema(schema), () => refusals).parse({ nodes })

    expect(result).toEqual({ value: { nodes }, errors: [] })
  })
})
