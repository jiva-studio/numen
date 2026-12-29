<script setup lang="ts">
/** The changes of one day under its name. */
import { computed } from 'vue'
import { getDateLocale } from '@numen/ui'
import type { HistoryDay } from '../lib/days'
import { formatDay } from '../lib/dayText'
import PhoneHistoryRow from './PhoneHistoryRow.vue'
import PhoneHistoryRun from './PhoneHistoryRun.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ day: HistoryDay; now: number; openRuns: ReadonlySet<string> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ toggle: [run: string]; open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const name = computed(() => formatDay(props.day.start, props.now, getDateLocale()))

/* -------------------------------- Handlers -------------------------------- */
function onToggle(key: string): void {
  emit('toggle', getRunKey(key))
}

function onOpen(path: string): void {
  emit('open', path)
}

/* -------------------------------- Helpers --------------------------------- */
function getRunKey(key: string): string {
  return `${props.day.start} ${key}`
}
</script>

<template>
  <section class="history-phone-day" :aria-label="name">
    <h2 class="history-phone-day__name">{{ name }}</h2>
    <template v-for="item in day.items" :key="item.key">
      <PhoneHistoryRun
        v-if="item.isSet"
        :item="item"
        :is-open="openRuns.has(getRunKey(item.key))"
        @toggle="onToggle(item.key)"
        @open="onOpen"
      />
      <PhoneHistoryRow
        v-for="file in item.isSet ? [] : item.files"
        :key="file.change.id"
        :file="file"
        @open="onOpen"
      />
    </template>
  </section>
</template>

<style scoped>
.history-phone-day {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 0.5rem;
  margin-block-end: 1.25rem;
}

.history-phone-day__name {
  margin: 0;
  padding: 0.625rem 0.875rem 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-regular);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
