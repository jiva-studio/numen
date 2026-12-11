<script setup lang="ts">
/**
 * Declarative settings fields for a plugin as rows: switches, number inputs, sliders,
 * selects, paths and text fields. A list is no row: PluginLists draws it as a card of its own. A
 * setting whose condition fails is not shown, and keeps its value. Without a group the fields are
 * the settings that name none; with one, the settings of that group.
 */
import { NumberField, Select, Slider, Switch } from '@numen/ui'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import type { SettingRowValueLayout } from '@/shared/ui/setting-row/SettingRow.types'
import { PathField } from '../path-field'
import type { InstallationSettings, MarkedSetting, PluginFieldsHost } from '../../types'
import { SETTING_TYPE, type PluginInfo, type PluginSettingInfo } from '@/entities/settings'
import {
  useEnumFields,
  usePluginFields,
  usePluginPaths,
  useSettingDefaults,
} from '../../model/usePluginFields'
import { getSectionSettings, getSettingSections } from '../../lib/settingSections'
import { isRowSetting } from '../../lib/pluginSettings'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  settings: InstallationSettings
  host: PluginFieldsHost
  plugin: PluginInfo
  marked?: readonly string[]
  focused?: MarkedSetting | null
  group?: string
}>()

/* --------------------------------- State ---------------------------------- */
const fieldDeps = {
  getSettings: () => props.settings,
  getHost: () => props.host,
  getPlugin: () => props.plugin,
}
const fields = usePluginFields(fieldDeps)
const {
  getBooleanSetting,
  getNumberSetting,
  getStringSetting,
  setSetting: onSettingChange,
} = fields
const { getDraft, setDraft, writeDraft } = fields
const { getEnumOptions, getEnumChoices, getEnumValue, getShownSettings } = useEnumFields(fieldDeps)
const {
  problems: pathProblems,
  hasManyPaths,
  choosePath: onPathChoose,
  clearPath: onPathClear,
} = usePluginPaths(fieldDeps, fields)
const { isChanged, resetSetting: onReset } = useSettingDefaults(fieldDeps)

/* -------------------------------- Helpers --------------------------------- */
function getDrawnSettings() {
  const sections = getSettingSections(getShownSettings(), props.plugin.settingGroups)
  return getSectionSettings(sections, props.group).filter(isRowSetting)
}

function getValueLayout(setting: PluginSettingInfo): SettingRowValueLayout {
  if (setting.type === SETTING_TYPE.file) return hasManyPaths(setting) ? 'contents' : 'auto'
  if (setting.type === SETTING_TYPE.boolean || setting.type === SETTING_TYPE.range) return 'auto'
  return 'fill'
}
</script>

