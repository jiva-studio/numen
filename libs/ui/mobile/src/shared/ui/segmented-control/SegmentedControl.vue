<script setup lang="ts">
/**
 * Two to four choices of one setting side by side on a track. Equal segments have a sliding thumb.
 * Content-sized segments share the space left after their labels fit. A tap or the arrow keys choose a segment.
 */
import { computed } from 'vue'
import { RadioGroupItem, RadioGroupRoot, type AcceptableValue } from 'reka-ui'
import type { Segment } from './SegmentedControl.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  segments: readonly Segment[]
  label: string
  isContentSized?: boolean
}>()

const chosen = defineModel<string>({ default: '' })

/* --------------------------------- State ---------------------------------- */
const at = computed(() =>
  Math.max(
    props.segments.findIndex((one) => one.id === chosen.value),
    0,
  ),
)

/* -------------------------------- Handlers -------------------------------- */
function onChoose(value: AcceptableValue): void {
  if (typeof value === 'string') chosen.value = value
}
</script>

<template>
  <RadioGroupRoot
    class="numen segmented-control"
    :class="{ 'segmented-control--content': isContentSized }"
    orientation="horizontal"
    loop
    :aria-label="label"
    :model-value="chosen"
    :style="{ '--count': segments.length, '--at': at }"
    @update:model-value="onChoose"
  >
    <span class="segmented-control__thumb" aria-hidden="true" />
    <RadioGroupItem
      v-for="segment in segments"
      :key="segment.id"
      :value="segment.id"
      class="segmented-control__segment"
    >
      <span class="segmented-control__text">{{ segment.text }}</span>
      <span v-if="segment.badge" class="segmented-control__badge">{{ segment.badge }}</span>
    </RadioGroupItem>
  </RadioGroupRoot>
</template>

<style scoped>
:where(.segmented-control) {
  --segmented-radius: var(--numen-radius-sheet);
}

.segmented-control {
  --pad: 0.1875rem;
  --segment-radius: calc(var(--segmented-radius) - var(--pad));

  position: relative;
  display: grid;
  grid-auto-columns: 1fr;
  grid-auto-flow: column;
  padding: var(--pad);
  border-radius: var(--segmented-radius);
  background: var(--numen-phone-sheet-button);
}

.segmented-control__thumb {
  position: absolute;
  inset-block: var(--pad);
  inset-inline-start: var(--pad);
  inline-size: calc((100% - 2 * var(--pad)) / var(--count));
  border-radius: var(--segment-radius);
  background: var(--numen-raised);
  transform: translateX(calc(var(--at) * 100%));
  transition: transform var(--numen-motion-page) var(--numen-easing-screen);
}

.segmented-control--content {
  grid-auto-columns: minmax(0, auto);
}

.segmented-control--content .segmented-control__thumb {
  grid-column: calc(var(--at) + 1) / span 1;
  inset-inline: 0;
  inline-size: auto;
  transform: none;
}

.segmented-control__segment {
  position: relative;
  display: flex;
  gap: 0.375rem;
  align-items: center;
  justify-content: center;
  min-block-size: 2.25rem;
  min-inline-size: 0;
  padding: 0.25rem 0.75rem;
  border: 0;
  border-radius: var(--segment-radius);
  background: transparent;
  color: var(--numen-hushed);
  font: inherit;
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
  white-space: nowrap;
  cursor: pointer;
  transition: color var(--numen-motion-page) var(--numen-easing-screen);
  -webkit-tap-highlight-color: transparent;
}

.segmented-control__segment[data-state='checked'] {
  color: var(--numen-ink);
}

.segmented-control__segment:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.segmented-control__text {
  overflow: hidden;
  text-overflow: ellipsis;
}

.segmented-control__badge {
  flex: none;
  color: var(--numen-positive);
  font-size: var(--numen-text-2);
}

@media (prefers-reduced-motion: reduce) {
  .segmented-control__thumb,
  .segmented-control__segment {
    transition: none;
  }
}
</style>
