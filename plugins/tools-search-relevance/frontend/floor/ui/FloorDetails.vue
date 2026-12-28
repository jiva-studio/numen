<script setup lang="ts">
/**
 * Loaded search relevance threshold controls, noise histogram, manual slider and probe.
 */
import { computed } from 'vue'
import { Button, SegmentedControl, Slider } from '@numen/ui'
import type { useFloor } from '../model/useFloor'
import type { FloorState } from '../model/types'
import { formatFloor, formatNoise, getCalibrationNote, getSourceLabel } from '../model/present'
import FloorHistogram from './FloorHistogram.vue'
import FloorProbe from './FloorProbe.vue'
import { t } from '../../lib/t'
import { SLIDER_MAX, SLIDER_MIN, SLIDER_STEP } from '../lib/slider'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  floor: ReturnType<typeof useFloor>
  state: FloorState
}>()

/* --------------------------------- State ---------------------------------- */
const { isManual, manualValue, isTooFew } = props.floor.threshold
const { actionError, isCalibrating } = props.floor.progress
const { probeResult, probeError, isProbing } = props.floor.probing
const { calibrate, setMode, setManualFloor, probe, reportFailure } = props.floor.actions

const choices = computed(() => [
  { id: 'auto', text: t('mode.auto') },
  { id: 'manual', text: t('mode.manual') },
])
const mode = computed(() => (isManual.value ? 'manual' : 'auto'))
const shownFloor = computed(() => formatFloor(props.state.floor))
const sourceLabel = computed(() => getSourceLabel(props.state.source))
const note = computed(() => getCalibrationNote(props.state, isTooFew.value))
const automaticPercent = computed(
  () => ((props.state.automaticFloor - SLIDER_MIN) / (SLIDER_MAX - SLIDER_MIN)) * 100,
)
const isAutomaticInRange = computed(
  () => props.state.automaticFloor >= SLIDER_MIN && props.state.automaticFloor <= SLIDER_MAX,
)

/* -------------------------------- Handlers -------------------------------- */
function onSelectMode(id: string): void {
  setMode(id === 'manual').catch(reportFailure)
}

function onChangeSlider(value: number): void {
  setManualFloor(value).catch(reportFailure)
}

function onRecalculate(): void {
  calibrate().catch(reportFailure)
}

function onCheck(query: string): void {
  probe(query).catch(reportFailure)
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex items-center justify-between gap-3">
      <span id="floor-mode-label" class="text-ink text-base">{{ t('mode.label') }}</span>
      <SegmentedControl
        :model-value="mode"
        :choices="choices"
        aria-labelledby="floor-mode-label"
        data-testid="floor-mode"
        @update:model-value="onSelectMode"
      />
    </div>

    <div class="flex items-center justify-between gap-3">
      <span class="text-ink text-base">{{ t('threshold.label') }}</span>
      <span class="flex items-center gap-3">
        <span class="text-ink text-base tabular-nums" data-testid="floor-value">
          {{ shownFloor }}
        </span>
        <Button
          variant="outline"
          :disabled="isCalibrating"
          data-testid="floor-recalculate"
          @click="onRecalculate"
        >
          {{ isCalibrating ? t('threshold.recalculating') : t('threshold.recalculate') }}
        </Button>
      </span>
    </div>

    <div class="flex items-center justify-between gap-3">
      <span class="text-ink text-base">{{ t('source.label') }}</span>
      <span class="text-hushed text-base" data-testid="floor-source">{{ sourceLabel }}</span>
    </div>

    <div class="flex flex-col gap-1">
      <div class="flex items-center justify-between gap-3">
        <span class="text-ink text-base">{{ t('noise.label') }}</span>
        <span
          v-if="state.calibration !== undefined"
          class="text-hushed text-small"
          data-testid="floor-noise"
        >
          {{ formatNoise(state.calibration) }}
        </span>
        <span v-else class="text-hushed text-small" data-testid="floor-noise">
          {{ t('noise.none') }}
        </span>
      </div>
      <FloorHistogram
        v-if="state.calibration !== undefined"
        :calibration="state.calibration"
        :floor="state.floor"
      />
      <p class="text-small text-hushed" data-testid="floor-note">{{ note }}</p>
    </div>

    <div v-if="isManual" class="flex flex-col gap-1" data-testid="floor-manual">
      <div class="relative">
        <Slider
          :model-value="manualValue"
          :min="SLIDER_MIN"
          :max="SLIDER_MAX"
          :step="SLIDER_STEP"
          :aria-label="t('threshold.slider')"
          @update:model-value="onChangeSlider"
        />
        <span
          v-if="isAutomaticInRange"
          class="bg-ink pointer-events-none absolute top-1/2 h-3 w-px -translate-y-1/2"
          :style="{ left: `${automaticPercent}%` }"
          data-testid="floor-automatic-marker"
        />
      </div>
      <p class="text-small text-hushed">{{ t('threshold.sliderHint') }}</p>
    </div>

    <p
      v-if="actionError !== ''"
      class="text-small text-alarm"
      role="alert"
      data-testid="floor-action-error"
    >
      {{ t('panel.actionFailed') }} {{ actionError }}
    </p>

    <div class="flex flex-col gap-1">
      <span class="text-ink text-base">{{ t('probe.label') }}</span>
      <FloorProbe :result="probeResult" :error="probeError" :is-busy="isProbing" @check="onCheck" />
    </div>
  </div>
</template>
