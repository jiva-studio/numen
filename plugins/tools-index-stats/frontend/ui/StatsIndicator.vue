<script setup lang="ts">
/**
 * The title bar item that counts the vectors of the search index, and the popover with its details.
 */
import { computed } from 'vue'
import { Popover } from '@numen/ui'
import type { Stats } from '../types'
import type { Phase } from '../model/stats'
import { formatSummary, formatVectors, MARK } from '../lib/format'
import StatsPopover from './StatsPopover.vue'
import { WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  stats: Stats | null
  phase: Phase
  locale?: string | undefined
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'open'): void
  (event: 'close'): void
}>()

/* --------------------------------- State ---------------------------------- */
const figure = computed(() => {
  return props.stats ? formatVectors(props.stats, props.locale) : words.unavailable
})
const summary = computed(() => {
  if (props.stats) return formatSummary(props.stats, props.locale)
  return props.phase === 'loading' ? words.loadingHint : words.unavailableHint
})
</script>

<template>
  <Popover
    class="index-stats"
    trigger-class="index-stats__trigger"
    :title="words.title"
    :label="summary"
    :has-panel="stats !== null"
    @open="emit('open')"
    @close="emit('close')"
  >
    <template #trigger>
      <span class="index-stats__icon" aria-hidden="true">{{ MARK }}</span>
      <span class="index-stats__figure">{{ figure }}</span>
    </template>
    <template #default="{ close }">
      <StatsPopover v-if="stats" :index-stats="stats" :locale="locale" @close="close" />
    </template>
  </Popover>
</template>
