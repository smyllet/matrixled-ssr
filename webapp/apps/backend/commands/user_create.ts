import { BaseCommand } from '@adonisjs/core/ace'
import type { CommandOptions } from '@adonisjs/core/types/ace'
import { errors } from '@vinejs/vine'

const trim = (value: string) => value.trim()

/**
 * Creates an account whether sign-up is open or not. The password is only ever
 * prompted for: an argument or a flag would leave it in the shell history.
 */
export default class UserCreate extends BaseCommand {
  static override commandName = 'user:create'
  static override description = 'Create a user account, even when sign-up is closed'

  static override options: CommandOptions = {
    startApp: true,
  }

  override async run() {
    /**
     * Not imported at the top: ace evaluates this file before the application
     * boots. `User` captures the hash service when it is evaluated, and the
     * validator needs the `unique` rule that Lucid adds to VineJS.
     */
    const { default: User } = await import('#models/user')
    const { signupValidator } = await import('#validators/user')

    /**
     * Trimmed as the body parser trims a request: the login does not see the
     * outer spaces of a password, so keeping them here would lock the account.
     */
    const input = {
      fullName: await this.prompt.ask('Full name', { result: trim }),
      email: await this.prompt.ask('Email', { result: trim }),
      password: await this.prompt.secure('Password', { result: trim }),
      passwordConfirmation: await this.prompt.secure('Confirm password', { result: trim }),
    }

    try {
      const { fullName, email, password } = await signupValidator.validate(input)
      const user = await User.create({ fullName, email, password })

      this.logger.success(`Account created for ${user.email}`)
    } catch (error) {
      if (!(error instanceof errors.E_VALIDATION_ERROR)) throw error

      for (const { message } of error.messages as { message: string }[]) {
        this.logger.error(message)
      }
      this.exitCode = 1
    }
  }
}
