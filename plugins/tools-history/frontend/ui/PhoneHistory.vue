<script setup lang="ts">
/**
 * The History tab of the phone: the changes of the vault by day. Older changes load as the end of the
 * list comes near, also while the list does not fill the page.
 */
import { useTemplateRef } from 'vue'
import type { HistoryTimeline } from '../model/timeline'
import { useHistoryScroll } from '../model/useHistoryScroll'
import { useKeptPlace } from '../model/useKeptPlace'
import { t } from '../lib/t'
import PhoneHistoryDay from './PhoneHistoryDay.vue'
import PhoneHistoryStatus from './PhoneHistoryStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: HistoryTimeline }>()

/* --------------------------------- State ---------------------------------- */
const scroller = useTemplateRef<HTMLElement>('scroller')

const { onScroll } = useHistoryScroll(scroller, () => props.state)
useKeptPlace(scroller, () => props.state.days.value)

/* -------------------------------- Handlers -------------------------------- */
function onToggle(run: string): void {
  props.state.place.toggleRun(run)
}

function onOpen(path: string): void {
  props.state.openFile(path)
}

function onRetry(): void {
  props.state.retry()
}
</script>

<template>
  <div ref="scroller" class="history-phone" data-testid="history-page" @scroll.passive="onScroll">
    <h1 class="history-phone__title">{{ t('phone.title') }}</h1>
    <PhoneHistoryDay
      v-for="day in state.days.value"
      :key="day.start"
      :day="day"
      :open-runs="state.place.openRuns.value"
      @toggle="onToggle"
      @open="onOpen"
    />
    <PhoneHistoryStatus
      :status="state.status.value"
      :failure="state.failure.value"
      @retry="onRetry"
    />
  </div>
</template>

<style scoped>
.history-phone {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  overflow-anchor: none;
  touch-action: pan-y;
  padding: 2.5rem 0.5rem calc(var(--numen-float-above) + 2rem);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
}

.history-phone__title {
  margin: 0 0 1.25rem;
  padding-inline: var(--numen-sheet-row-pad);
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}
</style>
