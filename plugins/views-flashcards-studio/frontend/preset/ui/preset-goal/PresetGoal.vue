<script setup lang="ts">
/**
 * The goal a preset is scheduled by, the switch that chooses it, and the curve
 * control. Where the goal has nothing to work on, a message states why in place
 * of the curve.
 */
import { computed } from 'vue'
import { SegmentedControl } from '@numen/ui'
import CurveSlider from '../curve-slider/CurveSlider.vue'
import { GOALS, type Goal } from '../../../lib/presets'
import { getIdleReason, getKnobValue } from '../../lib/curve'
import { t } from '../../../lib/t'
import { formatKnobValue, formatStopReason, getEmptyGoalExplanation } from '../../lib/formatPreset'
import type { PresetTabState } from '../../model/types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: PresetTabState }>()

/* --------------------------------- State ---------------------------------- */
// The tab's state outlives this component, so its value is bound once here
// and the template unwraps it.
const { settings } = props.state
const { curve, material, place, isWaiting } = props.state.curves
const { stopped: stoppedAt } = props.state.status

/** Why the goal has nothing to work on, and empty where it has. */
const nothing = computed(() => getIdleReason(curve.value))

/** The message shown in place of the control when the goal has nothing to work on. */
const emptyGoalExplanation = computed(() =>
  getEmptyGoalExplanation(nothing.value, curve.value.decks),
)

/** The three goals, as the switch above the curve offers them. */
const goals = computed(() => GOALS.map((one) => ({ id: one, text: t(`preset.goals.${one}`) })))

const day = computed(() => curve.value.days[place.value] ?? settings.value.byDate)

const targetValueText = computed(() =>
  formatKnobValue(curve.value.goal, getKnobValue(curve.value, place.value), day.value),
)

/** Why the preset schedules nothing, and empty while it schedules something. */
const stoppedMessage = computed(() => formatStopReason(stoppedAt.value))

/* -------------------------------- Handlers -------------------------------- */
function onSelectGoal(one: string) {
  props.state.actions.chooseGoal(one as Goal)
}

function onMoveSlider(pos: number) {
  props.state.actions.moveSlider(pos)
}

function onSliderCommit() {
  props.state.actions.flushPending()
}
</script>

<template>
  <section class="preset__goal" :aria-label="t('preset.goal')">
    <p class="preset__label" data-preset="label">{{ t('preset.goal') }}</p>

    <SegmentedControl
      :model-value="settings.goal"
      :choices="goals"
      @update:model-value="onSelectGoal"
    />

    <p v-if="nothing" class="preset__unpointed" data-preset="unpointed">
      {{ emptyGoalExplanation }}
    </p>

    <CurveSlider
      v-else
      :curve="curve"
      :material="material"
      :place="place"
      :value-text="targetValueText"
      :is-waiting="isWaiting"
      @move="onMoveSlider"
      @commit="onSliderCommit"
    />

    <p v-if="stoppedMessage" class="preset__stopped" data-preset="stopped">{{ stoppedMessage }}</p>
  </section>
</template>

<style scoped>
/* The goal, its picture and what it reads are parts of one block, so they
   stand close together and the block itself a whole step from the next. */
.preset__goal {
  display: flex;
  flex-direction: column;
  gap: var(--numen-node-gap);
}

/* Label above the three goal segments. */
.preset__label {
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
  font-weight: var(--numen-weight-semibold);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}

/* Message shown in place of the curve when no deck points at the preset. */
.preset__unpointed {
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height);
}

.preset__stopped {
  margin: 0;
  padding: var(--numen-inset) var(--numen-inset-wide);
  border-radius: var(--numen-radius-tight);
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
}
</style>
