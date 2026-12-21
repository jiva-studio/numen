<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import { computed, useTemplateRef } from 'vue'
import { Tooltip, useTooltip } from '../tooltip'
import type { CardActionProps } from './CardAction.types'

/**
 * An action in the header of an island card: an icon in the default slot and the label beside it. The
 * label hides when the card gets narrow, and then names the button as its tooltip; the accessible name is always the label.
 * A disabled action with a reason is marked `aria-disabled` instead of `disabled`, so the pointer and the focus still
 * reach it and its tooltip says the reason; a press on it emits nothing.
 */

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<CardActionProps>()

const emit = defineEmits<{ (e: 'click', event: MouseEvent): void }>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()
const button = useTemplateRef<HTMLButtonElement>('button')
const isHeld = computed(() => props.isDisabled === true && props.disabledReason !== undefined)

/* -------------------------------- Handlers -------------------------------- */
function onClick(event: MouseEvent): void {
  if (!isHeld.value) emit('click', event)
}

function getTip(): string {
  if (isHeld.value) return props.disabledReason ?? ''
  const shown = button.value?.querySelector<HTMLElement>('.card-action__label')
  return shown && getComputedStyle(shown).display !== 'none' ? '' : props.label
}
</script>

<template>
  <button
    ref="button"
    type="button"
    class="card-action"
    :class="{
      'card-action--primary': isPrimary,
      'card-action--danger': isDanger,
      'card-action--secondary': isSecondary,
      'card-action--more': isMore,
      'card-action--kept': isLabelKept,
    }"
    :disabled="isDisabled && !isHeld"
    :aria-disabled="isHeld ? 'true' : undefined"
    :aria-label="label"
    :aria-describedby="tip.describedBy.value"
    @click="onClick"
    @mouseenter="tip.open($event, getTip)"
    @mouseleave="tip.close"
    @focus="tip.open($event, getTip)"
    @blur="tip.close"
  >
    <slot />
    <span v-if="!isMore && !isIconOnly" class="card-action__label" aria-hidden="true">
      {{ label }}
    </span>
    <ChevronDown v-if="hasMenu" :size="12" aria-hidden="true" />
    <Teleport to="body">
      <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value">{{ tip.text.value }}</Tooltip>
    </Teleport>
  </button>
</template>

<style scoped>
.card-action {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 0.375rem;
  box-sizing: border-box;
  block-size: calc(var(--numen-text-2) * var(--numen-line-height));
  margin: 0;
  padding: 0 0.375rem;
  border: none;
  border-radius: var(--numen-radius-tight);
  background: none;
  color: var(--numen-hushed);
  font: inherit;
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: color var(--numen-motion-hover) var(--numen-easing);
}

.card-action:hover:not([aria-disabled='true']) {
  color: var(--numen-ink);
}

/* A kept label is the last to give way: it shrinks and ends with an ellipsis. */
.card-action--kept {
  flex: 0 1 auto;
  min-inline-size: 0;
}

.card-action__label {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.card-action--primary {
  color: var(--numen-accent);
}

.card-action--primary:hover:not([aria-disabled='true']) {
  color: color-mix(in oklab, var(--numen-accent), var(--numen-ink) 25%);
}

.card-action--danger:hover,
.card-action--danger:focus-visible {
  color: var(--numen-alarm);
}

.card-action:focus {
  outline: none;
}

.card-action:disabled,
.card-action[aria-disabled='true'] {
  cursor: default;
  opacity: 0.5;
}

.card-action--more {
  display: none;
}
</style>
