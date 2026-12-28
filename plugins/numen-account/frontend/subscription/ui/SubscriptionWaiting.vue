<script setup lang="ts">
/**
 * Spinner banners shown while waiting for payment or a plan change.
 */
import { Button, Spinner } from '@numen/ui'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  isPaying: boolean
  isChanging: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'cancel'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onCancel(): void {
  emit('cancel')
}
</script>

<template>
  <div v-if="isPaying" class="subscription__waiting">
    <p role="status" class="subscription__waiting-text">
      <Spinner class="subscription__spinner" />
      <span>{{ t('payment.waiting') }}</span>
    </p>
    <Button type="button" variant="ghost" size="small" @click="onCancel">
      {{ t('dialog.cancel') }}
    </Button>
  </div>
  <div v-else-if="isChanging" class="subscription__waiting">
    <p role="status" class="subscription__waiting-text">
      <Spinner class="subscription__spinner" />
      <span>{{ t('plan.changing') }}</span>
    </p>
  </div>
</template>
