<script setup lang="ts">
/** The question before the license key is unlinked from the identity. */
import { ConfirmDialog } from '@numen/ui'
import { t } from '../../lib/t'

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="t('key.unlinkQuestion')"
    :close-label="t('dialog.close')"
    :confirm-text="t('key.unlink')"
    :cancel-text="t('dialog.cancel')"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <p class="sync-dialog__text">{{ t('key.unlinkText') }}</p>
    <p class="sync-dialog__text sync-dialog__text--hushed">{{ t('key.unlinkStays') }}</p>
  </ConfirmDialog>
</template>
