<script setup lang="ts">
/**
 * One item of an action sheet: an action, a full-width button in the accent or alarm colour, or an option row with its
 * quieter line under its words where it has one. An option with a lead (an avatar) names a thing, so its words are
 * stronger. The current option has a ground, and a check too when it has no lead. An away option with a lead
 * gives its status as the button's description. An away option without a lead carries a download mark.
 */
import { Check, CloudDownload } from '@lucide/vue'
import { computed, useId } from 'vue'
import type { SheetAction, SheetLead } from './ActionSheet.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    item: SheetAction
    isOption: boolean
    isCurrent: boolean
    awayLabel?: string
    lead?: SheetLead | undefined
  }>(),
  { awayLabel: '', lead: undefined },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [] }>()

/* --------------------------------- State ---------------------------------- */
const awayId = useId()
const hasAwayLead = computed(() => props.item.isAway === true && props.lead !== undefined)
</script>

<template>
  <button
    type="button"
    class="numen"
    :class="
      isOption
        ? {
            'sheet-option': true,
            'sheet-option--current': isCurrent,
            'sheet-option--named': !!lead,
          }
        : {
            'sheet-button-numen': true,
            'sheet-action': true,
            'sheet-action--alarm': item.tone === 'alarm',
          }
    "
    :aria-current="isCurrent ? 'true' : undefined"
    :aria-describedby="hasAwayLead && awayLabel ? awayId : undefined"
    @click="emit('act')"
  >
    <component :is="lead" v-if="lead" :item="item" />
    <span class="sheet-option__words">
      <span class="sheet-option__text">{{ item.text }}</span>
      <span v-if="isOption && item.detail" class="sheet-option__detail">{{ item.detail }}</span>
    </span>
    <Check v-if="isCurrent && !lead" class="sheet-option__check" :size="20" aria-hidden="true" />
    <span v-else-if="hasAwayLead" :id="awayId" hidden>{{ awayLabel }}</span>
    <CloudDownload
      v-else-if="item.isAway"
      class="sheet-option__away"
      :size="20"
      role="img"
      :aria-label="awayLabel"
    />
  </button>
</template>

<style scoped>
.sheet-action {
  flex: none;
  background: var(--numen-phone-sheet-button);
  color: var(--numen-accent);
  font-weight: var(--numen-weight-semibold);
}

.sheet-action--alarm {
  color: var(--numen-alarm);
}

.sheet-action:active {
  background-image: var(--numen-press-layer);
}

.sheet-option {
  display: flex;
  flex: none;
  gap: 0.5rem;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem var(--numen-sheet-row-pad);
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.sheet-option--named {
  gap: 0.75rem;
  padding-inline: 0.75rem;
}

.sheet-option--named .sheet-option__text {
  font-weight: var(--numen-weight-semibold);
}

.sheet-option:active {
  background: var(--numen-selection-match);
}

.sheet-option:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.sheet-option--current,
.sheet-option--current:active {
  background: var(--numen-selection);
}

.sheet-option__words {
  display: flex;
  flex-direction: column;
  min-inline-size: 0;
}

.sheet-option .sheet-option__words {
  flex: 1;
}

.sheet-option__text,
.sheet-option__detail {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sheet-option__detail {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.sheet-option__check {
  flex: none;
  color: var(--numen-accent);
}

.sheet-option__away {
  flex: none;
  color: var(--numen-hushed);
}
</style>
