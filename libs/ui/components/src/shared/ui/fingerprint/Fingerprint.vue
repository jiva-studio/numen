<script setup lang="ts">
/**
 * A fingerprint in monospace. In a narrow place the middle is cut with an ellipsis and the last two
 * groups stay, so two fingerprints stay distinguishable; where there is room it reads in full.
 * The whole value is the label for a screen reader and what a selection copies. A short fingerprint shows only the
 * first and the last group with an ellipsis between them, and the whole value in a tooltip on hover or focus; the groups it
 * leaves out stay in it as hidden text, so a copy still gets the whole value.
 */
import { computed } from 'vue'
import { Tooltip, useTooltip } from '../tooltip'
import { splitFingerprint, splitShortFingerprint } from './split'

const props = defineProps<{ value: string; isShort?: boolean }>()

const parts = computed(() => splitFingerprint(props.value))
const short = computed(() => splitShortFingerprint(props.value))
const tip = useTooltip()
</script>

<template>
  <span
    v-if="isShort"
    class="fingerprint"
    role="group"
    tabindex="0"
    :aria-label="value"
    :aria-describedby="tip.describedBy.value"
    @mouseenter="tip.open"
    @mouseleave="tip.close"
    @focus="tip.open"
    @blur="tip.close"
  >
    <span aria-hidden="true">
      <span class="fingerprint__keep">{{ short.first }}{{ short.last ? ' ' : '' }}</span>
      <template v-if="short.last">
        <span class="fingerprint__gap" />
        <span class="sr-only">{{ short.middle }}</span>
        <span class="fingerprint__keep">{{ ' ' + short.last }}</span>
      </template>
    </span>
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
  letter-spacing: normal;
  user-select: text;
}

.fingerprint:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
  border-radius: var(--numen-radius-tight);
}

.fingerprint__head {
  flex: 0 1 auto;
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fingerprint__keep {
  white-space: pre;
}

.fingerprint__gap {
  user-select: none;
}

.fingerprint__gap::before {
  content: '…';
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
