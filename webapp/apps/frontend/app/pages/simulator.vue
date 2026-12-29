<script setup lang="ts">
import { useIntervalFn } from '@vueuse/core'
import type { DeviceConfig, FullFrame } from '@/lib/simulator/codec'
import { ERROR_NAMES } from '@/lib/simulator/codec'
import type { SessionError, SessionPhase } from '@/lib/simulator/session'
import { DeviceSession } from '@/lib/simulator/session'

definePageMeta({
  breadcrumb: [{ label: 'nav.platform' }, { label: 'nav.simulator', to: '/simulator' }],
})

const COUNTERS_INTERVAL_MS = 250

/** The rate is averaged over this many refreshes, two seconds. */
const RATE_SAMPLES = 8

const { t } = useI18n()

const settings = useSimulatorSettings()

const phase = ref<SessionPhase>('disconnected')
const config = shallowRef<DeviceConfig | null>(null)
const error = shallowRef<SessionError | null>(null)
const lastSequence = ref<number | null>(null)
const receivedFps = ref<number | null>(null)

const canvas = useTemplateRef('canvas')

/**
 * Neither the session nor the image is reactive: thirty frames a second go
 * straight to the canvas, and the counters are sampled apart.
 */
let session: DeviceSession | null = null
let image: ImageData | null = null
let samples: { time: number; frames: number }[] = []

const counters = useIntervalFn(refreshCounters, COUNTERS_INTERVAL_MS, { immediate: false })

function connect() {
  if (!settings) return

  image = null
  canvas.value?.getContext('2d')?.clearRect(0, 0, canvas.value.width, canvas.value.height)
  samples = []
  receivedFps.value = null

  session = new DeviceSession({ ...settings, onChange: refreshState, onFrame: draw })
  session.connect()
}

function toggle() {
  if (phase.value === 'disconnected') connect()
  else session?.disconnect()
}

function refreshState() {
  if (!session) return

  phase.value = session.phase
  config.value = session.config
  error.value = session.error
  lastSequence.value = session.lastSequence

  if (session.phase === 'connected') {
    if (!counters.isActive.value) counters.resume()
  } else {
    counters.pause()
    receivedFps.value = null
  }
}

function refreshCounters() {
  if (!session) return

  lastSequence.value = session.lastSequence

  const newest = { time: performance.now(), frames: session.framesReceived }
  samples.push(newest)
  if (samples.length > RATE_SAMPLES + 1) samples.shift()

  const oldest = samples[0]!
  if (newest.time > oldest.time) {
    receivedFps.value = ((newest.frames - oldest.frames) * 1000) / (newest.time - oldest.time)
  }
}

function draw({ width, height, pixels }: FullFrame) {
  const context = canvas.value?.getContext('2d')
  if (!context) return

  if (!image) {
    context.canvas.width = width
    context.canvas.height = height
    image = context.createImageData(width, height)
    image.data.fill(255)
  }

  for (let source = 0, target = 0; source < pixels.length; source += 3, target += 4) {
    image.data[target] = pixels[source]!
    image.data[target + 1] = pixels[source + 1]!
    image.data[target + 2] = pixels[source + 2]!
  }

  context.putImageData(image, 0, 0)
}

const metrics = computed(() => [
  {
    label: t('pages.simulator.metrics.geometry'),
    value: config.value && `${config.value.width} × ${config.value.height}`,
  },
  {
    label: t('pages.simulator.metrics.brightness'),
    value: config.value && `${config.value.brightness} / 255`,
  },
  {
    label: t('pages.simulator.metrics.targetFps'),
    value: config.value && `${config.value.targetFps} FPS`,
  },
  {
    label: t('pages.simulator.metrics.receivedFps'),
    value: receivedFps.value === null ? null : `${receivedFps.value.toFixed(1)} FPS`,
  },
  { label: t('pages.simulator.metrics.lastSequence'), value: lastSequence.value },
])

const errorTitle = computed(() => {
  if (!error.value) return ''
  if (error.value.kind !== 'refused') return t(`pages.simulator.errors.${error.value.kind}.title`)

  const { code } = error.value
  const name = t(`pages.simulator.errors.codes.${ERROR_NAMES[code] ?? 'unknown'}`)

  return `0x${code.toString(16).toUpperCase().padStart(2, '0')} – ${name}`
})

const errorDescription = computed(() => {
  switch (error.value?.kind) {
    case undefined:
      return ''
    case 'refused':
      return error.value.message
    case 'invalidMessage':
      return t(`pages.simulator.errors.invalidMessage.reasons.${error.value.reason}`)
    case 'closed':
      return t('pages.simulator.errors.closed.description', { code: error.value.code })
    default:
      return t(`pages.simulator.errors.${error.value!.kind}.description`)
  }
})

onBeforeUnmount(() => session?.disconnect())
</script>

<template>
  <div class="flex max-w-4xl flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h2 class="text-2xl font-semibold tracking-tight">
          {{ t('pages.simulator.title') }}
        </h2>
        <UiSpinner v-if="phase === 'connecting' || phase === 'handshake'" />
        <span v-if="settings" class="text-md text-gray-500" role="status">
          {{ t(`pages.simulator.phase.${phase}`) }}
        </span>
      </div>
      <!-- A single button: two of them would lose the keyboard focus on each change. -->
      <UiButton
        v-if="settings"
        :variant="phase === 'disconnected' ? 'default' : 'outline'"
        @click="toggle"
      >
        {{ t(`pages.simulator.actions.${phase === 'disconnected' ? 'connect' : 'disconnect'}`) }}
      </UiButton>
    </div>

    <UiAlert v-if="!settings">
      <UiAlertTitle>{{ t('pages.simulator.notConfigured.title') }}</UiAlertTitle>
      <UiAlertDescription>
        <p>{{ t('pages.simulator.notConfigured.description') }}</p>
        <ul class="font-mono text-xs break-all">
          <li>NUXT_PUBLIC_SIMULATOR_RENDERER_URL</li>
          <li>NUXT_PUBLIC_SIMULATOR_DEVICE_TOKEN</li>
        </ul>
        <p>{{ t('pages.simulator.notConfigured.localOnly') }}</p>
      </UiAlertDescription>
    </UiAlert>

    <template v-else>
      <UiAlert v-if="error" variant="destructive">
        <UiAlertTitle class="line-clamp-none">{{ errorTitle }}</UiAlertTitle>
        <UiAlertDescription class="break-words">{{ errorDescription }}</UiAlertDescription>
      </UiAlert>

      <!-- The last image stays after a disconnection, dimmed: it is no longer live. -->
      <canvas
        ref="canvas"
        width="64"
        height="32"
        role="img"
        :aria-label="t('pages.simulator.canvas')"
        class="h-auto w-full rounded-md bg-black [image-rendering:pixelated]"
        :class="{ 'opacity-50': phase !== 'connected' }"
      />

      <dl class="grid grid-cols-2 gap-4 sm:grid-cols-3">
        <div v-for="metric in metrics" :key="metric.label">
          <dt class="text-sm text-muted-foreground">{{ metric.label }}</dt>
          <dd class="font-medium tabular-nums">{{ metric.value ?? '–' }}</dd>
        </div>
      </dl>
    </template>
  </div>
</template>
