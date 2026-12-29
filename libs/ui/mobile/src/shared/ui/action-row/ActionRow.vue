<script setup lang="ts">
/**
 * A filled row of a card that does one thing: an icon in the accent colour, its name, and under it what it does, as
 * `detail` or drawn by the slot of the same name. It has the colour of a sheet button, or `isTinted` that of a selection.
 */
import { useId, type Component } from 'vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{ title: string; detail?: string; isTinted?: boolean; icon: Component }>(),
  { detail: '' },
)

defineSlots<{ detail?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const titleId = useId()
const detailId = useId()
</script>

<template>
  <button
    type="button"
    class="numen action-row"
    :class="{ 'action-row--tinted': isTinted }"
    :aria-labelledby="titleId"
    :aria-describedby="detailId"
  >
    <component :is="icon" class="action-row__icon" :size="24" aria-hidden="true" />
    <span class="action-row__text">
      <span :id="titleId" class="action-row__title">{{ title }}</span>
      <span :id="detailId" class="action-row__detail">
        <slot name="detail">{{ detail }}</slot>
      </span>
    </span>
  </button>
</template>

<style scoped>
.action-row {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem var(--numen-sheet-row-pad);
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-bubble-bg);
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.action-row--tinted {
  background: var(--numen-selection-match);
}

.action-row:active {
  background-image: var(--numen-press-layer);
}

.action-row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.action-row__icon {
  flex: none;
  inline-size: var(--numen-sheet-lead);
  color: var(--numen-accent);
}

.action-row__text {
  flex: 1;
  min-inline-size: 0;
}

.action-row__title {
  display: block;
  font-weight: var(--numen-weight-semibold);
}

.action-row__detail {
  display: block;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}
</style>
