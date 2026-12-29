<script setup lang="ts">
/**
 * The History tab of the phone: the changes of the vault by day. Older changes load as the end of the
 * list comes near, also while the list does not fill the page.
 */
import { onMounted, useTemplateRef, watch } from 'vue'
import type { HistoryTimeline } from '../model/timeline'
import { t } from '../lib/t'
import PhoneHistoryDay from './PhoneHistoryDay.vue'
import PhoneHistoryStatus from './PhoneHistoryStatus.vue'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: HistoryTimeline }>()

/* --------------------------------- State ---------------------------------- */
const scroller = useTemplateRef<HTMLElement>('scroller')

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  if (scroller.value) scroller.value.scrollTop = props.state.place.scrollTop.value
  loadNearEnd()
})
watch(
  () => [props.state.days.value, props.state.status.value, props.state.place.openRuns.value],
  () => loadNearEnd(),
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onScroll(): void {
  if (!scroller.value) return
  props.state.place.scrollTop.value = scroller.value.scrollTop
  loadNearEnd()
}

function onToggle(run: string): void {
  props.state.place.toggleRun(run)
}

function onOpen(path: string): void {
  props.state.openFile(path)
}

function onRetry(): void {
  props.state.retry()
}

/* -------------------------------- Helpers --------------------------------- */
function loadNearEnd(): void {
  const element = scroller.value
  if (!element) return
  const left = element.scrollHeight - element.scrollTop - element.clientHeight
  if (left <= element.clientHeight / 2) props.state.loadOlder()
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
  touch-action: pan-y;
  padding: 2.5rem 1.25rem calc(var(--numen-float-above) + 2rem);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
}

.history-phone__title {
  margin: 0 0 1rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}
</style>
