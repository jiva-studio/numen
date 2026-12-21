<script setup lang="ts">
/**
 * The link of a device on the Numen Sync screen. The phone that shows its QR code asks about the device that scanned
 * it; the phone that reads a code with its camera asks whether to use the identity of that device. While the link
 * waits, a spinner shows; a failure is written under it with "Try again" for the camera.
 */
import { computed } from 'vue'
import { Button, Spinner, type ScannerCamera } from '@numen/ui'
import type { PhoneLink } from '@/entities/identity'
import { DEVICE_LINK_WORDS, LinkCode, LinkScanner } from '@/features/device-link'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  mode: 'show' | 'scan'
  link: PhoneLink | undefined
  problem: string
  isBusy: boolean
  attempt: number
  camera?: ScannerCamera
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  scanned: [text: string]
  answer: [isApproved: boolean]
  retry: []
  close: []
}>()

/* --------------------------------- State ---------------------------------- */
const phase = computed(() => props.link?.phase)
const isCodeShown = computed(
  () =>
    props.mode === 'show' &&
    props.problem === '' &&
    (phase.value === undefined ||
      phase.value === 'waitingForChannel' ||
      phase.value === 'waitingForPeer'),
)
const isScanning = computed(
  () => props.mode === 'scan' && props.link === undefined && props.problem === '',
)
const isWaiting = computed(
  () =>
    props.problem === '' &&
    !isCodeShown.value &&
    !isScanning.value &&
    phase.value !== 'confirmPeer' &&
    phase.value !== 'confirmAccount' &&
    phase.value !== 'linked',
)
</script>

<template>
  <section class="sync-link" data-testid="device-link">
    <template v-if="isCodeShown">
      <LinkCode :qr-text="link?.qrText ?? ''" />
      <p class="sync-link__lead">{{ DEVICE_LINK_WORDS.hostStep }}</p>
    </template>
    <template v-if="isScanning">
      <LinkScanner
        :key="attempt"
        v-bind="camera === undefined ? {} : { camera }"
        @scanned="emit('scanned', $event)"
      />
      <p class="sync-link__lead">{{ DEVICE_LINK_WORDS.joinHint }}</p>
    </template>
    <template v-if="link && phase === 'confirmPeer'">
      <div class="sync-link__card">
        <span class="sync-link__name">{{ link.peerName }}</span>
        <span class="sync-link__fingerprint">{{ link.peerFingerprint }}</span>
      </div>
      <p class="sync-link__lead">{{ DEVICE_LINK_WORDS.compare }}</p>
      <Button
        class="sync-link__action"
        :disabled="isBusy"
        data-testid="approve-device"
        @click="emit('answer', true)"
      >
        {{ DEVICE_LINK_WORDS.approve }}
      </Button>
      <Button
        class="sync-link__action"
        variant="outline"
        :disabled="isBusy"
        data-testid="decline-device"
        @click="emit('answer', false)"
      >
        {{ DEVICE_LINK_WORDS.decline }}
      </Button>
    </template>
    <template v-if="link && phase === 'confirmAccount'">
      <p class="sync-link__question">
        {{ DEVICE_LINK_WORDS.joinQuestion(link.accountFingerprint) }}
      </p>
      <Button
        class="sync-link__action"
        :disabled="isBusy"
        data-testid="join-identity"
        @click="emit('answer', true)"
      >
        {{ DEVICE_LINK_WORDS.join }}
      </Button>
      <Button
        class="sync-link__action"
        variant="outline"
        :disabled="isBusy"
        data-testid="decline-identity"
        @click="emit('answer', false)"
      >
        {{ DEVICE_LINK_WORDS.decline }}
      </Button>
    </template>
    <p v-if="link && phase === 'linked'" class="sync-link__question" role="status">
      {{ DEVICE_LINK_WORDS.linked(link.peerName) }}
    </p>
    <Spinner v-if="isWaiting" />
    <p v-if="problem" class="sync-link__problem" role="alert">{{ problem }}</p>
    <Button
      v-if="problem && mode === 'scan'"
      class="sync-link__action"
      data-testid="scan-again"
      @click="emit('retry')"
    >
      {{ WORDS.tryAgain }}
    </Button>
    <Button
      class="sync-link__action"
      variant="outline"
      data-testid="close-link"
      @click="emit('close')"
    >
      {{ phase === 'linked' ? WORDS.done : WORDS.close }}
    </Button>
  </section>
</template>

<style scoped>
.sync-link {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.sync-link__lead {
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
}

.sync-link__question {
  margin: 0;
  font-size: 1.0625rem;
  font-weight: var(--numen-weight-semibold);
}

.sync-link__card {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.sync-link__name {
  font-weight: var(--numen-weight-semibold);
}

.sync-link__fingerprint {
  font-family: var(--numen-font-mono);
  font-size: 0.9375rem;
  word-break: break-word;
}

.sync-link__action {
  inline-size: 100%;
  min-block-size: 3rem;
}

.sync-link__problem {
  margin: 0;
  color: var(--numen-alarm);
}
</style>
