<script setup lang="ts">
import { useIntervalFn } from '@vueuse/core'
import type { DeviceConfig, FullFrame } from '@/lib/simulator/codec'
import { ERROR_NAMES } from '@/lib/simulator/codec'
import type { ConnectionError, ConnectionPhase } from '@/lib/simulator/connection'
import { SimulatorConnection, simulatorsOf } from '@/lib/simulator/connection'

definePageMeta({
  breadcrumb: [{ label: 'nav.platform' }, { label: 'nav.simulator', to: '/simulator' }],
})

const COUNTERS_INTERVAL_MS = 250

/** The rate is averaged over this many refreshes, two seconds. */
const RATE_SAMPLES = 8

const { t } = useI18n()

const { $api } = useNuxtApp()
const { apiUrl } = useRuntimeConfig().public

const { data: devices, pending, refresh } = useDevices()

const simulators = computed(() => simulatorsOf(devices.value ?? []))
const selectedId = ref<string>()
const selected = computed(() => simulators.value.find(({ id }) => id === selectedId.value))

const phase = ref<ConnectionPhase>('disconnected')
const config = shallowRef<DeviceConfig | null>(null)
const error = shallowRef<ConnectionError | null>(null)
const lastSequence = ref<number | null>(null)
const receivedFps = ref<number | null>(null)

const canvas = useTemplateRef('canvas')

/**
 * A device that leaves the list keeps its session until the renderer ends it,
 * and the reason stays on screen until another device is picked.
 */
watch(
  [simulators, phase, error],
  () => {
    if (phase.value === 'disconnected' && !error.value && !selected.value) {
      selectedId.value = simulators.value[0]?.id
    }
  },
  { immediate: true }
)

/** Another device: its predecessor's session, image and figures all go. */
watch(selectedId, stop, { flush: 'post' })

/**
 * Neither the connection nor the image is reactive: thirty frames a second go
 * straight to the canvas, and the counters are sampled apart.
 */
let connection: SimulatorConnection | null = null
let image: ImageData | null = null
let samples: { time: number; frames: number }[] = []

const counters = useIntervalFn(refreshCounters, COUNTERS_INTERVAL_MS, { immediate: false })

function connect() {
  const device = selected.value
  if (!device) return

  stop()

  connection = new SimulatorConnection({
    rotate: () => $api.request('devices.credential', { params: { id: device.id } }).safe(),
    bootstrapUrl: apiUrl.replace(/\/$/, '') + $api.getRoute('device.bootstrap', {}).url,
    pageProtocol: window.location.protocol,
    onChange: refreshState,
    onFrame: draw,
  })
  void connection.connect()
}

/** Back to a blank panel of the selected device. */
function stop() {
  disconnect()
  connection = null
  refreshState()

  image = null
  if (canvas.value && selected.value) {
    // Setting the size also clears the canvas.
    canvas.value.width = selected.value.width
    canvas.value.height = selected.value.height
  }
}

function disconnect() {
  connection?.disconnect()
  refreshState()
}

function toggle() {
  if (phase.value === 'disconnected') connect()
  else disconnect()
}

function refreshState() {
  phase.value = connection?.phase ?? 'disconnected'
  config.value = connection?.config ?? null
  error.value = connection?.error ?? null
  lastSequence.value = connection?.lastSequence ?? null

  if (phase.value === 'connected') {
    if (!counters.isActive.value) counters.resume()
  } else {
    counters.pause()
    samples = []
    receivedFps.value = null
  }
}

function refreshCounters() {
  if (!connection) return

  lastSequence.value = connection.lastSequence

  const newest = { time: performance.now(), frames: connection.framesReceived }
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
    case 'refused': {
      const name = ERROR_NAMES[error.value.code]

      return name === 'authenticationRefused' || name === 'unknownDevice'
        ? t(`pages.simulator.errors.${name}`)
        : error.value.message
    }
    case 'noUsableUrl':
      return t(`pages.simulator.errors.noUsableUrl.causes.${error.value.cause}`)
    case 'invalidMessage':
      return t(`pages.simulator.errors.invalidMessage.reasons.${error.value.reason}`)
    case 'closed':
      return t('pages.simulator.errors.closed.description', { code: error.value.code })
    default:
      return t(`pages.simulator.errors.${error.value!.kind}.description`)
  }
})

