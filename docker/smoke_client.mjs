// The browser, device and self-hosted renderer of smoke_test.sh, all going
// through the proxy. Run `node smoke_client.mjs <step>`: each step prints what it
// checked, and what the next ones need is kept in $SMOKE_STATE.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import dns from 'node:dns'
import { once } from 'node:events'
import { readFileSync, writeFileSync } from 'node:fs'
import { setTimeout as sleep } from 'node:timers/promises'

const { SMOKE_ORIGIN: origin, SMOKE_STATE: statePath } = process.env
const socketOrigin = origin.replace('https', 'wss')

// The names under localhost resolve to ::1, to 127.0.0.1 or to nothing, depending
// on the system. The proxy of the test only listens on 127.0.0.1.
dns.lookup = (_hostname, options, callback) =>
  options.all
    ? callback(null, [{ address: '127.0.0.1', family: 4 }])
    : callback(null, '127.0.0.1', 4)

const account = { email: 'smoke@example.test', password: 'smoke-secret-123' }
const DEVICE_ENDPOINT = 'wss://renderer.localhost/'
const CONFIG = 0x02
const FULL_FRAME = 0x03

const readState = () => JSON.parse(readFileSync(statePath, 'utf8'))
const passed = (message) => console.log(`  ok  ${message}`)

/** Rejects when `promise` takes more than `ms`. */
function within(ms, what, promise) {
  const timeout = AbortSignal.timeout(ms)
  return Promise.race([
    promise,
    once(timeout, 'abort').then(() => assert.fail(`${what}: nothing after ${ms} ms`)),
  ])
}

async function api(method, path, { cookie, body, token } = {}) {
  const response = await fetch(`${origin}${path}`, {
    method,
    headers: {
      ...(body && { 'content-type': 'application/json' }),
      ...(cookie && { cookie }),
      ...(token && { authorization: `Bearer ${token}` }),
    },
    body: body && JSON.stringify(body),
  })
  const text = await response.text()
  assert.ok(response.ok, `${method} ${path} answered ${response.status}: ${text}`)
  return { response, data: text && JSON.parse(text).data }
}

async function signIn() {
  const { response } = await api('POST', '/api/v1/auth/login', { body: account })
  return response.headers
    .getSetCookie()
    .map((header) => header.split(';')[0])
    .join('; ')
}

/** Opens a WebSocket and queues its messages. */
async function openSocket(url, headers = {}) {
  const socket = new WebSocket(url, { headers })
  socket.binaryType = 'arraybuffer'
  const messages = []
  socket.addEventListener('message', ({ data }) => messages.push(data))
  const closed = once(socket, 'close').then(([{ code }]) => code)

  await within(
    10_000,
    `opening ${url}`,
    Promise.race([
      once(socket, 'open'),
      closed.then((code) => assert.fail(`${url} was refused (${code})`)),
    ])
  )

  const next = async () => {
    while (messages.length === 0) await sleep(20)
    return messages.shift()
  }
  return { socket, closed, next: () => within(10_000, `message on ${url}`, next()) }
}

/** Opens the event stream of the dashboard, and resolves once it is flowing. */
async function openStream(cookie, uid) {
  const response = await fetch(`${origin}/__transmit/events?uid=${uid}`, { headers: { cookie } })
  assert.equal(response.status, 200, 'the event stream was refused')
  assert.match(response.headers.get('content-type'), /^text\/event-stream/)

  let received = ''
  const ended = (async () => {
    for await (const chunk of response.body) received += Buffer.from(chunk).toString()
  })().catch(() => {})
  const receives = async (text) => {
    while (!received.includes(text)) await sleep(20)
  }
  return { ended, receives }
}

/** A renderer that has said hello and received its registry. */
async function connectRenderer(token) {
  const hello = new URL('../protocol/control/renderer_hello.json', import.meta.url)
  const renderer = await openSocket(`${socketOrigin}/api/v1/renderer/control`, {
    authorization: `Bearer ${token}`,
  })
  renderer.socket.send(readFileSync(hello, 'utf8'))
  assert.equal(JSON.parse(await renderer.next()).type, 'sync.full')
  return renderer
}

/** Connects as the device of the state, and checks that its scene is streamed. */
async function streamDevice() {
  const { deviceToken } = readState()
  const token = Buffer.from(deviceToken, 'ascii')
  // DEVICE_HELLO: docs/PROTOCOL-DEVICE.md.
  const header = Buffer.alloc(11)
  header.writeUInt8(0x01, 0)
  header.writeUInt8(1, 1)
  header.writeUInt16LE(0x0100, 2)
  header.writeUInt16LE(64, 4)
  header.writeUInt16LE(32, 6)
  header.writeUInt8(token.length, 10)

  // The simulator connects from the dashboard, which is on the other domain.
  const url = new URL(DEVICE_ENDPOINT)
  url.port = new URL(origin).port
  const { socket, next } = await openSocket(url, { origin })
  socket.send(Buffer.concat([header, token]))
  assert.equal(new Uint8Array(await next())[0], CONFIG, 'CONFIG expected')
  const frame = Buffer.from(await next())
  assert.equal(frame[0], FULL_FRAME, 'FULL_FRAME expected')
  assert.ok(frame.subarray(9).some((byte) => byte !== 0), 'the scene is black')
  socket.close()
}

