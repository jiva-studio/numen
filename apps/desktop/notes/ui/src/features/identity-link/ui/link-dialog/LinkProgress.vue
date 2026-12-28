<script setup lang="ts">
/** What a link of a new device draws in each view after the scan: a status, its own name and fingerprint, the account, the end. */
import { computed } from 'vue'
import { ErrorState } from '@numen/ui'
import type { LinkInfo } from '@/entities/identity'
import type { Fact } from '../../lib/types'
import { getLinkReason } from '../../lib/linkReason'
import { isOwnFactsView, type LinkView } from '../../lib/phases'
import { t } from '@/shared/lib/t'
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
        { label: t('link.deviceName'), value: props.link.deviceName, isMono: false },
        { label: t('link.deviceFingerprint'), value: props.link.deviceFingerprint, isMono: true },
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
      :title="t('link.preparingTitle')"
      :detail="t('link.preparingDetail')"
    />
    <ErrorState
      v-else-if="view === 'stalled'"
      :heading="t('link.notStartedTitle')"
      :message="t('link.serverUnavailable')"
    />
    <ErrorState
      v-else-if="view === 'refused'"
      :heading="t('link.notStartedTitle')"
      :message="problem"
    />
    <LinkStatus
      v-else-if="view === 'waiting'"
      :title="t('link.waitingTitle')"
      :detail="t('link.waitingDetail')"
    />
    <p v-else-if="view === 'account' && link">
      {{ t('link.joinQuestion', { account: link.accountFingerprint }) }}
    </p>
    <LinkStatus
      v-else-if="view === 'linked'"
      is-done
      :title="t('link.doneTitle')"
      :detail="t('link.doneDetail')"
    />
    <ErrorState
      v-else-if="view === 'failed'"
      :heading="t('link.failedTitle')"
      :message="getLinkReason(link?.reason)"
    />
    <LinkStatus v-else :title="t('link.linkingTitle')" :detail="t('link.linkingDetail')" />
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
