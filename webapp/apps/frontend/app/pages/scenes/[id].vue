<script setup lang="ts">
definePageMeta({
  breadcrumb: [
    { label: 'nav.platform' },
    { label: 'nav.scenes', to: '/scenes' },
    { label: 'nav.sceneTexts' },
  ],
})

const { t } = useI18n()
const { $api } = useNuxtApp()
const id = String(useRoute().params.id)

const request = () => $api.request('scenes.show', { params: { id } }).safe()

/**
 * Neither `useAsyncData` nor the key of the list: the editor opens on what is
 * stored now, and an SSE refresh must not reach what is being typed.
 */
const scene = shallowRef<NonNullable<Awaited<ReturnType<typeof request>>[0]>['data']>()
const phase = ref<'loading' | 'failed' | 'missing' | 'loaded'>('loading')

async function load() {
  phase.value = 'loading'

  const [data, error] = await request()

  if (error) {
    // 422: the address does not even hold an id. 403: the scene of someone else.
    phase.value = [403, 404, 422].includes(error.status ?? 0) ? 'missing' : 'failed'

    return
  }

  scene.value = data.data
  phase.value = 'loaded'
}

void load()
</script>

<template>
  <div class="w-full max-w-3xl">
    <UiSpinner v-if="phase === 'loading'" />

    <UiAlert v-else-if="phase === 'failed'" variant="destructive">
      <UiAlertTitle>{{ t('pages.sceneEditor.loadFailure.title') }}</UiAlertTitle>
      <UiAlertDescription>
        {{ t('pages.sceneEditor.loadFailure.description') }}
        <UiButton variant="outline" size="sm" class="mt-2" @click="load">
          {{ t('pages.sceneEditor.loadFailure.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <UiAlert v-else-if="phase === 'missing'">
      <UiAlertTitle>{{ t('pages.sceneEditor.missing.title') }}</UiAlertTitle>
      <UiAlertDescription>
        {{ t('pages.sceneEditor.missing.description') }}
        <UiButton as-child variant="outline" size="sm" class="mt-2">
          <NuxtLink to="/scenes">{{ t('pages.sceneEditor.missing.action') }}</NuxtLink>
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <SceneEditor v-else-if="scene" :scene="scene" />
  </div>
</template>
