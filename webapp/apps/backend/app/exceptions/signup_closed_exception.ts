import { Exception } from '@adonisjs/core/exceptions'
import type { HttpContext } from '@adonisjs/core/http'

/**
 * This platform does not let visitors create accounts. `code` names the cause
 * for a client that words its own message.
 */
export default class SignupClosedException extends Exception {
  static override status = 403
  static override code = 'E_SIGNUP_CLOSED'
  static override message = 'Sign-up is closed'

  async handle(error: this, { response }: HttpContext) {
    response.status(error.status).send({ errors: [{ code: error.code, message: error.message }] })
  }
}
