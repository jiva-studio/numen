<script setup lang="ts">
/**
 * The specific control for one preset setting row.
 */
import { computed } from 'vue'
import { NumberField, SegmentedControl, Select, Slider, Switch } from '@numen/ui'
import { WeekdayChips, WEEK, type Day } from '../weekday-chips'
import {
  BUDGET_UNITS,
  LOADS,
  RULES,
  WHOLE_LOAD,
  getLoadOn,
  setLoadOn,
  type BudgetUnit,
} from '../../../lib/presets'
import { getFieldCount, getFieldLimits, getFieldValue } from '../../lib/fields'
import type { Field } from '../../lib/field'
import { t } from '../../../lib/t'
import { formatHundredths } from '../../lib/formatPreset'
import type { PresetTabState } from '../../model/types'
import type { SettingValue } from '../../lib/settings'

// --- Props & Emits ---
const props = defineProps<{
  field: Field
  state: PresetTabState
}>()

// --- State ---
const { bounds, settings } = props.state

const budgetUnits = computed(() =>
  BUDGET_UNITS.map((one) => ({ id: one, text: t(`preset.budgetUnits.${one}`) })),
)
const rules = computed(() => RULES.map((one) => ({ id: one, text: t(`preset.rules.${one}`) })))

const week = computed<readonly Day[]>(() =>
  WEEK.map((one) => ({ ...one, level: getLoadOn(settings.value.load, one.id) / WHOLE_LOAD })),
)

const levels = LOADS.map((one) => one / WHOLE_LOAD)

const fieldBounds = computed(() => getFieldLimits(props.field, bounds.value))
const fieldCount = computed(() => getFieldCount(props.field, settings.value))

function onSelectLoad(day: string, level: number) {
  onChooseSetting('load', setLoadOn(settings.value.load, day, Math.round(level * WHOLE_LOAD)))
}

function onSelectRule(rule: string) {
  if (rule === 'interval' || rule === 'retention') onChooseSetting('learned', rule)
}

function onFieldType(field: Field, value: number | null) {
  if (value === null) return
  props.state.actions.updateSetting(field, getFieldValue(field, value))
}

function onFieldCommit() {
  props.state.actions.flushPending()
}

function onChooseSetting(field: Field, value: SettingValue) {
  props.state.actions.updateSetting(field, value)
  props.state.actions.flushPending()
}

function onUpdateSlider(field: Field, share: number) {
  props.state.actions.updateSetting(field, share)
}

function onToggleEvenLoad(on: boolean) {
  onChooseSetting('hasEvenLoad', on)
}

function onChooseUnit(field: Field, unit: string) {
  onChooseSetting(field, unit as BudgetUnit)
}

function onDateChange(event: Event) {
  onChooseSetting('byDate', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <span class="preset-settings__value">
    <input
      v-if="field === 'byDate'"
      type="date"
      class="preset-settings__day"
      data-preset="day"
      :value="settings.byDate"
      :aria-labelledby="`preset-${field}`"
      @change="onDateChange"
    />
    <Select
      v-else-if="field === 'learned'"
      :model-value="settings.learned"
      :choices="rules"
      :name="t('preset.fields.learned.name')"
      :search-name="t('preset.fields.learned.name')"
      :empty-text="t('preset.noChoices')"
      :aria-labelledby="`preset-${field}`"
      class="preset-settings__choice"
      data-preset="choice"
      @update:model-value="onSelectRule"
    />
    <SegmentedControl
      v-else-if="field === 'counts'"
      :model-value="settings.counts"
      :choices="budgetUnits"
      :aria-labelledby="`preset-${field}`"
      @update:model-value="(one: string) => onChooseUnit(field, one)"
    />
    <template v-else-if="field === 'backlog'">
      <Slider
        :model-value="settings.backlog"
        v-bind="fieldBounds"
        :step="1"
        :aria-labelledby="`preset-${field}`"
        class="preset-settings__slider"
        @update:model-value="(share: number) => onUpdateSlider(field, share)"
        @commit="onFieldCommit"
      />
      <span class="preset-settings__percent" data-preset="percent">
        {{ formatHundredths(settings.backlog) }}
      </span>
    </template>
    <WeekdayChips
      v-else-if="field === 'load'"
      :days="week"
      :levels="levels"
      :aria-labelledby="`preset-${field}`"
      @choose="onSelectLoad"
    />
    <Switch
      v-else-if="field === 'hasEvenLoad'"
      :model-value="settings.hasEvenLoad"
      :aria-labelledby="`preset-${field}`"
      @update:model-value="onToggleEvenLoad"
    />
    <NumberField
      v-else
      :model-value="fieldCount"
      v-bind="fieldBounds"
      :step="1"
      :aria-labelledby="`preset-${field}`"
      class="preset-settings__number"
      @update:model-value="(value: number | null) => onFieldType(field, value)"
      @commit="onFieldCommit"
    />
  </span>
</template>

<style scoped>
.preset-settings__value {
  display: flex;
  align-items: center;
  justify-content: end;
  gap: var(--numen-node-gap);
}

.preset-settings__number {
  inline-size: var(--preset-settings-value);
}

.preset-settings__slider {
  inline-size: var(--preset-settings-track);
}

.preset-settings__percent {
  min-inline-size: var(--preset-settings-percent);
  color: var(--numen-hushed);
  font-variant-numeric: tabular-nums;
  text-align: end;
}

.preset-settings__choice {
  inline-size: var(--preset-settings-choice);
}

.preset-settings__day {
  block-size: var(--numen-action-size);
  padding-inline: var(--numen-inset);
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius-tight);
  background: var(--numen-field-bg);
  color: inherit;
  font: inherit;
  line-height: var(--numen-line-height-none);
}

.preset-settings__day::-webkit-inner-spin-button,
.preset-settings__day::-webkit-clear-button {
  display: none;
  -webkit-appearance: none;
  appearance: none;
}

.preset-settings__day::-webkit-datetime-edit {
  padding: 0;
  line-height: var(--numen-line-height-none);
}

.preset-settings__day:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-ring);
  outline-offset: var(--numen-stroke);
}
</style>
