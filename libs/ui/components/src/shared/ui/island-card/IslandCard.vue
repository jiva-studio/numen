<script setup lang="ts">
/** A titled group: a card whose tinted header holds the title and may carry an aside at its right, with the rows below it. The body pads like a card of settings rows. The aside shows the labels of its actions while they fit, then only their icons, then only a "..." menu. */
import { useTemplateRef } from 'vue'

import { useHeaderFit } from '../../model/useHeaderFit'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string }>()
defineExpose({ focusPrimary })

/* --------------------------------- State ---------------------------------- */
const header = useTemplateRef<HTMLElement>('header')
const level = useHeaderFit(header)

/* -------------------------------- Helpers --------------------------------- */
function focusPrimary(): void {
  header.value?.querySelector<HTMLElement>('.card-action--primary')?.focus()
}
</script>

<template>
  <section class="island-card numen" :class="`island-card--${level}`">
    <header ref="header" class="island-card__header">
      <h3 class="island-card__title">{{ title }}</h3>
      <div v-if="$slots.aside" class="island-card__aside"><slot name="aside" /></div>
    </header>
    <div class="island-card__body">
      <slot />
    </div>
  </section>
</template>

<style scoped>
:where(.island-card) {
  --island-body-padding: var(--numen-card-inset) var(--numen-card-pad);
  --island-body-display: block;
  --island-body-gap: 0;
}

.island-card {
  overflow: hidden;
  box-sizing: border-box;
  border: var(--numen-stroke) solid var(--numen-rule);
  border-radius: var(--numen-radius);
  background-color: var(--numen-raised);
}

.island-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.375rem var(--numen-card-pad);
  background-color: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 6%);
}

.island-card__title {
  margin: 0;
  flex: 0 1 auto;
  min-inline-size: 5rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  color: var(--numen-ink);
}

.island-card__aside {
  display: flex;
  flex: 0 1 auto;
  min-inline-size: 0;
  align-items: center;
  gap: 0.5rem;
  font-size: var(--numen-text-2);
  color: var(--numen-hushed);
}

.island-card__body {
  box-sizing: border-box;
  padding: var(--island-body-padding);
  display: var(--island-body-display);
  flex-direction: column;
  gap: var(--island-body-gap);
}
</style>

<style>
/* The last action moves right by its inline padding, so its label ends on the right line of the body. */
.island-card__aside:has(button, [role='button']) {
  margin-inline-end: -0.375rem;
}

.island-card--icons .card-action:not(.card-action--kept) .card-action__label,
.island-card--menu .card-action:not(.card-action--kept) .card-action__label,
.island-card--menu .card-action--secondary {
  display: none;
}

.island-card--menu .card-action--more {
  display: inline-flex;
}
</style>
