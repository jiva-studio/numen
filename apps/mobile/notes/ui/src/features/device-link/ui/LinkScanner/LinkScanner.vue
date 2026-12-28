<script setup lang="ts">
/**
 * The camera of the phone reading the QR code of another device, the one that faces away from the person. It emits
 * the text of the first code it reads; a camera that is not allowed or does not open says so in its frame.
 */
import { computed } from 'vue'
import { QrScanner, type ScannerCamera } from '@numen/ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ camera?: ScannerCamera }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ scanned: [text: string] }>()

/* --------------------------------- State ---------------------------------- */
const scannerWords = computed(() => ({
  starting: t('deviceLink.cameraStarting'),
  cameraName: t('deviceLink.cameraName'),
  rejectedCode: t('identity.failures.linkTextInvalid'),
  camera: {
    denied: t('deviceLink.cameraDenied'),
    missing: t('deviceLink.cameraMissing'),
    busy: t('deviceLink.cameraBusy'),
    failed: t('deviceLink.cameraFailed'),
  },
}))
</script>

<template>
  <QrScanner
    :words="scannerWords"
    v-bind="camera === undefined ? {} : { camera }"
    @scanned="emit('scanned', $event)"
  />
</template>
