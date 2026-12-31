/**
 * A refused request carries why it was refused: the API answers a 422 with
 * `{ errors: [{ field, message, rule }] }`, and the services word those
 * messages on purpose — "The device geometry (96x48) is not an integer
 * multiple of the scene geometry (64x32)" is worth reading, "unknown error"
 * is not.
 *
 * Read defensively: a network failure, a 500 or a proxy error page carry
 * nothing of the sort, and those are the cases the generic message is for.
 */
export function validationMessage(error: unknown): string | null {
  return firstErrorText(error, 'message')
}

/**
 * The code naming the cause of a refusal the interface words itself, in the
 * user's language: `E_RENDERER_OFFLINE`, for instance.
 */
export function errorCode(error: unknown): string | null {
  return firstErrorText(error, 'code')
}

/**
 * Every field a 422 refuses, for a form that shows each message under its field.
 * Empty for any other failure.
 */
export function validationErrors(error: unknown): { field: string; message: string }[] {
  const { status, response } = (error ?? {}) as { status?: unknown; response?: unknown }
  const errors = (response as { errors?: unknown })?.errors

  if (status !== 422 || !Array.isArray(errors)) return []

  return errors.filter(
    (entry) => typeof entry?.field === 'string' && typeof entry?.message === 'string'
  )
}

/** Whether the resource is gone: 404, or 403 for the one of someone else. */
export function isMissing(error: unknown): boolean {
  const status = (error as { status?: unknown } | null)?.status

  return status === 403 || status === 404
}

function firstErrorText(error: unknown, key: 'message' | 'code'): string | null {
  const response = (error as { response?: unknown })?.response
  const errors = (response as { errors?: unknown })?.errors

  if (!Array.isArray(errors)) return null

  const text = (errors[0] as Record<string, unknown> | undefined)?.[key]

  return typeof text === 'string' && text.length > 0 ? text : null
}
