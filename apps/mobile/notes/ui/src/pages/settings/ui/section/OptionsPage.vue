<script setup lang="ts">
/** The options of one setting, under a field that finds one; a tap writes the option. */
import { SearchableChoices } from '@numen/mobile-ui'
import type { SettingValue } from '@/entities/plugin-settings'
import { t } from '@/shared/lib/t'
import { readOption, type SettingRow } from '../../lib/settingRows'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ row: SettingRow; value: SettingValue }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ write: [name: string, value: SettingValue] }>()

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  emit('write', props.row.id, readOption(props.row, id))
}
</script>

<template>
  <SearchableChoices
    :model-value="String(value)"
    :label="t('settings.dictation.findLanguage')"
    :items="row.options"
    @update:model-value="onChoose"
  />
</template>
