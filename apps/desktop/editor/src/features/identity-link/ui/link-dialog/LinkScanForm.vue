<script setup lang="ts">
/**
 * What a new device scans with: the camera across the whole width, a line in its place that says the machine has
 * no camera, or, once the person chooses to paste, a field to paste the link of the other device into. A camera
 * that fails to open says why in its own frame.
 */
import { QrScanner, type ScannerCamera } from '@numen/ui'
import { WORDS as shared } from '@/shared/ui/words'
import { WORDS as words } from '../../words'
import LinkField from './LinkField.vue'
import LinkStatus from './LinkStatus.vue'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{
  modelValue: string
  problem: string
  phase: 'checking' | 'camera' | 'missing' | 'paste'
  attempt: number
  camera?: ScannerCamera
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', text: string): void
  (e: 'scanned', text: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const scannerWords = {
  starting: shared.cameraStarting,
  cameraName: shared.cameraName,
  rejectedCode: words.linkRejectedCode,
  camera: shared.cameraFailure,
}
</script>

<template>
  <div class="link-scan">
    <div v-if="phase === 'checking'" class="link-scan__frame">
      <LinkStatus :title="words.linkCheckingCamera" :detail="words.linkCheckingCameraDetail" />
    </div>
    <div v-else-if="phase === 'missing'" class="link-scan__frame">
      <p role="status" class="link-scan__missing">{{ words.linkNoCamera }}</p>
    </div>
    <QrScanner
      v-else-if="phase === 'camera'"
      :key="attempt"
      :words="scannerWords"
      v-bind="camera === undefined ? {} : { camera }"
      @scanned="emit('scanned', $event)"
    />
    <template v-else>
      <LinkField
        :model-value="modelValue"
        :label="words.linkPaste"
        is-label-hidden
        is-mono
        @update:model-value="emit('update:modelValue', $event)"
      />
    </template>
    <p v-if="problem !== ''" role="alert" class="link-scan__problem">{{ problem }}</p>
  </div>
</template>

<style scoped>
.link-scan {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset);
}

.link-scan__frame {
  display: flex;
  align-items: center;
  justify-content: center;
  aspect-ratio: 4 / 3;
}

.link-scan__missing {
  margin: 0;
  color: var(--numen-hushed);
}

.link-scan__problem {
  margin: 0;
  color: var(--numen-alarm);
}
</style>
