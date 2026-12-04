<script setup lang="ts">
import type { ProcessHost } from '@numen/plugin-loader'
import { useProcessDetails } from '../../model/useProcessDetails'
import { WORDS as words } from '../../words'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  pluginId: string
  processes: ProcessHost
}>()

/* --------------------------------- State ---------------------------------- */
const { status, details } = useProcessDetails(
  () => props.pluginId,
  () => props.processes,
)
</script>

<template>
  <SettingRow
    v-if="details.length || status"
    at="process-details"
    :name="words.processDetails"
    detail=""
  >
    <ul v-if="details.length">
      <li v-for="entry in details" :key="entry.key">{{ entry.label }} · {{ entry.value }}</li>
    </ul>
    <span v-else>{{ status }}</span>
  </SettingRow>
</template>
