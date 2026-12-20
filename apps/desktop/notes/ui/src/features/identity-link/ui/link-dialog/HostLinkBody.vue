<script setup lang="ts">
/**
 * The body of the dialog of a device that has the account, one size in every view. A stage of a fixed height holds
 * the QR code (a spinner in its frame until the code arrives), then the new device to approve, then the check of the
 * end; the two steps stay under it. A failure covers the stage and the steps, and a problem takes the place of the
 * steps, so neither moves anything.
 */
import { computed } from 'vue'
import { ErrorState } from '@numen/ui'
import type { LinkInfo } from '@/entities/identity'
import { isQrView, type LinkView } from '../../lib/phases'
import { WORDS as words } from '../../words'
import LinkLinkedView from './LinkLinkedView.vue'
import LinkPeerView from './LinkPeerView.vue'
import LinkQrView from './LinkQrView.vue'
import LinkSteps from './LinkSteps.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  view: LinkView
  link: LinkInfo | undefined
  problem: string
}>()

/* --------------------------------- State ---------------------------------- */
const failure = computed(() => {
  if (props.view === 'stalled') return { heading: words.linkStalledTitle, message: words.linkStalled }
  if (props.view === 'refused') return { heading: words.linkRefusedTitle, message: props.problem }
  if (props.view === 'failed') {
    return { heading: words.linkFailedTitle, message: words.linkReason(props.link?.reason) }
  }
  return undefined
})
const isProblemShown = computed(() => failure.value === undefined && props.problem !== '')
const isPeerShown = computed(() => props.view === 'peer' || props.view === 'linking')
</script>

<template>
  <div class="host-link">
    <div class="host-link__stage">
      <LinkQrView v-if="isQrView(view)" :qr-text="link?.qrText ?? ''" />
      <LinkPeerView
        v-else-if="isPeerShown && link"
        :name="link.peerName"
        :fingerprint="link.peerFingerprint"
      />
      <LinkLinkedView v-else-if="view === 'linked'" :name="link?.peerName ?? ''" />
    </div>
    <LinkSteps
      class="host-link__steps"
      :class="{ 'host-link__steps--hidden': failure !== undefined || isProblemShown }"
      :view="view"
    />
    <p v-if="isProblemShown" role="alert" class="host-link__problem">{{ problem }}</p>
    <ErrorState
      v-if="failure"
      class="host-link__failure"
      :heading="failure.heading"
      :message="failure.message"
    />
  </div>
</template>

<style scoped>
.host-link {
  display: grid;
  grid-template-rows: 12.5rem auto;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--numen-inset-wide);
}

.host-link__stage {
  display: flex;
  grid-area: 1 / 1;
  align-items: center;
  justify-content: center;
  min-block-size: 0;
}

.host-link__steps {
  grid-area: 2 / 1;
  white-space: nowrap;
}

.host-link__steps--hidden {
  visibility: hidden;
}

.host-link__problem {
  display: -webkit-box;
  grid-area: 2 / 1;
  margin: 0;
  overflow: hidden;
  color: var(--numen-alarm);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.host-link__failure {
  grid-area: 1 / 1 / 3 / 2;
  overflow: hidden;
}
</style>
