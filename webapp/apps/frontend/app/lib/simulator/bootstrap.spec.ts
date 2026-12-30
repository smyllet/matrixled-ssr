import { afterEach, describe, expect, it, vi } from 'vitest'

import { BootstrapError, fetchBootstrap, selectUrls } from './bootstrap'

const WSS = 'wss://renderer.example.net:8889'
const WS = 'ws://192.168.1.50:8889'

describe('selectUrls', () => {
  it('keeps every address over HTTP, in the order received', () => {
    expect(selectUrls([WS, WSS], 'http:')).toEqual({ urls: [WS, WSS] })
  })

  it('keeps only wss:// over HTTPS', () => {
    expect(selectUrls([WS, WSS], 'https:')).toEqual({ urls: [WSS] })
  })

  it.each([
    ['no address was declared', [], 'https:', 'noneDeclared'],
    ['only ws:// is declared to an HTTPS page', [WS], 'https:', 'insecureOnly'],
    ['nothing is a WebSocket address', ['http://renderer.test', 'nope'], 'http:', 'invalid'],
  ])('48-6 names the cause when %s', (_case, urls, protocol, cause) => {
    expect(selectUrls(urls, protocol)).toEqual({ cause })
  })
})

describe('fetchBootstrap', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  function answer(response: Response | Error) {
    const fetch = vi.fn(async (_url: string, _init: RequestInit) => {
      if (response instanceof Error) throw response
      return response
    })
    vi.stubGlobal('fetch', fetch)

    return fetch
  }

  it('48-5 authenticates by bearer token alone, without the browser session', async () => {
    const fetch = answer(
      Response.json({
        data: {
          renderer_urls: [WS],
          panel: { width: 128, height: 64, chain: 2 },
          scene_version: null,
        },
      })
    )

    expect(await fetchBootstrap('/bootstrap', 'mxd_test')).toEqual({
      rendererUrls: [WS],
      panel: { width: 128, height: 64 },
    })
    expect(fetch.mock.calls[0]).toMatchObject([
      '/bootstrap',
      { headers: { Authorization: 'Bearer mxd_test' }, credentials: 'omit' },
    ])
  })

  it.each([
    ['a refusal', new Response('{}', { status: 401 }), 401],
    ['a page instead of JSON', new Response('<html>'), null],
    ['an unexpected body', Response.json({ data: {} }), null],
    ['a network failure', new TypeError('Failed to fetch'), null],
  ])('fails on %s', async (_case, response, status) => {
    answer(response)

    const error = await fetchBootstrap('/bootstrap', 'mxd_test').catch((caught) => caught)

    expect(error).toBeInstanceOf(BootstrapError)
    expect(error.status).toBe(status)
  })
})
