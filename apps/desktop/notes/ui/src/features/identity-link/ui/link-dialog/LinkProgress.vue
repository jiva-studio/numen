<script setup lang="ts">
/** What a link in progress draws in each view: a status, the QR code, the new device, the account, the end. */
import { computed, watch } from 'vue'
import { ErrorState } from '@numen/ui'
import { AccountNeeded, type AccountPlugin, type LinkInfo, type LinkRole } from '@/entities/identity'
import type { Fact } from '../../lib/types'
import { isOwnFactsView, isQrView, isStepsView, type LinkView } from '../../lib/phases'
import { WORDS as words } from '../../words'
import LinkFacts from './LinkFacts.vue'
import LinkPeerView from './LinkPeerView.vue'
import LinkQrView from './LinkQrView.vue'
import LinkSteps from './LinkSteps.vue'
import LinkStatus from './LinkStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  view: LinkView
  link: LinkInfo | undefined
  role: LinkRole
  problem: string
  account?: AccountPlugin
}>()

const emit = defineEmits<{ (e: 'retry'): void }>()

const ACCOUNT_VIEWS: ReadonlySet<LinkView> = new Set(['preparing', 'stalled', 'waiting', 'linking'])

/* --------------------------------- State ---------------------------------- */
const ownFacts = computed<Fact[]>(() =>
  props.role === 'joiner' && props.link !== undefined
    ? [
        { label: words.linkDeviceName, value: props.link.deviceName, isMono: false },
        { label: words.linkDeviceFingerprint, value: props.link.deviceFingerprint, isMono: true },
      ]
    : [],
)
const isQrShown = computed(() => props.role === 'host' && isQrView(props.view))
const isStepsShown = computed(() => props.role === 'host' && isStepsView(props.view))
const isOwnShown = computed(() => isOwnFactsView(props.view))
/* A step that waits on the account server waits on Numen Account, which may be off. */
const isAccountNeeded = computed(
  () => props.account?.isEnabled.value === false && ACCOUNT_VIEWS.has(props.view),
)

/* A link that stalled while Numen Account was off was cancelled, so it starts again once the plugin runs. */
watch(
  () => props.account?.isEnabled.value,
  (isOn, wasOn) => {
    if (isOn === true && wasOn === false && props.view === 'stalled') emit('retry')
  },
)
</script>

<template>
  <div class="link-progress">
    <LinkFacts v-if="isOwnShown && ownFacts.length > 0" :facts="ownFacts" />
    <LinkQrView v-if="isQrShown" :qr-text="link?.qrText ?? ''" />
    <LinkSteps v-if="isStepsShown" :view="view" />
    <AccountNeeded
      v-if="isAccountNeeded && account"
      :action="words.linkViaAccount"
      :note="words.linkViaAccountNote"
      :account="account"
    />
    <template v-else-if="isStepsShown && view !== 'peer'" />
    <LinkStatus
      v-else-if="view === 'preparing'"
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
    <LinkPeerView
      v-else-if="view === 'peer' && link"
      :name="link.peerName"
      :fingerprint="link.peerFingerprint"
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