const errorUrls = computed(() => (error.value && 'urls' in error.value ? error.value.urls : []))

onMounted(stop)

onBeforeUnmount(() => {
  connection?.disconnect()
  counters.pause()
})
</script>

<template>
  <div class="flex max-w-4xl flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h2 class="text-2xl font-semibold tracking-tight">
          {{ t('pages.simulator.title') }}
        </h2>
        <UiSpinner v-if="phase !== 'disconnected' && phase !== 'connected'" />
        <span v-if="selected" class="text-md text-gray-500" role="status">
          {{ t(`pages.simulator.phase.${phase}`) }}
        </span>
      </div>
      <!-- A single button: two of them would lose the keyboard focus on each change. -->
      <UiButton
        v-if="selected || phase !== 'disconnected'"
        :variant="phase === 'disconnected' ? 'default' : 'outline'"
        @click="toggle"
      >
        {{ t(`pages.simulator.actions.${phase === 'disconnected' ? 'connect' : 'disconnect'}`) }}
      </UiButton>
    </div>

    <UiAlert v-if="error" variant="destructive">
      <UiAlertTitle class="line-clamp-none">{{ errorTitle }}</UiAlertTitle>
      <UiAlertDescription class="break-words">
        <p>{{ errorDescription }}</p>
        <p v-if="error.kind === 'unreachable' && error.secure">
          {{ t('pages.simulator.errors.unreachable.certificate') }}
        </p>
        <ul v-if="errorUrls.length > 0" class="font-mono text-xs break-all">
          <li v-for="url in errorUrls" :key="url">{{ url }}</li>
        </ul>
      </UiAlertDescription>
    </UiAlert>

    <UiSpinner v-if="devices === undefined" />

    <UiAlert v-else-if="devices === null" variant="destructive">
      <UiAlertTitle class="line-clamp-none">
        {{ t('pages.simulator.loadFailed.title') }}
      </UiAlertTitle>
      <UiAlertDescription>
        <p>{{ t('pages.simulator.loadFailed.description') }}</p>
        <UiButton variant="outline" class="mt-2" :disabled="pending" @click="refresh()">
          <UiSpinner v-if="pending" />
          {{ t('pages.simulator.loadFailed.action') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <UiAlert v-else-if="simulators.length === 0 && phase === 'disconnected'">
      <UiAlertTitle>{{ t('pages.simulator.empty.title') }}</UiAlertTitle>
      <UiAlertDescription>
        <p>{{ t('pages.simulator.empty.description') }}</p>
        <UiButton as-child variant="outline" class="mt-2">
          <NuxtLink to="/">{{ t('pages.simulator.empty.action') }}</NuxtLink>
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <template v-else>
      <div class="grid gap-2">
        <UiLabel for="simulator-device">{{ t('pages.simulator.device.label') }}</UiLabel>
        <UiSelect v-model="selectedId">
          <UiSelectTrigger
            id="simulator-device"
            class="w-full cursor-pointer sm:w-80"
            aria-describedby="simulator-device-hint"
          >
            <UiSelectValue :placeholder="t('pages.simulator.device.placeholder')" />
          </UiSelectTrigger>
          <UiSelectContent>
            <UiSelectItem v-for="device in simulators" :key="device.id" :value="device.id">
              {{ device.name }} ({{ device.width }} x {{ device.height }})
            </UiSelectItem>
          </UiSelectContent>
        </UiSelect>
        <p id="simulator-device-hint" class="text-sm text-muted-foreground">
          {{ t('pages.simulator.device.hint') }}
        </p>
      </div>

      <!-- The last image stays after a disconnection, dimmed: it is no longer live. -->
      <canvas
        ref="canvas"
        role="img"
        :aria-label="t('pages.simulator.canvas')"
        class="h-auto max-h-[70svh] w-full rounded-md bg-black object-contain [image-rendering:pixelated]"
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
