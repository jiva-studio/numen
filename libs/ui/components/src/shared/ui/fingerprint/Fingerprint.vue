<script setup lang="ts">
/**
 * A fingerprint in monospace. In a narrow place the middle is cut with an ellipsis and the last two
 * groups stay, so two fingerprints stay distinguishable; where there is room it reads in full.
 * The whole value is the label for a screen reader and what a selection copies. A short fingerprint shows only the
 * first and the last group with an ellipsis between them, and the whole value in a tooltip on hover.
 */
import { computed } from 'vue'
import { Tooltip, useTooltip } from '../tooltip'
import { getShortFingerprint, splitFingerprint } from './split'

const props = defineProps<{ value: string; isShort?: boolean }>()

const parts = computed(() => splitFingerprint(props.value))
const tip = useTooltip()
</script>

<template>
  <span
    v-if="isShort"
    class="fingerprint"
    role="group"
    :aria-label="value"
    @mouseenter="tip.open"
    @mouseleave="tip.close"
  >
    <span aria-hidden="true">{{ getShortFingerprint(value) }}</span>
    <Teleport to="body">
      <Tooltip
        v-if="tip.at.value"
        :id="tip.id"
        :at="tip.at.value"
        side="below"
        class="fingerprint__tip"
      >
        {{ value }}
      </Tooltip>
    </Teleport>
  </span>
  <span v-else class="fingerprint" role="group" :aria-label="value">
    <span class="fingerprint__head" aria-hidden="true">{{ parts.head }}</span>
    <span class="fingerprint__tail" aria-hidden="true">{{ parts.tail }}</span>
  </span>
</template>

<style scoped>
.fingerprint {
  display: flex;
  min-inline-size: 0;
  font-family: var(--numen-font-mono);
  font-size: var(--numen-font-size);
  /* Scales the mono face to the x-height of the interface face beside it. */
  font-size-adjust: 0.5;
  font-variant-ligatures: none;
  letter-spacing: 0;
  user-select: text;
}

.fingerprint__head {
  flex: 0 1 auto;
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fingerprint__tip {
  font-family: var(--numen-font-mono);
}

/* The space between the head and the tail belongs to the tail, so a copied value keeps it. */
.fingerprint__tail {
  flex: none;
  white-space: pre;
}
</style>
