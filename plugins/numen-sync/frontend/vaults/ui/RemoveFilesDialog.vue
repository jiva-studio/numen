<script setup lang="ts">
/** The question before the files whose removal paused the sync of a vault are removed. */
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
    :label="t('removeFiles.question', { name })"
    :text="t('removeFiles.text')"
    :close-label="t('dialog.close')"
    :confirm-text="t('removeFiles.action')"
    :cancel-text="t('dialog.cancel')"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  />
</template>
