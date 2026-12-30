import env from '#start/env'

/**
 * Whether anyone may create an account. An explicit `SIGNUP_ENABLED` always
 * wins; without it, only production is closed.
 * See docs/adr/0030-inscription-fermee-en-production.md
 */
export function resolveSignupEnabled(explicit: boolean | undefined, nodeEnv: string) {
  return explicit ?? nodeEnv !== 'production'
}

const signupConfig = {
  enabled: resolveSignupEnabled(env.get('SIGNUP_ENABLED'), env.get('NODE_ENV')),
}

export default signupConfig
