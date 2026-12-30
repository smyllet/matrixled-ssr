import { describe, expect, it } from 'vitest'
import { errorCode, isMissing, validationErrors, validationMessage } from './apiErrors'

const refusal = (error: object) => ({ response: { errors: [error] } })

describe('errorCode', () => {
  it('89-5 names the cause of a refused rotation', () => {
    const error = refusal({ code: 'E_RENDERER_OFFLINE', message: 'The renderer is offline' })

    expect(errorCode(error)).toBe('E_RENDERER_OFFLINE')
  })

  it.each([
    ['a network failure', new Error('fetch failed')],
    ['a proxy error page', { response: '<html></html>' }],
    ['an empty list', { response: { errors: [] } }],
    ['a refusal without a code', refusal({ message: 'Too wide' })],
    ['nothing', undefined],
  ])('finds none in %s', (_, error) => {
    expect(errorCode(error)).toBeNull()
  })
})

describe('validationMessage', () => {
  it('returns the message of the first error', () => {
    expect(validationMessage(refusal({ message: 'Too wide' }))).toBe('Too wide')
  })
})

describe('validationErrors', () => {
  const errors = [
    { field: 'config.nodes.0.text', message: 'Too long', rule: 'maxLength' },
    { field: 'config.nodes.1.x', message: 'Too far', rule: 'range' },
  ]

  it('108-3 returns every refused field', () => {
    expect(validationErrors({ status: 422, response: { errors } })).toEqual(errors)
  })

  it.each([
    ['a network failure', new Error('fetch failed')],
    ['a missing scene', { status: 404, response: { errors: [{ message: 'Row not found' }] } }],
    ['a proxy error page', { status: 422, response: '<html></html>' }],
    ['nothing', undefined],
  ])('108-3 finds none in %s', (_, error) => {
    expect(validationErrors(error)).toEqual([])
  })
})

describe('isMissing', () => {
  it.each([403, 404])('108-3 recognizes a scene deleted meanwhile, status %i', (status) => {
    expect(isMissing({ status })).toBe(true)
  })

  it.each([{ status: 422 }, { status: 500 }, new TypeError('Failed to fetch'), null])(
    'leaves any other failure alone: %o',
    (error) => {
      expect(isMissing(error)).toBe(false)
    }
  )
})
