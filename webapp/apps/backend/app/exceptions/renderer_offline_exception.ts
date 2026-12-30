import { Exception } from '@adonisjs/core/exceptions'
import type { HttpContext } from '@adonisjs/core/http'

/**
 * The request needs the renderer to be told something now, and it cannot be
 * reached. `code` names the cause for a client that words its own message.
 */
export default class RendererOfflineException extends Exception {
  static override status = 409
  static override code = 'E_RENDERER_OFFLINE'
  static override message = 'The renderer of this device is offline'

  async handle(error: this, { response }: HttpContext) {
    response.status(error.status).send({ errors: [{ code: error.code, message: error.message }] })
  }
}
