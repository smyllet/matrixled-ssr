/**
 * Whether visitors can create an account. `null` when the platform could not
 * say, `undefined` until it has answered.
 */
export function useSignupOpen() {
  const { $api } = useNuxtApp()

  return useAsyncData('signup-open', async () => {
    const [data, error] = await $api.request('auth.new_account.show', {}).safe()

    if (error) {
      return null
    }

    return data.data.open
  })
}
