/**
 * The devices of the user, under the key the SSE channel refreshes. `data` is
 * undefined while loading, and null when the list could never be loaded: a failed
 * refresh keeps the previous one.
 */
export function useDevices() {
  const { $api } = useNuxtApp()

  const load = async () => {
    const [data] = await $api.request('devices.index', {}).safe()

    return data?.data
  }

  const { data: previous } = useNuxtData<Awaited<ReturnType<typeof load>>>('devices')

  return useAsyncData('devices', async () => (await load()) ?? previous.value ?? null)
}
