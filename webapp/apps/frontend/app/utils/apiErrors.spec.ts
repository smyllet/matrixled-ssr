import { describe, expect, it } from 'vitest'
import { errorCode, validationMessage } from './apiErrors'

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
