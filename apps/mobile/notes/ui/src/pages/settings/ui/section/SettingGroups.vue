<script setup lang="ts">
/**
 * The settings a section lists, each drawn from the declaration in its plugin's manifest (see `settingRows.ts`): a
 * switch in its row, or a row whose sheet lists the options, where a tap writes the option.
 */
import { computed, ref } from 'vue'
import { ActionSheet, SettingsGroup, SwitchRow, ValueRow } from '@numen/mobile-ui'
import { formatValue, getSettingRows, readOption, readValue } from '../../lib/settingRows'
import type { DeclaringPlugin, SettingValue } from '@/entities/plugin-settings'
import type { SectionGroup } from '../../lib/settings'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  groups: readonly SectionGroup[]
  plugins: readonly DeclaringPlugin[]
  changed: Readonly<Record<string, SettingValue>>
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ write: [name: string, value: SettingValue] }>()

/* --------------------------------- State ---------------------------------- */
const drawn = computed(() =>
  props.groups.map((group) => ({ title: group.title ?? '', rows: getSettingRows(group.settings, props.plugins) })),
)
const rows = computed(() => drawn.value.flatMap((group) => group.rows))
const values = computed(() =>
  Object.fromEntries(rows.value.map((row) => [row.id, readValue(row, props.changed[row.id])])),
)
const open = ref('')
const sheetRow = computed(() => rows.value.find((one) => one.id === open.value) ?? null)
</script>

<template>
  <template v-for="(group, index) in drawn" :key="index">
    <SettingsGroup v-if="group.rows.length > 0" :title="group.title">
      <template v-for="row in group.rows" :key="row.id">
        <SwitchRow
          v-if="row.editor === 'switch'"
          :model-value="values[row.id] === true"
          :title="row.title"
          :detail="row.detail"
          @update:model-value="emit('write', row.id, $event)"
        />
        <ValueRow
          v-else
          :title="row.title"
          :detail="row.detail"
          :value="formatValue(row, values[row.id] ?? null)"
          :data-setting="row.id"
          @open="open = row.id"
        />
      </template>
    </SettingsGroup>
  </template>
  <ActionSheet
    v-if="sheetRow"
    open
    :title="sheetRow.title"
    :detail="sheetRow.detail"
    :items="sheetRow.options"
    :current="String(values[sheetRow.id])"
    :cancel-label="WORDS.cancel"
    @update:open="open = ''"
    @act="emit('write', sheetRow.id, readOption(sheetRow, $event))"
  />
</template>
