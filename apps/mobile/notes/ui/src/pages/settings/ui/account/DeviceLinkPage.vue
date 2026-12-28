<script setup lang="ts">
/**
 * The link of a device, as a page of the identity. `link`: the QR code of this phone on a white rounded square, as
 * wide as the page allows, with a spinner in its place until the account server gave the link a channel; a sheet asks
 * about the device that scanned it, with its fingerprint to compare. `scan`: the camera reading the code of another
 * device; a sheet asks whether to use its identity. While the link waits a spinner shows; a failure is written on the
 * page, and the camera is tried again from the foot.
 */
import { computed } from 'vue'
import { Fingerprint } from '@lucide/vue'
import { ActionSheet, CodeHeading, PageNote } from '@numen/mobile-ui'
import { QrCode, reportFailure, runInBackground, Spinner, type ScannerCamera } from '@numen/ui'
import { LinkScanner } from '@/features/device-link'
import { t } from '@/shared/lib/t'
import type { AccountLink } from '../../model/useAccountLink'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ page: 'link' | 'scan'; link: AccountLink; camera?: ScannerCamera }>()

/* --------------------------------- State ---------------------------------- */
const { device, attempt } = props.link
const shown = device.link
const problem = device.problem
const phase = computed(() => shown.value?.phase)
const isCodeShown = computed(
  () =>
    props.page === 'link' &&
    problem.value === '' &&
    (phase.value === undefined || phase.value === 'waitingForChannel' || phase.value === 'waitingForPeer'),
)
const isScanning = computed(() => props.page === 'scan' && shown.value === undefined && problem.value === '')
const isWaiting = computed(
  () =>
    problem.value === '' &&
    !isCodeShown.value &&
    !isScanning.value &&
    phase.value !== 'confirmPeer' &&
    phase.value !== 'confirmAccount',
)

/* -------------------------------- Handlers -------------------------------- */
function onAnswer(isApproved: boolean): void {
  runInBackground(device.answer(isApproved), reportFailure)
}

function onScanned(text: string): void {
  runInBackground(device.readCode(text), reportFailure)
}
</script>

<template>
  <div data-testid="device-link">
    <template v-if="isCodeShown">
      <div class="device-link__code">
        <QrCode
          v-if="shown?.qrText"
          class="device-link__qr"
          :text="shown.qrText"
          :label="t('deviceLink.linkQr')"
        />
        <Spinner v-else />
      </div>
      <PageNote is-centered>{{ t('deviceLink.hostStep') }}</PageNote>
    </template>
    <template v-if="isScanning">
      <div class="device-link__camera">
        <LinkScanner :key="attempt" v-bind="camera === undefined ? {} : { camera }" @scanned="onScanned" />
      </div>
      <PageNote>{{ t('deviceLink.joinHint') }}</PageNote>
    </template>
    <div v-if="isWaiting" class="device-link__waiting"><Spinner /></div>
    <PageNote v-if="problem" tone="alarm" role="alert">{{ problem }}</PageNote>

    <ActionSheet
      :open="phase === 'confirmPeer'"
      :title="shown?.peerName ?? ''"
      :detail="t('deviceLink.compare')"
      :items="[]"
      :cancel-label="t('deviceLink.decline')"
      :done-label="t('deviceLink.approve')"
      @done="onAnswer(true)"
      @cancel="onAnswer(false)"
    >
      <CodeHeading :icon="Fingerprint" :title="t('settings.identity.title')" :code="shown?.peerFingerprint ?? ''" />
    </ActionSheet>
    <ActionSheet
      :open="phase === 'confirmAccount'"
      :title="t('deviceLink.joinQuestion', { account: shown?.accountFingerprint ?? '' })"
      :items="[]"
      :cancel-label="t('settings.cancel')"
      :done-label="t('deviceLink.join')"
      @done="onAnswer(true)"
      @cancel="onAnswer(false)"
    />
  </div>
</template>

<style scoped>
/* The code on the white it is drawn on, rounded like a card, for the camera of the other device. */
.device-link__code {
  display: grid;
  place-items: center;
  inline-size: min(100%, 20rem);
  aspect-ratio: 1;
  margin: 0 auto 1.5rem;
  overflow: hidden;
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}

.device-link__qr {
  inline-size: 100%;
  block-size: 100%;
}

/* The view of the camera, where the code of the other device is shown. */
.device-link__camera {
  margin-block-end: 1.5rem;
  overflow: hidden;
  border-radius: var(--numen-radius-sheet);
}

.device-link__waiting {
  display: grid;
  place-items: center;
  min-block-size: 8rem;
}
</style>
