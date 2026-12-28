<script setup lang="ts">
/**
 * The plugins that run, one line each: whether it is in use, its name, a severity icon of an
 * unhealthy plugin, and when the core stops an idle one. How long it has run is in the tooltip of
 * the line. Clicking a line shows its health item, who started the plugin and who holds it now.
 */
import { computed, ref } from 'vue'
import { Tooltip, useTooltip } from '@numen/ui'
import type { PluginProcess } from '../types'
import { getRows } from '../lib/rows'
import { t } from '../lib/t'
import PluginProcessRow from './PluginProcessRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  processes: readonly PluginProcess[]
  now: number
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'close'): void
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const rows = computed(() => getRows(props.processes, props.now))
const expandedIds = ref<ReadonlySet<string>>(new Set())
let isEnteringCountdown = false

/* -------------------------------- Handlers -------------------------------- */
function onClose() {
  emit('close')
}

function onToggleHolders(id: string) {
  const next = new Set(expandedIds.value)
  if (!next.delete(id)) next.add(id)
  expandedIds.value = next
}

function onEnterRow(payload: { event: Event; id: string }) {
  if (isEnteringCountdown) return
  tip.open(payload.event, () => getRowTitle(payload.id))
}

function onEnterCountdown(payload: { event: Event; id: string }) {
  isEnteringCountdown = true
  queueMicrotask(() => {
    isEnteringCountdown = false
  })
  tip.open(payload.event, () => getCountdownHint(payload.id))
}

function onLeaveRow() {
  tip.close()
}

/* -------------------------------- Helpers --------------------------------- */
function getRowTitle(id: string): string {
  return rows.value.find((one) => one.id === id)?.title ?? ''
}

function getCountdownHint(id: string): string {
  return rows.value.find((one) => one.id === id)?.countdownHint ?? ''
}
</script>

<template>
  <div class="plugin-popover">
    <div class="plugin-popover__header">
      <span class="plugin-popover__title">{{ t('plugins.title') }}</span>
      <button
        type="button"
        class="plugin-popover__close-btn"
        :aria-label="t('plugins.close')"
        @mouseenter="tip.open($event, t('plugins.close'))"
        @mouseleave="tip.close"
        @focus="tip.open($event, t('plugins.close'))"
        @blur="tip.close"
        @click="onClose"
      >
        ✕
      </button>
    </div>

    <p v-if="rows.length === 0" class="plugin-popover__empty">{{ t('plugins.none') }}</p>
    <ul v-else class="plugin-popover__body">
      <PluginProcessRow
        v-for="row in rows"
        :key="row.id"
        :row="row"
        :is-expanded="expandedIds.has(row.id)"
        @toggle="onToggleHolders"
        @enter-row="onEnterRow"
        @enter-countdown="onEnterCountdown"
        @leave="onLeaveRow"
      />
    </ul>
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </div>
</template>
