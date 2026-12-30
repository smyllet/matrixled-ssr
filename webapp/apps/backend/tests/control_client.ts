import { CONTROL_PATH } from '#constants/control'
import Renderer from '#models/renderer'
import { RendererService } from '#services/renderer_service'
import { platformRenderer } from '#tests/helpers'
import app from '@adonisjs/core/services/app'
import server from '@adonisjs/core/services/server'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import type { Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { WebSocket, type ClientOptions } from 'ws'

export function controlUrl(httpServer: Server = server.getNodeServer()!) {
  const { address, family, port } = httpServer.address() as AddressInfo
  const host = family === 'IPv6' ? `[${address}]` : address

  return `ws://${host}:${port}${CONTROL_PATH}`
}

/**
 * Resolves with the open socket, or rejects with the HTTP status the handshake
 * was refused with.
 */
export function connect(token: string | null, options: ClientOptions & { url?: string } = {}) {
  const { url = controlUrl(), ...clientOptions } = options
  const headers: Record<string, string> = token ? { authorization: `Bearer ${token}` } : {}
  const socket = new WebSocket(url, { ...clientOptions, headers })

  return new Promise<WebSocket>((resolve, reject) => {
    socket.once('open', () => resolve(socket))
    socket.once('unexpected-response', (request, response) => {
      request.destroy()
      reject(Object.assign(new Error('Handshake refused'), { status: response.statusCode }))
    })
    socket.once('error', reject)
  })
}

export async function closeCode(socket: WebSocket) {
  const [code] = (await once(socket, 'close')) as [number]
  return code
}

/**
 * Presence is written after the handshake, off the request path, so a test
 * polls for the row to settle rather than reading it once.
 */
export async function eventually(check: () => Promise<boolean>, timeoutMs = 2000) {
  const deadline = Date.now() + timeoutMs

  while (Date.now() < deadline) {
    if (await check()) return
    await new Promise((resolve) => setTimeout(resolve, 20))
  }

  throw new Error('Condition not met in time')
}

export function stored(rendererId: string) {
  return Renderer.findOrFail(rendererId)
}

export function statusIs(rendererId: string, status: 'online' | 'offline') {
  return async () => {
    const renderer = await stored(rendererId)
    return renderer.status === status
  }
}

/**
 * Closes a connection and waits for its `offline` to land, so that no presence
 * write is still in flight when the next test truncates the tables.
 */
export function leave(socket: WebSocket, rendererId: string) {
  return async () => {
    socket.close()
    await eventually(statusIs(rendererId, 'offline'))
  }
}

export async function issueRendererToken() {
  const rendererService = await app.container.make(RendererService)

  return rendererService.rotateToken(await platformRenderer())
}

export interface RegistryMessage {
  v: number
  type: string
  id: string
  payload: {
    scenes: { scene_id: string; version: number; [key: string]: unknown }[]
    devices: {
      device_id: string
      token_prefix: string
      token_hash: string
      brightness: number
      scene_id: string | null
      [key: string]: unknown
    }[]
  }
}

/**
 * An example shared with the renderer's tests (protocol/control/README.md).
 */
export async function example<Message = RegistryMessage>(name: 'renderer_hello' | 'sync_full') {
  const path = app.makePath(`../../../protocol/control/${name}.json`)

  return JSON.parse(await readFile(path, 'utf8')) as Message
}

export interface HelloMessage {
  v: number
  type: string
  id: string
  payload: { version: string; capabilities: object; endpoints: string[]; [key: string]: unknown }
}

/**
 * Every message received from now on, in order.
 */
export function record(socket: WebSocket) {
  const messages: RegistryMessage[] = []
  socket.on('message', (data) => messages.push(JSON.parse(data.toString())))
  return messages
}

/**
 * A renderer that has said hello and received its first registry.
 */
export async function greet(token: string, url?: string) {
  const socket = await connect(token, { url })
  const messages = record(socket)

  socket.send(JSON.stringify(await example<HelloMessage>('renderer_hello')))
  await eventually(async () => messages.length > 0)

  return { socket, messages }
}
