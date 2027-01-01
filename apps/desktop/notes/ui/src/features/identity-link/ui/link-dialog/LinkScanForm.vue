<script setup lang="ts">
/**
 * What a new device scans with: the camera across the whole width or, once the person chooses to paste, a field to
 * paste the link of the other device into. A machine without a camera, or a camera that fails to open, says so in
 * the frame of the scanner, the same frame the recovery kit scan has.
 */
import { computed } from 'vue'
import { FieldMessage, QrScanner, Toast, type ScannerCamera } from '@numen/ui'
import { t } from '@/shared/lib/t'
import LinkField from './LinkField.vue'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{
  modelValue: string
  problem: string
  isInvalidText: boolean
  phase: 'camera' | 'paste'
  attempt: number
  camera?: ScannerCamera
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', text: string): void
  (e: 'scanned', text: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const scannerWords = computed(() => ({
  starting: t('camera.starting'),
  cameraName: t('camera.name'),
  rejectedCode: t('link.rejectedCode'),
  camera: {
    denied: t('camera.denied'),
    missing: t('camera.missing'),
    busy: t('camera.busy'),
    failed: t('camera.failed'),
  },
}))
</script>

<template>
  <div class="link-scan">
    <QrScanner
      v-if="phase === 'camera'"
      :key="attempt"
      :words="scannerWords"
      v-bind="camera === undefined ? {} : { camera }"
      @scanned="emit('scanned', $event)"
    />
    <template v-else>
      <LinkField
        :model-value="modelValue"
        :label="t('link.fromOtherDevice')"
        :problem="isInvalidText ? problem : ''"
        is-label-hidden
        is-mono
        @update:model-value="emit('update:modelValue', $event)"
      />
    </template>
    <FieldMessage v-if="phase === 'camera' && isInvalidText" :text="problem" is-error />
    <Toast v-if="!isInvalidText && problem" :text="problem" />
  </div>
</template>

<style scoped>
.link-scan {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset);
}
</style>
