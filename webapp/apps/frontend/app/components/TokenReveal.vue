<script setup lang="ts">
import { Check, Copy } from 'lucide-vue-next'

/**
 * Shows a freshly issued credential — a renderer's or a device's — for the one
 * moment it exists. Nothing here can read a token back, so the component is
 * always fed from the response that minted it.
 */
const props = defineProps<{
  token: string
}>()

const { t } = useI18n()

const copied = ref(false)
const tokenElement = useTemplateRef('tokenElement')

/**
 * Copies through the selection, for lack of `navigator.clipboard`: browsers only
 * expose it in a secure context, so it is missing over plain HTTP by LAN address.
 * The token itself is selected rather than a temporary field, which the focus
 * trap of the surrounding sheet would blur. If the copy is refused, the token
 * stays selected, ready to be copied by hand.
 */
function copyFromSelection() {
  const selection = window.getSelection()

  if (!tokenElement.value || !selection) {
    return false
  }

  selection.selectAllChildren(tokenElement.value)

  return document.execCommand('copy')
}

async function copyToken() {
  if (window.isSecureContext) {
    await navigator.clipboard.writeText(props.token)
  } else if (!copyFromSelection()) {
    return
  }

  copied.value = true

  setTimeout(() => {
    copied.value = false
  }, 2000)
}
</script>

<template>
  <div class="flex flex-col gap-2 rounded-md border p-4">
    <span class="font-medium">{{ t('components.tokenReveal.title') }}</span>
    <p class="text-muted-foreground text-sm">
      {{ t('components.tokenReveal.description') }}
    </p>
    <code ref="tokenElement" class="bg-muted rounded px-2 py-1 font-mono text-xs break-all">{{
      props.token
    }}</code>
    <UiButton variant="outline" class="cursor-pointer" @click="copyToken()">
      <Check v-if="copied" />
      <Copy v-else />
      {{ copied ? t('components.tokenReveal.copied') : t('components.tokenReveal.copy') }}
    </UiButton>
  </div>
</template>
