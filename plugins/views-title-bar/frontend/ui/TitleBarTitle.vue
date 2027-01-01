<script setup lang="ts">
/**
 * The title of the title bar: a vault-switcher button when vaults exist, or plain text.
 */
import { useTemplateRef, watch } from 'vue'
import type { TitleParts } from '../lib/title'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  title: TitleParts
  hasVaults: boolean
  isListOpen: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'toggle'): void
  (event: 'trigger-change', element: HTMLElement | null): void
}>()

/* --------------------------------- State ---------------------------------- */
const button = useTemplateRef<HTMLButtonElement>('button')

/* --------------------------------- Hooks ---------------------------------- */
watch(
  button,
  (element) => {
    emit('trigger-change', element)
  },
  { immediate: true },
)

/* -------------------------------- Handlers -------------------------------- */
function onToggle(): void {
  emit('toggle')
}
</script>

<template>
  <button
    v-if="hasVaults"
    ref="button"
    type="button"
    class="title-bar__title title-bar__title--trigger"
    data-title
    data-title-bar-focusable
    aria-haspopup="dialog"
    :aria-expanded="isListOpen"
    style="--wails-draggable: no-drag"
    @click="onToggle"
  >
    <span v-if="title.app">{{ title.app }}</span>
    <span v-if="title.emoji" class="title-bar__emoji" aria-hidden="true">
      {{ title.emoji }}
    </span>
    <span>{{ title.vault }}</span>
  </button>
  <span v-else class="title-bar__title" data-title>
    <span v-if="title.app">{{ title.app }}</span>
    <span v-if="title.emoji" class="title-bar__emoji" aria-hidden="true">
      {{ title.emoji }}
    </span>
    <span>{{ title.vault }}</span>
  </span>
</template>
