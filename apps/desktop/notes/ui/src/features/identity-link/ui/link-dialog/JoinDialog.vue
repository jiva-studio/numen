<script setup lang="ts">
/**
 * The dialog of a new device: the camera scans the QR code of a device that has the account, a machine without a
 * camera says so in the frame of the scanner, and the person may choose to paste its link into a field instead. Then
 * it shows the name of this device and asks whether to join the identity. Escape closes it. It draws the state it
 * is given and says what the person did.
 */
import { Dialog, type ScannerCamera } from '@numen/ui'
import type { AccountPlugin } from '@/entities/identity'
import type { JoinState } from '../../model/types'
import { WORDS as words } from '../../words'
import LinkActions from './LinkActions.vue'
import LinkProgress from './LinkProgress.vue'
import LinkScanForm from './LinkScanForm.vue'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{ state: JoinState; camera?: ScannerCamera; account?: AccountPlugin }>()

const emit = defineEmits<{
  (e: 'change', text: string): void
  (e: 'scanned', text: string): void
  (e: 'extra'): void
  (e: 'submit'): void
  (e: 'decline'): void
  (e: 'close'): void
}>()
</script>

<template>
  <Dialog
    is-form
    :label="words.linkJoinTitle"
    :close-label="words.linkClose"
    :hint="state.hint"
    size="md"
    :step="state.view"
    @submit="emit('submit')"
    @cancel="emit('close')"
  >
    <LinkScanForm
      v-if="state.view === 'scan'"
      :model-value="state.text"
      :problem="state.problem"
      :phase="state.phase"
      :attempt="state.attempt"
      v-bind="camera === undefined ? {} : { camera }"
      @update:model-value="emit('change', $event)"
      @scanned="emit('scanned', $event)"
    />
    <LinkProgress
      v-else
      :view="state.view"
      :link="state.link"
      role="joiner"
      :problem="state.problem"
      v-bind="account === undefined ? {} : { account }"
      @retry="emit('submit')"
    />
    <template #actions>
      <LinkActions
        :view="state.view"
        :is-busy="state.isBusy"
        :has-input="state.hasInput"
        :is-pasting="state.isPasting"
        v-bind="state.extra === undefined ? {} : { extra: state.extra }"
        @extra="emit('extra')"
        @close="emit('close')"
        @decline="emit('decline')"
      />
    </template>
  </Dialog>
</template>
