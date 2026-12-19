<script setup lang="ts">
/** The question before the license key is unlinked from the identity. */
import { ConfirmDialog } from '@numen/ui'
import { WORDS as words } from '../../words'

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
  >
    <p class="sync-dialog__text">{{ words.unlinkKeyText }}</p>
    <p class="sync-dialog__text sync-dialog__text--hushed">{{ words.unlinkKeyStays }}</p>
  </ConfirmDialog>
</template>
