<script setup lang="ts">
/**
 * Body of the saved search run status tooltip: facts, errors, and warnings.
 */
import { t } from '../../lib/t'
import { formatRelativeTime } from '../lib/time'
import type { StatusFact, StatusView } from '../lib/view'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  status: StatusView
  openedAt: number
}>()

/* --------------------------------- Helpers -------------------------------- */
function getValue(fact: StatusFact): string {
  if (fact.at === '') return fact.value
  return formatRelativeTime(fact.at, props.openedAt, props.status.locale)
}
</script>

<template>
  <p class="saved-search__tooltip-title">
    {{ status.label }}
  </p>
  <dl v-if="status.facts.length > 0" class="saved-search__tooltip-facts">
    <template v-for="fact in status.facts" :key="fact.label">
      <dt class="saved-search__tooltip-label">{{ fact.label }}</dt>
      <dd class="saved-search__tooltip-value">
        {{ getValue(fact) }}
      </dd>
    </template>
  </dl>
  <section
    v-if="status.errors.length > 0"
    class="saved-search__tooltip-section saved-search__tooltip-section--error"
  >
    <h3 class="saved-search__tooltip-heading">{{ t('status.error') }}</h3>
    <ul v-if="status.errors.length > 1" class="saved-search__tooltip-list">
      <li v-for="error in status.errors" :key="error">{{ error }}</li>
    </ul>
    <p v-else class="saved-search__tooltip-message">{{ status.errors[0] }}</p>
  </section>
  <section
    v-if="status.warnings.length > 0"
    class="saved-search__tooltip-section saved-search__tooltip-section--warning"
  >
    <h3 class="saved-search__tooltip-heading">
      {{ status.warnings.length > 1 ? t('status.warnings') : t('status.warning') }}
    </h3>
    <ul v-if="status.warnings.length > 1" class="saved-search__tooltip-list">
      <li v-for="warning in status.warnings" :key="warning">{{ warning }}</li>
    </ul>
    <p v-else class="saved-search__tooltip-message">{{ status.warnings[0] }}</p>
  </section>
</template>
