<script setup lang="ts">
/**
 * The settings a section lists, each drawn from the declaration in its plugin's manifest (see `settingRows.ts`): a
 * switch in its row, a row that opens the page of its options, or a row whose sheet lists the options, where a tap
 * writes the option. A setting that names a preview draws it above its options; there a tap writes the option and the sheet stays open, so the preview shows it,
 * Done keeps it and Cancel writes back the value the sheet opened with.
 */
import { computed, ref, shallowRef, type Component } from 'vue'
import { ActionSheet, SettingsGroup, SwitchRow, ValueRow } from '@numen/mobile-ui'
import {
  formatValue,
  getSettingRows,
  readOption,
  readValue,
  type SettingRow,
} from '../../lib/settingRows'
import type { DeclaringPlugin, SettingValue } from '@/entities/plugin-settings'
import { t } from '@/shared/lib/t'
import type { SectionGroup } from '../../lib/settings'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  groups: readonly SectionGroup[]
  plugins: readonly DeclaringPlugin[]
  changed: Readonly<Record<string, SettingValue>>
  previews: Readonly<Partial<Record<string, Component>>>
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [setting: string]; write: [name: string, value: SettingValue] }>()

/* --------------------------------- State ---------------------------------- */
const drawn = computed(() =>
  props.groups.map((group) => ({
    title: group.title ? t(group.title) : '',
    note: group.note ? t(group.note) : '',
    rows: getSettingRows(group.settings, props.plugins),
  })),
)
const rows = computed(() => drawn.value.flatMap((group) => group.rows))
const values = computed(() =>
  Object.fromEntries(rows.value.map((row) => [row.id, readValue(row, props.changed[row.id])])),
)
const open = ref('')
const openedWith = shallowRef<SettingValue | null>(null)
const sheetRow = computed(() => rows.value.find((one) => one.id === open.value) ?? null)
const preview = computed(() => getPreview(sheetRow.value))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(row: SettingRow): void {
  if (row.editor === 'page') {
    emit('open', row.id)
    return
  }
  openedWith.value = values.value[row.id] ?? null
  open.value = row.id
}

function onCancel(row: SettingRow): void {
  if (preview.value !== null && openedWith.value !== null) emit('write', row.id, openedWith.value)
}

/* -------------------------------- Helpers --------------------------------- */
function getPreview(row: SettingRow | null): Component | null {
  const name = row?.listed.preview
  return name === undefined ? null : (props.previews[name] ?? null)
}
</script>

<template>
  <template v-for="(group, index) in drawn" :key="index">
    <SettingsGroup v-if="group.rows.length > 0" :title="group.title" :note="group.note">
      <template v-for="row in group.rows" :key="row.id">
        <SwitchRow
          v-if="row.editor === 'switch'"
          :model-value="values[row.id] === true"
          :title="row.title"
          @update:model-value="emit('write', row.id, $event)"
        />
        <ValueRow
          v-else
          :title="row.title"
          :value="formatValue(row, values[row.id] ?? null)"
          :data-setting="row.id"
          @open="onOpen(row)"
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
    :cancel-label="t('common.cancel')"
    :done-label="preview ? t('common.done') : ''"
    @update:open="open = ''"
    @act="emit('write', sheetRow.id, readOption(sheetRow, $event))"
    @cancel="onCancel(sheetRow)"
  >
    <component :is="preview" v-if="preview" :setting="sheetRow.id" :values="values" />
  </ActionSheet>
</template>
