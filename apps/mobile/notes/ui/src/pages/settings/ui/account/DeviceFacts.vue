<script setup lang="ts">
/** What the sheet of a device tells of it: its whole fingerprint, in lines of four groups, and the day it was linked. */
import { breakFingerprint } from '../../lib/fingerprint'
import type { DeviceRow } from '../../model/useDevices'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ device: DeviceRow }>()
</script>

<template>
  <div class="device-facts">
    <span class="device-facts__fingerprint" data-testid="device-fingerprint">{{
      breakFingerprint(device.fingerprint)
    }}</span>
    <span data-testid="device-linked">{{ device.linked }}</span>
  </div>
</template>

<style scoped>
.device-facts {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  text-align: center;
}

.device-facts__fingerprint {
  font-family: var(--numen-font-mono);
  font-size: 1.0625rem;
  letter-spacing: var(--numen-tracking-code);
  white-space: pre;
}
</style>
