<script setup lang="ts">
/**
 * One row in the Logs viewer: collapsed summary showing timestamp, severity badge and message;
 * clicking expands the row to display source, formatted SQL and JSON properties.
 */
import { computed } from 'vue'
import { formatEntryProperties } from '../lib/format'
import type { LogRow } from '../types'
import { t } from '../lib/t'
import LogEntryDetails from './LogEntryDetails.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: LogRow
  isExpanded: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  toggle: [id: number]
}>()

/* --------------------------------- State ---------------------------------- */
const formattedProperties = computed(() =>
  props.isExpanded
    ? formatEntryProperties({
        source: JSON.stringify(props.row.entry.source),
        ...props.row.entry.properties,
      })
    : [],
)

/* -------------------------------- Handlers -------------------------------- */
function onToggle() {
  emit('toggle', props.row.id)
}
</script>

<template>
  <li class="log-row" :class="`log-row--${row.entry.level}`">
    <button type="button" class="log-row__summary" :aria-expanded="isExpanded" @click="onToggle">
      <span class="log-row__time">{{ row.timeText }}</span>
      <span class="log-row__message">{{ row.entry.message }}</span>
      <span
        class="log-row__dot"
        :class="`log-row__dot--${row.entry.level}`"
        :aria-label="t(`entry.level.${row.entry.level}`)"
      />
    </button>

    <div v-if="isExpanded" class="log-row__details">
      <p v-if="formattedProperties.length === 0" class="log-row__empty-props">
        {{ t('entry.noProperties') }}
      </p>
      <LogEntryDetails v-else :properties="formattedProperties" />
    </div>
  </li>
</template>
