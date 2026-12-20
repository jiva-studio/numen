<script setup lang="ts">
/** What a link of a new device draws in each view after the scan: a status, its own name and fingerprint, the account, the end. */
import { computed } from 'vue'
import { ErrorState } from '@numen/ui'
import type { LinkInfo } from '@/entities/identity'
import type { Fact } from '../../lib/types'
import { isOwnFactsView, type LinkView } from '../../lib/phases'
import { WORDS as words } from '../../words'
import LinkFacts from './LinkFacts.vue'
import LinkStatus from './LinkStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  view: LinkView
  link: LinkInfo | undefined
  problem: string
}>()

/* --------------------------------- State ---------------------------------- */
const ownFacts = computed<Fact[]>(() =>
  props.link !== undefined
    ? [
        { label: words.linkDeviceName, value: props.link.deviceName, isMono: false },
        { label: words.linkDeviceFingerprint, value: props.link.deviceFingerprint, isMono: true },
      ]
    : [],
)
const isOwnShown = computed(() => isOwnFactsView(props.view))
</script>

<template>
  <div class="link-progress">
    <LinkFacts v-if="isOwnShown && ownFacts.length > 0" :facts="ownFacts" />
    <LinkStatus
      v-if="view === 'preparing'"
      :title="words.linkPreparingTitle"
      :detail="words.linkPreparingDetail"
    />
    <ErrorState
      v-else-if="view === 'stalled'"
      :heading="words.linkStalledTitle"
      :message="words.linkStalled"
    />
    <ErrorState
      v-else-if="view === 'refused'"
      :heading="words.linkRefusedTitle"
      :message="problem"
    />
    <LinkStatus
      v-else-if="view === 'waiting'"
      :title="words.linkWaitingTitle"
      :detail="words.linkWaitingDetail"
    />
    <p v-else-if="view === 'account' && link">
      {{ words.linkJoinQuestion(link.accountFingerprint) }}
    </p>
    <LinkStatus
      v-else-if="view === 'linked'"
      is-done
      :title="words.linkDoneTitle"
      :detail="words.linkDoneDetail"
    />
    <ErrorState
      v-else-if="view === 'failed'"
      :heading="words.linkFailedTitle"
      :message="words.linkReason(link?.reason)"
    />
    <LinkStatus v-else :title="words.linkLinkingTitle" :detail="words.linkLinkingDetail" />
    <p v-if="problem !== '' && view !== 'refused'" role="alert" class="link-progress__problem">
      {{ problem }}
    </p>
  </div>
</template>

<style scoped>
.link-progress {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset-wide);
}

.link-progress__problem {
  margin: 0;
  color: var(--numen-alarm);
}
</style>
