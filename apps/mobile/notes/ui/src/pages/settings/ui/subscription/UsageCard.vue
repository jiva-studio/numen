<script setup lang="ts">
/**
 * The used part of the allowance as a card that fills with a wave: the percent, and the day the allowance resets. While
 * the usage is not known the card stands empty in its final size.
 */
import { computed } from 'vue'
import { WaveFill } from '@numen/mobile-ui'
import { getResetDay, type Usage } from '@/entities/usage'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ usage: Usage | undefined }>()

/* --------------------------------- State ---------------------------------- */
const percent = computed(() => (props.usage ? `${props.usage.percent}%` : WORDS.emptyLine))
const lines = computed(() =>
  props.usage ? [WORDS.used, WORDS.resetsOn(getResetDay(props.usage))] : [WORDS.emptyLine],
)
</script>

<template>
  <section
    class="usage-card"
    :aria-hidden="!usage"
    :data-testid="usage ? 'usage' : 'usage-placeholder'"
  >
    <WaveFill v-if="usage" :percent="usage.percent" />
    <p class="usage-card__text">
      <span class="usage-card__percent">{{ percent }}</span>
      <span v-for="line in lines" :key="line">{{ line }}</span>
    </p>
  </section>
</template>

<style scoped>
.usage-card {
  position: relative;
  margin-block-end: 1.5rem;
  padding: 1.25rem;
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}

.usage-card__text {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem 1rem;
  align-items: baseline;
  justify-content: space-between;
  margin: 0;
}

.usage-card__percent {
  flex: 0 0 100%;
  font-size: var(--numen-phone-figure);
  font-weight: var(--numen-weight-semibold);
  font-variant-numeric: tabular-nums;
  letter-spacing: var(--numen-tracking-figure);
  line-height: var(--numen-line-height-none);
}
</style>
