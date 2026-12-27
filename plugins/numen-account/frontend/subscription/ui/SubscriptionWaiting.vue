<script setup lang="ts">
/**
 * Spinner banners shown while waiting for payment or a plan change.
 */
import { Button, Spinner } from '@numen/ui'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  isPaying: boolean
  isChanging: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'cancel'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onCancel(): void {
  if (props.isChanging) emit('cancel')
}
</script>

<template>
  <div v-if="isPaying" class="subscription__waiting">
    <p role="status" class="subscription__waiting-text">
      <Spinner class="subscription__spinner" />
      <span>{{ words.waitingForPayment }}</span>
    </p>
    <Button type="button" variant="ghost" size="small" @click="onCancel">
      {{ words.stopWaiting }}
    </Button>
  </div>
  <div v-else-if="isChanging" class="subscription__waiting">
    <p role="status" class="subscription__waiting-text">
      <Spinner class="subscription__spinner" />
      <span>{{ words.changingPlan }}</span>
    </p>
  </div>
</template>
