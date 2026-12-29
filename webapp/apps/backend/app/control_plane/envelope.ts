import { CONTROL_ENVELOPE_VERSION } from '#constants/control'
import { randomUUID } from 'node:crypto'

/**
 * The shape every control-plane message has (docs/PROTOCOL-CONTROL.md
 * § Enveloppe).
 */
export interface Envelope {
  v: typeof CONTROL_ENVELOPE_VERSION
  type: string
  id: string
  payload: object
}

export type ParsedEnvelope = { envelope: Envelope } | { refusal: string }

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/**
 * Reads what a renderer sent, or says why it cannot be interpreted. Never
 * throws: the message is untrusted input, and the caller ignores and logs one
 * it cannot read.
 */
export function parseEnvelope(raw: string): ParsedEnvelope {
  let message: unknown

  try {
    message = JSON.parse(raw)
  } catch {
    return { refusal: 'not JSON' }
  }

  if (!isObject(message)) return { refusal: 'not an object' }

  const { v, type, id, payload } = message

  if (!Number.isInteger(v)) return { refusal: 'missing or invalid envelope version' }

  /**
   * Checked before the other fields: another major version may well have
   * renamed them, and its message must not read as a malformed one.
   */
  if (v !== CONTROL_ENVELOPE_VERSION) return { refusal: 'unknown envelope version' }

  if (typeof type !== 'string' || type === '') return { refusal: 'missing or invalid type' }
  if (typeof id !== 'string' || id === '') return { refusal: 'missing or invalid id' }
  if (!isObject(payload)) return { refusal: 'missing or invalid payload' }

  return { envelope: { v: CONTROL_ENVELOPE_VERSION, type, id, payload } }
}

export function createEnvelope(type: string, payload: object): Envelope {
  return { v: CONTROL_ENVELOPE_VERSION, type, id: randomUUID(), payload }
}
