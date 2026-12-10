<script setup lang="ts">
/**
 * The summary of one day of the grid. The day is passed in, and positioning it
 * is the tooltip's responsibility.
 *
 * `data-day-detail` names each part of the summary: `root` is the whole
 * summary, and `day`, `count`, `ratings`, `label`, `rating-count` and
 * `recall-rate` are its lines.
 */
import { computed } from 'vue'

import { FourAnswers } from './four-answers'
import type { Day } from '../../../lib/heatmap/heatmap'
import type { Words } from '../../../lib/heatmap/words'

const props = defineProps<{
  day: Day
  words: Words
}>()

/**
 * The share of the reviewed cards that were recalled, where any card was presented.
 * A day with only new cards has no share and shows an empty string.
 */
const recallRate = computed(() => {
  if (props.day.tested <= 0) return ''
  return `${Math.round((props.day.recalled / props.day.tested) * 100)}%`
})
</script>

<template>
  <div class="day-summary" data-day-detail="root">
    <p class="day-summary__day" data-day-detail="day">{{ words.names(day.day) }}</p>

    <p v-if="day.isAhead" class="day-summary__count" data-day-detail="count">
      {{ day.did > 0 ? `${day.did} ${words.toCome}` : words.nothing }}
    </p>
    <template v-else>
      <p class="day-summary__count" data-day-detail="count">
        {{ day.did > 0 ? `${day.did} ${words.reviewed}` : words.nothing }}
      </p>
      <FourAnswers :day="day" :words="words" />
      <p v-if="recallRate" class="day-summary__recall-rate" data-day-detail="recall-rate">
        {{ recallRate }} {{ words.recalled }}
      </p>
    </template>
  </div>
</template>

<style scoped>
.day-summary {
  --day-summary-min-inline-size: 8rem;
  min-inline-size: var(--day-summary-min-inline-size);
}

.day-summary__day {
  margin: 0;
  font-weight: var(--numen-weight-semibold);
}

.day-summary__count {
  margin: 0;
  color: var(--numen-hushed);
}

.day-summary__recall-rate {
  margin: var(--numen-inset) 0 0;
  color: var(--numen-hushed);
}
</style>
