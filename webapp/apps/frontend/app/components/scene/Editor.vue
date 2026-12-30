<script setup lang="ts">
import { useFieldArray, useForm } from 'vee-validate'
import type { SceneConfig, TextValues } from '@/lib/scene/form'
import {
  NEW_TEXT,
  TEXT_MAXIMUM_LENGTH,
  placeErrors,
  sceneFormSchema,
  toFormValues,
  toSceneConfig,
} from '@/lib/scene/form'

const props = defineProps<{
  scene: {
    id: string
    name: string
    width: number
    height: number
    config: SceneConfig
  }
}>()

const { t } = useI18n()
const { $api } = useNuxtApp()

const formSchema = computed(() =>
  toTypedSchema(
    sceneFormSchema({
      required: t('validation.required'),
      textTooLong: t('validation.max', { max: TEXT_MAXIMUM_LENGTH }),
      textCharacters: t('pages.sceneEditor.validation.textCharacters'),
      color: t('pages.sceneEditor.validation.color'),
    })
  )
)

const form = useForm({
  validationSchema: formSchema,
  initialValues: toFormValues(props.scene.config),
  // The array owns its values: a row leaving the page must not erase the one taking its index.
  keepValuesOnUnmount: true,
})

const { fields, push, remove, move } = useFieldArray<TextValues>('nodes')

const submitting = computed(() => form.isSubmitting.value)
const saved = ref(false)
const failure = ref<string[] | null>(null)

/** Compared as text: moving or reseeding rewrites some values with themselves. */
watch(
  () => JSON.stringify(form.values),
  () => {
    saved.value = false
  }
)

const save = form.handleSubmit(async (values) => {
  const [data, error] = await $api
    .request('scenes.patch', {
      params: { id: props.scene.id },
      body: { config: toSceneConfig(values) },
    })
    .safe()

  if (error) {
    const refusals = validationErrors(error)
    const { fields: refused, others } = placeErrors(refusals, values.nodes)

    form.setErrors(refused)

    if (refusals.length === 0) {
      failure.value = [t('pages.sceneEditor.failure.unknownDescription')]
    } else {
      failure.value =
        Object.keys(refused).length > 0
          ? [t('pages.sceneEditor.failure.fieldsDescription'), ...others]
          : others
    }

    return
  }

  // The API normalizes the texts. Nothing typed meanwhile is lost: the fields are disabled.
  form.resetForm({ values: toFormValues(data.data.config) })
  await nextTick()
  saved.value = true
})

const formElement = useTemplateRef('formElement')

async function onSubmit() {
  saved.value = false
  failure.value = null

  await save()

  // The fields are enabled again, hence focusable, only once this has rendered.
  await nextTick()

  const invalid = formElement.value?.querySelector<HTMLElement>('[aria-invalid="true"]')
  const control = invalid?.matches('input, button') ? invalid : invalid?.querySelector('input')

  control?.focus()
}

async function add() {
  push({ ...NEW_TEXT })
  await nextTick()

  const inputs = formElement.value?.querySelectorAll<HTMLElement>('[data-text-content]')

  inputs?.[inputs.length - 1]?.focus()
}

async function removeAt(index: number) {
  remove(index)
  await nextTick()

  formElement.value?.querySelector<HTMLElement>('[data-add-text]')?.focus()
}
</script>

<template>
  <form ref="formElement" class="grid gap-6" novalidate @submit.prevent="onSubmit">
    <div class="grid gap-1">
      <h2 class="text-2xl font-semibold tracking-tight break-words">
        {{ t('pages.sceneEditor.title', { name: scene.name }) }}
      </h2>
      <p class="text-muted-foreground text-sm">
        {{ t('pages.sceneEditor.geometry', { width: scene.width, height: scene.height }) }}
      </p>
      <p class="text-muted-foreground text-sm">{{ t('pages.sceneEditor.description') }}</p>
    </div>

    <fieldset :disabled="submitting" class="grid min-w-0 gap-4">
      <UiAlert v-if="fields.length === 0">
        <UiAlertTitle>{{ t('pages.sceneEditor.empty.title') }}</UiAlertTitle>
        <UiAlertDescription>{{ t('pages.sceneEditor.empty.description') }}</UiAlertDescription>
      </UiAlert>

      <ol v-else class="grid gap-4">
        <li v-for="(field, index) in fields" :key="field.key" class="min-w-0">
          <SceneTextFields
            :index="index"
            :last="index === fields.length - 1"
            :scrolling="field.value.scroll !== 'fixed'"
            :disabled="submitting"
            @move="(to) => move(index, to)"
            @remove="removeAt(index)"
          />
        </li>
      </ol>

      <UiButton type="button" variant="outline" class="w-full sm:w-fit" data-add-text @click="add">
        {{ t('pages.sceneEditor.add') }}
      </UiButton>
    </fieldset>

    <UiAlert v-if="failure" variant="destructive">
      <UiAlertTitle>{{ t('pages.sceneEditor.failure.title') }}</UiAlertTitle>
      <UiAlertDescription>
        <p v-for="message in failure" :key="message">{{ message }}</p>
      </UiAlertDescription>
    </UiAlert>

    <div class="flex flex-wrap items-center gap-4">
      <UiButton type="submit" class="w-full sm:w-fit" :disabled="submitting">
        <UiSpinner v-if="submitting" />
        {{ t('pages.sceneEditor.submit') }}
      </UiButton>
      <p role="status" class="text-muted-foreground text-sm">
        {{ saved ? t('pages.sceneEditor.saved') : '' }}
      </p>
    </div>
  </form>
</template>
