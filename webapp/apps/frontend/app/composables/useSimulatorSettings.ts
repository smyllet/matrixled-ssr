/**
 * Address and token of the simulator, or `null` when either is missing: the
 * page then says what to configure, and the menu does not link to it.
 *
 * Local development only, since a public variable ends up in the served page.
 * Temporary: the bootstrap and the credential rotation of ADR-0021 replace it.
 */
export function useSimulatorSettings() {
  const { rendererUrl, deviceToken } = useRuntimeConfig().public.simulator

  return rendererUrl && deviceToken ? { url: rendererUrl, token: deviceToken } : null
}
