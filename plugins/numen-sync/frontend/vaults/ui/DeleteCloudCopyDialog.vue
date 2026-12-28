<script setup lang="ts">
/** The question before the cloud copy of a vault that is not synced on this device is deleted. */
import { ConfirmDialog } from '@numen/ui'
import { t } from '../../lib/t'

defineProps<{ name: string }>()

const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()
</script>

<template>
  <ConfirmDialog
    tone="danger"
    :label="t('deleteCopy.question', { name })"
    :text="t('deleteCopy.text')"
    :close-label="t('dialog.close')"
    :confirm-text="t('deleteCopy.confirm')"
    :cancel-text="t('dialog.cancel')"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  />
</template>
