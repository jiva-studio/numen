<script setup lang="ts">
/**
 * Header of a saved search tab: title, run status dot, and query editor toggle.
 */
import { Button } from '@numen/ui'
import { WORDS as words } from '../../words'
import { EditIcon } from '../model/icons'
import type { StatusView } from '../lib/view'
import StatusDot from './StatusDot.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  title: string
  status: StatusView
  getNow: () => number
  isEditing: boolean
  editorId: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'toggle-editor'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onToggleEditor() {
  emit('toggle-editor')
}
</script>

<template>
  <header class="saved-search__header">
    <h2 class="saved-search__title">{{ title }}</h2>
    <StatusDot :status="status" :get-now="getNow" />
    <Button
      variant="ghost"
      size="icon-small"
      class="saved-search__edit"
      :aria-label="words.editQuery"
      :aria-expanded="isEditing"
      :aria-controls="isEditing ? editorId : undefined"
      @click="onToggleEditor"
    >
      <EditIcon :size="16" aria-hidden="true" />
    </Button>
  </header>
</template>
