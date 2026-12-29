<script setup lang="ts">
/**
 * A round button that floats over a phone screen, a thumb wide. With a text it
 * grows into a pill that holds the icon and the text. The icon is the default
 * slot. A button without a text is named by its label.
 */
import { useTemplateRef } from 'vue'
import type { FloatingTone } from './FloatingButton.types'

withDefaults(
  defineProps<{
    label?: string
    text?: string
    tone?: FloatingTone
  }>(),
  { label: '', text: '', tone: 'glass' },
)

defineExpose({ focus: () => root.value?.focus() })

const root = useTemplateRef<HTMLButtonElement>('root')
</script>

<template>
  <button
    ref="root"
    type="button"
    class="numen floating-button"
    :class="[
      `floating-button--${tone}`,
      { 'glass-numen': tone === 'glass', 'floating-button--pill': text },
    ]"
    :aria-label="text ? undefined : label || undefined"
  >
    <slot />
    <span v-if="text" class="floating-button__text">{{ text }}</span>
  </button>
</template>

<style scoped>
.floating-button {
  display: inline-grid;
  place-items: center;
  box-sizing: border-box;
  min-inline-size: var(--numen-float-size);
  block-size: var(--numen-float-size);
  padding: 0;
  border-radius: var(--numen-radius-pill);
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
  transition:
    background-color var(--numen-motion) ease,
    color var(--numen-motion) ease;
}

.floating-button--pill {
  display: inline-flex;
  gap: 0.5rem;
  align-items: center;
  padding-inline: 1.125rem 1.375rem;
  white-space: nowrap;
}

.floating-button--pill > :slotted(svg) {
  flex: none;
}

.floating-button__text {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.floating-button--pill:not(:has(> svg)) {
  padding-inline: 1.125rem;
}

.floating-button--accent,
.floating-button--alarm,
.floating-button--positive {
  border: 1px solid transparent;
  box-shadow: none;
  color: var(--numen-accent-ink);
}

.floating-button--accent {
  background: var(--numen-accent);
}

.floating-button--alarm {
  background: var(--numen-alarm);
}

.floating-button--positive {
  background: var(--numen-positive);
  box-shadow: var(--numen-panel-shadow);
  color: var(--numen-surface);
}

.floating-button:active {
  background-image: var(--numen-press-layer);
}

.floating-button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

@media (prefers-reduced-motion: reduce) {
  .floating-button {
    transition: none;
  }
}
</style>
