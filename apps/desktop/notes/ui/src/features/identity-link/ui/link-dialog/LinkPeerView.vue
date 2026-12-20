<script setup lang="ts">
/** The new device the host is asked about, in the place of the QR code: its name and its fingerprint in two rows of groups. */
import { computed } from 'vue'
import { MonitorSmartphone } from '@lucide/vue'
import { splitInRows } from '../../lib/fingerprintRows'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  name: string
  fingerprint: string
}>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => splitInRows(props.fingerprint))
</script>

<template>
  <div class="link-peer">
    <MonitorSmartphone class="link-peer__icon" :size="28" aria-hidden="true" />
    <p class="link-peer__name">{{ name }}</p>
    <p
      class="link-peer__fingerprint"
      role="group"
      :aria-label="`${words.linkDeviceFingerprint} ${fingerprint}`"
    >
      <span v-for="row in rows" :key="row" class="link-peer__row" aria-hidden="true">
        {{ row }}
      </span>
    </p>
  </div>
</template>

<style scoped>
.link-peer {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--numen-inset);
  text-align: center;
}

.link-peer__icon {
  margin-block-end: var(--numen-inset);
  color: var(--numen-hushed);
}

.link-peer__name {
  margin: 0;
  color: var(--numen-ink);
  font-size: var(--numen-text-3);
  font-weight: var(--numen-weight-semibold);
}

.link-peer__fingerprint {
  display: flex;
  flex-direction: column;
  margin: 0;
  color: var(--numen-ink);
  font-family: var(--numen-font-mono);
  font-variant-ligatures: none;
  user-select: text;
}

.link-peer__row {
  white-space: pre;
}
</style>