async function resources(cookie) {
  const [devices, scenes] = await Promise.all(
    ['devices', 'scenes'].map(async (name) => {
      const { data } = await api('GET', `/api/v1/${name}`, { cookie })
      return data.map(({ id, name: label }) => ({ id, name: label }))
    })
  )
  return { devices, scenes }
}

const steps = {
  async origin() {
    const page = await fetch(`${origin}/`)
    const html = await page.text()
    assert.equal(page.status, 200)
    assert.match(html, /<div id="__nuxt">/)
    assert.equal(page.headers.get('cache-control'), 'no-cache')
    const reloaded = await fetch(`${origin}/scenes`)
    assert.equal(await reloaded.text(), html)
    passed('109-2: the dashboard is served, on / as on /scenes')

    const [script] = html.match(/\/_nuxt\/[\w-]+\.js/)
    const asset = await fetch(`${origin}${script}`)
    assert.equal(asset.status, 200)
    assert.match(asset.headers.get('cache-control'), /immutable/)
    passed('109-2: its scripts are cached for good, its page is not')

    for (const path of ['/api/v1/unknown', '/__transmit/unknown']) {
      const unknown = await fetch(`${origin}${path}`)
      assert.equal(unknown.status, 404)
      assert.match(unknown.headers.get('content-type'), /^application\/json/)
    }
    passed('109-2: unknown API paths are JSON 404s')

    await api('POST', '/api/v1/auth/signup', {
      body: { ...account, fullName: 'Smoke Test', passwordConfirmation: account.password },
    })
    const cookie = await signIn()
    const user = (await api('GET', '/api/v1/account/profile', { cookie })).data
    passed('109-2: the API signs a user in')

    const stream = await openStream(cookie, 'smoke-events')
    const subscription = { uid: 'smoke-events', channel: `users/${user.id}` }
    const subscribed = await fetch(`${origin}/__transmit/subscribe`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', cookie },
      body: JSON.stringify(subscription),
    })
    assert.ok(subscribed.ok, `the subscription answered ${subscribed.status}`)

    const text = { type: 'text', text: 'Smoke', x: 0, y: 0, color: '#40d0ff' }
    const scene = await api('POST', '/api/v1/scenes', {
      cookie,
      body: { name: 'Smoke', width: 64, height: 32, config: { version: 1, nodes: [text] } },
    })
    await within(5000, 'event of the new scene', stream.receives(scene.data.id))
    passed('109-2: the event stream receives the creation of a scene')

    const device = await api('POST', '/api/v1/devices', {
      cookie,
      body: { name: 'Smoke panel', width: 64, height: 32, sceneId: scene.data.id },
    })
    const renderer = await api('POST', '/api/v1/renderers', { cookie, body: { name: 'At home' } })
    const { socket } = await connectRenderer(renderer.data.token)
    socket.close()
    passed('109-2: a self-hosted renderer gets its registry through the proxy')

    const state = {
      deviceToken: device.data.token,
      rendererToken: renderer.data.token,
      ...(await resources(cookie)),
    }
    assert.equal(state.devices.length, 1)
    assert.equal(state.scenes.length, 1)
    writeFileSync(statePath, JSON.stringify(state), { mode: 0o600 })
  },

  async device() {
    const { data } = await api('GET', '/api/v1/device/bootstrap', {
      token: readState().deviceToken,
    })
    assert.deepEqual(data.renderer_urls, [DEVICE_ENDPOINT])
    await streamDevice()
    passed('109-3: a device is sent to the domain of the renderer, in wss://, and receives its scene there')
  },

  async 'renderer-version'(expected) {
    const { data } = await api('GET', '/api/v1/renderers', { cookie: await signIn() })
    assert.equal(data.find(({ isDefault }) => isDefault).version, expected)
    passed(`123-8: the renderer reports the version of its image, ${expected}`)
  },

  async 'device-offline'() {
    await streamDevice()
    passed('109-5: the recreated renderer serves its device from its state folder alone')
  },

  async resources(criterion, message) {
    const { devices, scenes } = readState()
    assert.deepEqual(await resources(await signIn()), { devices, scenes })
    passed(`${criterion}: ${message}`)
  },

  async stop(container) {
    const stream = await openStream(await signIn(), 'smoke-stop')
    const renderer = await connectRenderer(readState().rendererToken)

    // In another process: this one must answer the closing handshake meanwhile.
    const start = Date.now()
    await once(spawn('docker', ['stop', container], { stdio: 'ignore' }), 'exit')
    const seconds = (Date.now() - start) / 1000

    const code = execFileSync('docker', ['inspect', '-f', '{{.State.ExitCode}}', container])
    assert.equal(code.toString().trim(), '0', `exit code after ${seconds} s`)
    assert.ok(seconds < 10, `docker stop took ${seconds} s`)
    assert.equal(await within(1000, 'close of the control connection', renderer.closed), 1001)
    await within(1000, 'end of the event stream', stream.ended)
    passed(`109-9: the webapp stopped in ${seconds.toFixed(1)} s, code 0, its renderer got 1001`)
  },
}

const [step, ...parameters] = process.argv.slice(2)
await steps[step](...parameters)
process.exit(0)
