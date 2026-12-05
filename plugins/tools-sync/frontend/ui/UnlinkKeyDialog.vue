<script setup lang="ts">
/** The question before the license key is unlinked from the identity. */
import { ConfirmDialog } from '@numen/ui'
import { WORDS as words } from '../words'

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="words.unlinkKeyQuestion"
    :close-label="words.closeDialog"
    :confirm-text="words.unlinkKey"
    :cancel-text="words.cancel"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  />
</template>
