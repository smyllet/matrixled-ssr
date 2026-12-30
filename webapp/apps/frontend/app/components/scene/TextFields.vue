<script setup lang="ts">
import { ArrowDown, ArrowUp, Trash } from '@lucide/vue'
import type { ComponentPublicInstance } from 'vue'
import { COORDINATE_LIMIT, MAXIMUM_SPEED, SCROLLS, SIZES, isColor } from '@/lib/scene/form'

/**
 * The fields of one text, inside the form of the scene editor. They are bound
 * without `v-bind="componentField"`: see `sheet/scene/edit.vue` for the numbers;
 * for the others, its blur handler would validate again and erase the message of
 * a refusal by the API before anything was corrected.
 */
const props = defineProps<{
  index: number
  last: boolean
  scrolling: boolean
  disabled: boolean
}>()

const emit = defineEmits<{ move: [to: number]; remove: [] }>()

const { t } = useI18n()

const position = computed(() => ({ position: props.index + 1 }))
const path = (field: string) => `nodes[${props.index}].${field}`

const up = useTemplateRef<ComponentPublicInstance>('up')
const down = useTemplateRef<ComponentPublicInstance>('down')

/**
 * Moving the row in the page drops the focus: give it back, on the other button
 * when the row has reached an end.
 */
async function move(step: -1 | 1) {
  emit('move', props.index + step)
  await nextTick()

  const buttons = step === -1 ? [up.value, down.value] : [down.value, up.value]
  const enabled = buttons.find((button) => !(button?.$el as HTMLButtonElement).disabled)

  ;(enabled?.$el as HTMLButtonElement | undefined)?.focus()
}
</script>

<template>
  <section
    class="grid gap-4 rounded-lg border p-4"
    :aria-label="t('pages.sceneEditor.text.title', position)"
  >
    <div class="flex items-center justify-between gap-2">
      <h3 class="font-medium">{{ t('pages.sceneEditor.text.title', position) }}</h3>
      <div class="flex gap-2">
        <UiButton
          ref="up"
          type="button"
          variant="outline"
          size="icon"
          :disabled="index === 0"
          :aria-label="t('pages.sceneEditor.text.moveUp', position)"
          @click="move(-1)"
        >
          <ArrowUp />
        </UiButton>
        <UiButton
          ref="down"
          type="button"
          variant="outline"
          size="icon"
          :disabled="last"
          :aria-label="t('pages.sceneEditor.text.moveDown', position)"
          @click="move(1)"
        >
          <ArrowDown />
        </UiButton>
        <UiButton
          type="button"
          variant="destructive"
          size="icon"
          :aria-label="t('pages.sceneEditor.text.remove', position)"
          @click="emit('remove')"
        >
          <Trash />
        </UiButton>
      </div>
    </div>

    <UiFormField v-slot="{ value, handleChange }" :name="path('text')">
      <UiFormItem>
        <UiFormLabel>{{ t('pages.sceneEditor.fields.text') }}</UiFormLabel>
        <UiFormControl>
          <UiInput
            :model-value="value"
            autocomplete="off"
            data-text-content
            @update:model-value="handleChange"
          />
        </UiFormControl>
        <UiFormMessage />
      </UiFormItem>
    </UiFormField>

    <div class="grid items-start gap-4 sm:grid-cols-2">
      <UiFormField
        v-for="axis in ['x', 'y'] as const"
        :key="axis"
        v-slot="{ value, handleChange }"
        :name="path(axis)"
      >
        <UiFormItem>
          <UiFormLabel>{{ t(`pages.sceneEditor.fields.${axis}`) }}</UiFormLabel>
          <UiFormControl>
            <UiNumberField
              :model-value="value"
              :min="-COORDINATE_LIMIT"
              :max="COORDINATE_LIMIT"
              :step="1"
              :disabled="disabled"
              @update:model-value="handleChange"
            >
              <UiNumberFieldContent>
                <UiNumberFieldDecrement />
                <UiNumberFieldInput />
                <UiNumberFieldIncrement />
              </UiNumberFieldContent>
            </UiNumberField>
          </UiFormControl>
          <UiFormMessage />
        </UiFormItem>
      </UiFormField>

      <UiFormField v-slot="{ value, handleChange }" :name="path('color')">
        <UiFormItem>
          <UiFormLabel>{{ t('pages.sceneEditor.fields.color') }}</UiFormLabel>
          <div class="flex gap-2">
            <!-- The native picker only takes a complete color: black stands in while one is typed. -->
            <UiInput
              type="color"
              class="w-12 shrink-0 cursor-pointer p-1"
              :aria-label="t('pages.sceneEditor.fields.colorPicker')"
              :model-value="isColor(value) ? value.toLowerCase() : '#000000'"
              @update:model-value="handleChange"
            />
            <UiFormControl>
              <UiInput
                :model-value="value"
                autocomplete="off"
                spellcheck="false"
                @update:model-value="handleChange"
              />
            </UiFormControl>
          </div>
          <UiFormMessage />
        </UiFormItem>
      </UiFormField>

      <UiFormField v-slot="{ value, handleChange }" :name="path('size')">
        <UiFormItem>
          <UiFormLabel>{{ t('pages.sceneEditor.fields.size') }}</UiFormLabel>
          <UiSelect
            :model-value="value"
            :disabled="disabled"
            @update:model-value="handleChange($event)"
          >
            <UiFormControl>
              <UiSelectTrigger class="w-full">
                <UiSelectValue />
              </UiSelectTrigger>
            </UiFormControl>
            <UiSelectContent>
              <UiSelectItem v-for="size in SIZES" :key="size" :value="size">
                {{ t(`pages.sceneEditor.size.${size}`) }}
              </UiSelectItem>
            </UiSelectContent>
          </UiSelect>
          <UiFormMessage />
        </UiFormItem>
      </UiFormField>

      <UiFormField v-slot="{ value, handleChange }" :name="path('scroll')">
        <UiFormItem>
          <UiFormLabel>{{ t('pages.sceneEditor.fields.scroll') }}</UiFormLabel>
          <UiSelect
            :model-value="value"
            :disabled="disabled"
            @update:model-value="handleChange($event)"
          >
            <UiFormControl>
              <UiSelectTrigger class="w-full">
                <UiSelectValue />
              </UiSelectTrigger>
            </UiFormControl>
            <UiSelectContent>
              <UiSelectItem v-for="scroll in SCROLLS" :key="scroll" :value="scroll">
                {{ t(`pages.sceneEditor.scroll.${scroll}`) }}
              </UiSelectItem>
            </UiSelectContent>
          </UiSelect>
          <UiFormMessage />
        </UiFormItem>
      </UiFormField>

      <!-- v-show, not v-if: the speed of a text made fixed must be found back. -->
      <div v-show="scrolling">
        <UiFormField v-slot="{ value, handleChange }" :name="path('speed')">
          <UiFormItem>
            <UiFormLabel>{{ t('pages.sceneEditor.fields.speed') }}</UiFormLabel>
            <UiFormControl>
              <UiNumberField
                :model-value="value"
                :min="1"
                :max="MAXIMUM_SPEED"
                :step="1"
                :disabled="disabled"
                @update:model-value="handleChange"
              >
                <UiNumberFieldContent>
                  <UiNumberFieldDecrement />
                  <UiNumberFieldInput />
                  <UiNumberFieldIncrement />
                </UiNumberFieldContent>
              </UiNumberField>
            </UiFormControl>
            <UiFormMessage />
          </UiFormItem>
        </UiFormField>
      </div>
    </div>
  </section>
</template>