<template>
  <template v-for="setting in getDrawnSettings()" :key="setting.key">
    <SettingRow
      v-slot="{ labelledBy, describedBy }"
      :at="`${props.plugin.id}-${setting.key}`"
      :name="setting.title"
      :detail="setting.description"
      :details="setting.details"
      :is-marked="props.marked?.includes(setting.key) ?? false"
      :focus="props.focused?.setting === setting.key ? props.focused : null"
      :is-changed="isChanged(setting)"
      :value-layout="getValueLayout(setting)"
      @reset="onReset(setting)"
    >
      <Switch
        v-if="setting.type === SETTING_TYPE.boolean"
        :model-value="getBooleanSetting(setting.key, setting.default)"
        :aria-labelledby="labelledBy"
        :aria-describedby="describedBy"
        @update:model-value="(isEnabled) => onSettingChange(setting.key, isEnabled)"
      />

      <NumberField
        v-else-if="setting.type === SETTING_TYPE.number"
        :model-value="getNumberSetting(setting.key, setting.default)"
        :min="setting.min ?? -999999"
        :max="setting.max ?? 999999"
        :step="setting.step ?? 1"
        :aria-labelledby="labelledBy"
        :aria-describedby="describedBy"
        class="settings__number"
        @commit="(val) => val !== null && onSettingChange(setting.key, val)"
      />

      <div v-else-if="setting.type === SETTING_TYPE.range" class="settings__slider-container">
        <Slider
          :model-value="getNumberSetting(setting.key, setting.default)"
          :min="setting.min ?? 0"
          :max="setting.max ?? 100"
          :step="setting.step ?? 1"
          :aria-labelledby="labelledBy"
          :aria-describedby="describedBy"
          class="settings__slider"
          @update:model-value="(val) => onSettingChange(setting.key, val)"
          @commit="(val) => onSettingChange(setting.key, val)"
        />
        <span class="settings__slider-value">
          {{ getNumberSetting(setting.key, setting.default) }}
        </span>
      </div>

      <span
        v-else-if="setting.type === SETTING_TYPE.enum"
        class="settings__enum"
        :data-testid="`setting-${setting.key}`"
      >
        <span
          v-if="getEnumOptions(setting).length === 1"
          class="settings__fixed"
          :aria-labelledby="labelledBy"
          :aria-describedby="describedBy"
        >
          {{ getEnumOptions(setting)[0]?.title || getEnumValue(setting) }}
        </span>
        <Select
          v-else
          :model-value="getEnumValue(setting)"
          :choices="getEnumChoices(setting)"
          :name="setting.title"
          :search-name="setting.title"
          :aria-labelledby="labelledBy"
          :empty-text="words.selectEmpty"
          :aria-describedby="describedBy"
          class="settings__choice"
          @update:model-value="(val) => onSettingChange(setting.key, val)"
        />
      </span>

      <PathField
        v-else-if="setting.type === SETTING_TYPE.file"
        :path="getStringSetting(setting.key, setting.default)"
        :problem="pathProblems[setting.key] ?? ''"
        :labelled-by="labelledBy"
        :described-by="describedBy"
        :is-multi="hasManyPaths(setting)"
        :words="words"
        @choose="onPathChoose(setting)"
        @clear="(targetPath) => onPathClear(setting, targetPath)"
      />

      <Select
        v-else-if="setting.type === SETTING_TYPE.string && getEnumOptions(setting).length > 0"
        :model-value="getEnumValue(setting) || getStringSetting(setting.key, setting.default)"
        :choices="getEnumChoices(setting)"
        :name="setting.title"
        :aria-labelledby="labelledBy"
        :empty-text="words.selectEmpty"
        :custom-note="words.selectCustom"
        :aria-describedby="describedBy"
        is-searchable
        can-enter-custom
        :search-name="setting.title"
        class="settings__choice"
        @update:model-value="(val) => onSettingChange(setting.key, val)"
      />

      <input
        v-else
        type="text"
        :value="getDraft(setting.key) ?? getStringSetting(setting.key, setting.default)"
        :aria-labelledby="labelledBy"
        :aria-describedby="describedBy"
        class="settings__text-input"
        @input="(e) => setDraft(setting.key, (e.target as HTMLInputElement).value)"
        @change="(e) => writeDraft(setting.key, (e.target as HTMLInputElement).value)"
      />
    </SettingRow>
  </template>
</template>

<style scoped>
.settings__number {
  inline-size: 100%;
  text-align: end;
}

.settings__slider-container {
  --gap: 0.75rem;
  display: flex;
  align-items: center;
  gap: var(--gap);
  inline-size: var(--settings-choice);
}

.settings__slider-container .settings__slider {
  flex: 1 1 auto;
  inline-size: auto;
}

.settings__slider-value {
  --min-width: 2.5rem;
  font-size: var(--numen-text-2);
  color: var(--numen-ink);
  font-variant-numeric: tabular-nums;
  min-inline-size: var(--min-width);
  text-align: end;
}

.settings__choice {
  inline-size: 100%;
}

.settings__enum {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  inline-size: 100%;
}

.settings__fixed {
  color: var(--numen-ink);
  font-size: var(--numen-text-2);
}

.settings__text-input {
  --pad: 0.25rem 0.625rem;
  box-sizing: border-box;
  inline-size: 100%;
  block-size: var(--numen-action-size);
  padding: var(--pad);
  background-color: var(--numen-field-bg);
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  color: var(--numen-ink);
  font-family: inherit;
  font-size: var(--numen-text-2);
  text-align: start;
}

.settings__text-input:focus {
  outline: var(--numen-stroke) solid var(--numen-accent);
}
</style>
