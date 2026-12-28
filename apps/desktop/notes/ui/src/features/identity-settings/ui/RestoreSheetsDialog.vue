<script setup lang="ts">
/**
 * The dialog that restores an identity from two sheets of a recovery kit by their QR codes. One camera session
 * reads the first sheet and then the second, which starts the restore. It has no field and no button; Escape and
 * the backdrop cancel it. A camera that does not open says why in its frame, and the dialog stays.
 */
import { computed } from 'vue'
import { QrScanner, StageList, type ScannerCamera } from '@numen/ui'
import { getRestoreStages } from '../model/getRestoreStages'
import { t } from '@/shared/lib/t'
import IdentityDialog from './IdentityDialog.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  slots: readonly (number | undefined)[]
  note: string
  problem: string
  isBusy: boolean
  camera?: ScannerCamera
}>()

const emit = defineEmits<{
  (e: 'scanned', text: string): void
  (e: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const stages = computed(() => getRestoreStages(props.slots, props.isBusy, props.problem !== ''))
const scannerWords = computed(() => ({
  starting: t('camera.starting'),
  cameraName: t('camera.name'),
  rejectedCode: t('restore.rejectedCode'),
  camera: {
    denied: t('camera.denied'),
    missing: t('camera.missing'),
    busy: t('camera.busy'),
    failed: t('camera.failed'),
  },
}))
</script>

<template>
  <IdentityDialog
    :title="t('restore.scanTitle')"
    :hint="t('restore.sheetsHint')"
    @cancel="emit('cancel')"
  >
    <QrScanner
      is-continuous
      :words="scannerWords"
      v-bind="camera === undefined ? {} : { camera }"
      @scanned="emit('scanned', $event)"
    />
    <StageList :stages="stages" />
    <p
      v-if="problem !== ''"
      role="alert"
      class="restore-sheets__line restore-sheets__line--problem"
    >
      {{ problem }}
    </p>
    <p
      v-else-if="note !== ''"
      role="alert"
      class="restore-sheets__line restore-sheets__line--problem"
    >
      {{ note }}
    </p>
  </IdentityDialog>
</template>

<style scoped>
.restore-sheets__line {
  margin: 0;
  color: var(--numen-hushed);
}

.restore-sheets__line--problem {
  color: var(--numen-alarm);
}
</style>
