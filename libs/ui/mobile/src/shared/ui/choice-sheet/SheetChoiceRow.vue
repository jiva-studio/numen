<script setup lang="ts">
/** One choice of a sheet: its avatar, its name and quieter line, and the mark of the current or the away one. */
import { Check, CloudDownload } from '@lucide/vue'
import { InitialAvatar } from '../initial-avatar'
import type { SheetChoice } from './ChoiceSheet.types'

defineProps<{
  choice: SheetChoice
  currentLabel: string
  awayLabel: string
}>()

const emit = defineEmits<{ choose: [id: string] }>()

function onClick(id: string): void {
  emit('choose', id)
}
</script>

<template>
  <button
    type="button"
    class="sheet-choice"
    :class="{ 'sheet-choice--current': choice.isCurrent }"
    :aria-current="choice.isCurrent ? 'true' : undefined"
    @click="onClick(choice.id)"
  >
    <InitialAvatar
      :initial="choice.initial"
      :hue="choice.hue"
      size="row"
      :is-outlined="choice.isAway === true"
    />
    <span class="sheet-choice__text">
      <span class="sheet-choice__name">{{ choice.name }}</span>
      <span v-if="choice.meta" class="sheet-choice__meta">{{ choice.meta }}</span>
    </span>
    <Check
      v-if="choice.isCurrent"
      class="sheet-choice__current"
      :size="20"
      role="img"
      :aria-label="currentLabel"
    />
    <CloudDownload
      v-else-if="choice.isAway"
      class="sheet-choice__away"
      :size="20"
      role="img"
      :aria-label="awayLabel"
    />
  </button>
</template>

<style scoped>
.sheet-choice {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-popup-item);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.sheet-choice:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.sheet-choice--current {
  background: var(--numen-selection);
}

.sheet-choice__text {
  flex: 1;
  min-inline-size: 0;
}

.sheet-choice__name {
  display: block;
  overflow: hidden;
  font-weight: var(--numen-weight-semibold);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sheet-choice__meta {
  display: block;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.sheet-choice__current {
  flex: none;
  color: var(--numen-accent);
}

.sheet-choice__away {
  flex: none;
  color: var(--numen-hushed);
}
</style>
