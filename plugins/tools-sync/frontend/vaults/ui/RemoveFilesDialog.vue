<script setup lang="ts">
/** The question before the files whose removal paused the sync of a vault are removed. */
import { ConfirmDialog } from '@numen/ui'
import { WORDS as words } from '../../words'

defineProps<{ name: string }>()

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="words.removeFilesQuestion(name)"
    :text="words.removeFilesText"
    :close-label="words.closeDialog"
    :confirm-text="words.removeFiles"
    :cancel-text="words.cancel"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  />
</template>
