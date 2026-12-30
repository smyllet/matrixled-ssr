import SignupClosedException from '#exceptions/signup_closed_exception'
import User from '#models/user'
import { signupValidator } from '#validators/user'
import type { HttpContext } from '@adonisjs/core/http'
import config from '@adonisjs/core/services/config'
import UserTransformer from '#transformers/user_transformer'

export default class NewAccountController {
  async show({ serialize }: HttpContext) {
    return serialize({ open: config.get<boolean>('signup.enabled') })
  }

  async store({ request, serialize }: HttpContext) {
    /**
     * Before the validation: its `unique` rule would otherwise tell which
     * emails have an account.
     */
    if (!config.get<boolean>('signup.enabled')) throw new SignupClosedException()

    const { fullName, email, password } = await request.validateUsing(signupValidator)

    const user = await User.create({ fullName, email, password })

    return serialize(UserTransformer.transform(user))
  }
}
