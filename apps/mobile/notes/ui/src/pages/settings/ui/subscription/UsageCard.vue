<script setup lang="ts">
/**
 * The used part of the allowance as a card that fills with a wave: the percent, and the day the allowance resets. While
 * the usage is not known the card has its final size and a skeleton in place of each text; when it arrives the text fades
 * in and the wave rises to the percent.
 */
import { WaveFill } from '@numen/mobile-ui'
import { Skeleton } from '@numen/ui'
import { getResetDay, type Usage } from '@/entities/usage'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ usage: Usage | undefined }>()

/* --------------------------------- State ---------------------------------- */
const isAwaited = props.usage === undefined
</script>

<template>
  <section
    class="usage-card"
    :aria-hidden="!usage"
    :data-testid="usage ? 'usage' : 'usage-placeholder'"
  >
    <template v-if="usage">
      <WaveFill :percent="usage.percent" :is-rising="isAwaited" />
      <p class="usage-card__text" :class="{ 'usage-card__text--arrived': isAwaited }">
        <span class="usage-card__percent">{{ `${usage.percent}%` }}</span>
        <span>{{ t('settings.subscription.used') }}</span>
        <span>{{ t('settings.subscription.resetsOn', { day: getResetDay(usage) }) }}</span>
      </p>
    </template>
    <p v-else class="usage-card__text">
      <span class="usage-card__percent">
        <Skeleton wide="2em" high="0.75em" />
        &nbsp;
      </span>
      <span>
        <Skeleton wide="2.5rem" high="0.75em" is-pill />
        &nbsp;
      </span>
      <Skeleton wide="9rem" high="0.75em" is-pill />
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

.usage-card__text--arrived {
  animation: usage-card-arrive var(--numen-motion-page) ease-out;
}

@keyframes usage-card-arrive {
  from {
    opacity: 0;
  }
}
</style>
