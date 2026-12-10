<script setup lang="ts">
/**
 * One row of the welcome screen, on one line: an icon, which may be an emoji, a
 * name and a keyboard shortcut.
 *
 * What is said of the row beyond its name is shown as a tooltip while the row
 * is pointed at or focused, and is part of the name the row is read out by.
 *
 * The caller handles activation.
 */
import type { Component, VNode } from 'vue'
import { KeyCap, Tooltip, useTooltip } from '@numen/ui'
import type { Keystroke } from '@numen/ui'

defineProps<{
  icon?: Component | undefined
  emoji?: string | undefined
  text: string
  hint?: string | undefined
  keys?: Keystroke | undefined
  isDisabled?: boolean | undefined
}>()

defineSlots<{
  /** Content shown at the far end of the row. */
  default?(): VNode[]
}>()

const tip = useTooltip()
</script>

<template>
  <button
    type="button"
    class="welcome-page__row"
    :disabled="isDisabled"
    @mouseenter="tip.open($event, hint ?? '')"
    @mouseleave="tip.close"
    @focus="tip.open($event, hint ?? '')"
    @blur="tip.close"
  >
    <span v-if="emoji" class="welcome-page__emoji">{{ emoji }}</span>
    <component :is="icon" v-else-if="icon" class="welcome-page__icon" />
    <span class="welcome-page__what" :aria-hidden="text === emoji || undefined">{{ text }}</span>
    <span v-if="hint" class="sr-only">{{ hint }}</span>
    <slot />
    <KeyCap v-if="keys" class="welcome-page__keys" :keys="keys" />
    <Teleport to="body">
      <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value" aria-hidden="true">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </button>
</template>

<style scoped>
.welcome-page__row {
  --gap: 0.75rem;
  --pad: 0.3rem 0.6rem;

  display: flex;
  align-items: center;
  gap: var(--gap);
  inline-size: 100%;
  padding: var(--pad);
  border: 0;
  border-radius: var(--numen-radius);
  background: none;
  color: inherit;
  font: inherit;
  text-align: start;
  cursor: pointer;
}

/* Lucide draws on a 24 grid, and the stroke is given in those units. */
.welcome-page__icon {
  --icon: 1rem;

  flex: none;
  inline-size: var(--icon);
  block-size: var(--icon);
  stroke-width: 1.75;
  opacity: 0.75;
}

/* An emoji stands where the icon would, in a box of the same size. */
.welcome-page__emoji {
  --icon: 1rem;

  display: grid;
  flex: none;
  place-items: center;
  inline-size: var(--icon);
  block-size: var(--icon);
  font-size: 0.9rem;
  line-height: var(--numen-line-height-none);
}

.welcome-page__row:hover:not(:disabled) {
  background: var(--numen-bubble-bg);
}

/* A pending row is inert and does not
   answer to a hand. */
.welcome-page__row:disabled {
  cursor: default;
}

.welcome-page__row:focus-visible {
  outline: none;
  outline-offset: var(--numen-stroke);
}

/* A long name ends in an ellipsis, taking the room the row leaves it. */
.welcome-page__what {
  flex: 1;
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Narrow, the row keeps its name and gives up the keystroke drawn on it: the
   row is pressed by hand, and the key still works. */
@container (max-width: 24rem) {
  .welcome-page__keys {
    display: none;
  }
}
</style>
