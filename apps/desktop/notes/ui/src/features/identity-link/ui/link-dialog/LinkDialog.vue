<script setup lang="ts">
/**
 * The dialog of a device that has the account: it shows its QR code at once for the new device to scan, with two
 * steps and a button that copies the link for a device without a camera. The new device then asks to join, and this
 * dialog shows its name and fingerprint in the place of the code to approve, and the end in the same place. The
 * dialog keeps one size through every view. Escape closes it. It draws the state it is given and says what
 * the person did.
 */
import { Dialog } from '@numen/ui'
import type { HostState } from '../../model/types'
import { WORDS as words } from '../../words'
import LinkActions from './LinkActions.vue'
import HostLinkBody from './HostLinkBody.vue'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{ state: HostState }>()

const emit = defineEmits<{
  (e: 'extra'): void
  (e: 'submit'): void
  (e: 'decline'): void
  (e: 'close'): void
}>()
</script>

<template>
  <Dialog
    is-form
    :label="words.linkHostTitle"
    :close-label="words.linkClose"
    size="md"
    :step="state.view"
    @submit="emit('submit')"
    @cancel="emit('close')"
  >
    <HostLinkBody :view="state.view" :link="state.link" :problem="state.problem" />
    <template #actions>
      <LinkActions
        :view="state.view"
        :is-busy="state.isBusy"
        :has-input="false"
        :is-pasting="false"
        v-bind="state.extra === undefined ? {} : { extra: state.extra }"
        @close="emit('close')"
        @decline="emit('decline')"
        @extra="emit('extra')"
      />
    </template>
  </Dialog>
</template>
