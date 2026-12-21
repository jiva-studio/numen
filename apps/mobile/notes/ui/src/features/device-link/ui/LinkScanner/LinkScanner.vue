<script setup lang="ts">
/**
 * The camera of the phone reading the QR code of another device, the one that faces away from the person. It emits
 * the text of the first code it reads; a camera that is not allowed or does not open says so in its frame.
 */
import { QrScanner, type ScannerCamera } from '@numen/ui'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ camera?: ScannerCamera }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ scanned: [text: string] }>()

/* --------------------------------- State ---------------------------------- */
const scannerWords = {
  starting: WORDS.cameraStarting,
  cameraName: WORDS.cameraName,
  rejectedCode: WORDS.rejectedCode,
  camera: WORDS.cameraFailure,
}
</script>

<template>
  <QrScanner
    :words="scannerWords"
    v-bind="camera === undefined ? {} : { camera }"
    @scanned="emit('scanned', $event)"
  />
</template>
