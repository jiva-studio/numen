<script setup lang="ts">
/**
 * The list of query problems shown below the query editor.
 */
import { getProblemText, t } from '../../lib/t'
import type { QueryProblem } from '../lib/queryLanguage'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  problems: readonly QueryProblem[]
  hiddenCount: number
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'pick', problem: QueryProblem): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onPick(problem: QueryProblem) {
  emit('pick', problem)
}
</script>

<template>
  <ul class="saved-search__query-problems" :aria-label="t('query.problems')">
    <li v-for="(problem, index) in problems" :key="index">
      <button type="button" class="saved-search__query-problem" @click="onPick(problem)">
        <span class="saved-search__query-place">{{ problem.line }}:{{ problem.column }}</span>
        <span class="saved-search__query-message">{{ getProblemText(problem) }}</span>
      </button>
    </li>
    <li v-if="hiddenCount > 0" class="saved-search__query-more">
      {{ t('query.moreProblems', { count: hiddenCount }) }}
    </li>
  </ul>
</template>
