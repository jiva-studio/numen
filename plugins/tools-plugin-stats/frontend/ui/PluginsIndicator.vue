<script setup lang="ts">
/**
 * The title bar item that counts the plugins that run, and the popover that lists them. `now` is the
 * time on the clock of the core, in milliseconds since the Unix epoch.
 */
import { computed } from 'vue'
import { Popover } from '@numen/ui'
import type { PluginProcess } from '../types'
import type { Phase } from '../model/plugins'
import { formatCount, formatSummary, MARK, NO_VALUE } from '../lib/format'
import PluginsPopover from './PluginsPopover.vue'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  processes: readonly PluginProcess[]
  phase: Phase
  now: number
  locale?: string | undefined
}>()

/* --------------------------------- State ---------------------------------- */
const isReady = computed(() => props.phase === 'ready')
const figure = computed(() =>
  isReady.value ? formatCount(props.processes.length, props.locale) : NO_VALUE,
)
const summary = computed(() => {
  if (isReady.value) return formatSummary(props.processes.length, props.locale)
  return props.phase === 'loading' ? t('plugins.loading') : t('plugins.unavailable')
})
</script>

<template>
  <Popover
    class="plugin-stats"
    trigger-class="plugin-stats__trigger"
    :title="t('plugins.title')"
    :label="summary"
    :has-panel="isReady"
  >
    <template #trigger>
      <span class="plugin-stats__icon" aria-hidden="true">{{ MARK }}</span>
      <span class="plugin-stats__figure">{{ figure }}</span>
    </template>
    <template #default="{ close }">
      <PluginsPopover v-if="isReady" :processes="processes" :now="now" @close="close" />
    </template>
  </Popover>
</template>
