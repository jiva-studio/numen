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
import { DEVICE_LINK_WORDS, LinkScanner } from '@/features/device-link'
import type { AccountLink } from '../../model/useAccountLink'
import { WORDS } from '../../words'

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
          :label="DEVICE_LINK_WORDS.linkQr"
        />
        <Spinner v-else />
      </div>
      <PageNote is-centered>{{ DEVICE_LINK_WORDS.hostStep }}</PageNote>
    </template>
    <template v-if="isScanning">
      <div class="device-link__camera">
        <LinkScanner :key="attempt" v-bind="camera === undefined ? {} : { camera }" @scanned="onScanned" />
      </div>
      <PageNote>{{ DEVICE_LINK_WORDS.joinHint }}</PageNote>
    </template>
    <div v-if="isWaiting" class="device-link__waiting"><Spinner /></div>
    <PageNote v-if="problem" tone="alarm" role="alert">{{ problem }}</PageNote>

    <ActionSheet
      :open="phase === 'confirmPeer'"
      :title="shown?.peerName ?? ''"
      :detail="DEVICE_LINK_WORDS.compare"
      :items="[]"
      :cancel-label="DEVICE_LINK_WORDS.decline"
      :done-label="DEVICE_LINK_WORDS.approve"
      @done="onAnswer(true)"
      @cancel="onAnswer(false)"
    >
      <CodeHeading :icon="Fingerprint" :title="WORDS.identity" :code="shown?.peerFingerprint ?? ''" />
    </ActionSheet>
    <ActionSheet
      :open="phase === 'confirmAccount'"
      :title="DEVICE_LINK_WORDS.joinQuestion(shown?.accountFingerprint ?? '')"
      :items="[]"
      :cancel-label="WORDS.cancel"
      :done-label="DEVICE_LINK_WORDS.join"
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
