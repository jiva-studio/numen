<script setup lang="ts">
/**
 * The user's activity in this vault: the days they answered on, the coming
 * weeks, and the tally for each day.
 *
 * It is read at a glance and is placed above the main content.
 */
import Heatmap from './heatmap/Heatmap.vue'
import { formatDayName as heatmapDayName } from '../lib/heatmap/dates'
import type { Tally as HeatmapTally } from '../lib/heatmap/tally'
import type { Words as HeatmapWords } from '../lib/heatmap/words'

import { computed } from 'vue'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  days: ReadonlyMap<string, HeatmapTally>
  due: ReadonlyMap<string, number>
}>()

/** The grid labels for a day, in this window's wording. */
const words = computed<HeatmapWords>(() => ({
  names: heatmapDayName,
  reviewed: (count) => t('decks.dayAnswered', { count }),
  nothing: t('decks.dayNothing'),
  toCome: (count) => t('decks.dayToCome', { count }),
  again: t('grade.again'),
  hard: t('grade.hard'),
  good: t('grade.good'),
  easy: t('grade.easy'),
  recalled: (share) => t('decks.dayRecalled', { share }),
}))
</script>

<template>
  <section class="progress">
    <Heatmap :did="days" :due="due" :words="words" />
  </section>
</template>

<style scoped>
/* The grid keeps its own height, whatever the list below it does. */
.progress {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: var(--numen-inset);
}
</style>
