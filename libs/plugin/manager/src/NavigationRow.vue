<script setup lang="ts">
/**
 * A row of a settings list that opens a page: the icon of its category when it has one, the name, a detail
 * line (one line unless wrapped), the `trail` slot and a chevron (see NavigationRowProps).
 */
import { computed, type VNode } from 'vue'
import { ChevronRight, Star } from '@lucide/vue'
import { getCategoryIcon } from './categoryIcons'
import type { NavigationRowProps } from './NavigationRow.types'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<NavigationRowProps>()

const emit = defineEmits<{
  (e: 'select'): void
}>()

defineSlots<{
  /** Tags drawn before the chevron. */
  trail?(): VNode[]
  /** A mark drawn right after the name. */
  'name-suffix'?(): VNode[]
}>()

/* --------------------------------- State ---------------------------------- */
const icon = computed(() =>
  props.category === undefined ? undefined : getCategoryIcon(props.category),
)

/* -------------------------------- Handlers -------------------------------- */
function onClick(): void {
  if (!props.isStatic) emit('select')
}
</script>

<template>
  <component
    :is="props.isStatic ? 'div' : 'button'"
    :type="props.isStatic ? undefined : 'button'"
    class="navigation-row"
    :class="{ 'navigation-row--dimmed': props.isDimmed, 'navigation-row--static': props.isStatic }"
    :aria-label="props.label ?? props.name"
    @click="onClick"
  >
    <component
      :is="icon"
      v-if="icon"
      class="navigation-row__glyph"
      :size="20"
      :stroke-width="1.75"
      aria-hidden="true"
    />
    <span class="navigation-row__main">
      <span class="navigation-row__title">
        <span class="navigation-row__name">{{ props.name }}</span>
        <slot name="name-suffix" />
      </span>
      <span
        v-if="props.detail"
        class="navigation-row__detail"
        :class="{ 'navigation-row__detail--wrapped': props.isDetailWrapped }"
      >
        {{ props.detail }}
      </span>
    </span>
    <span v-for="mark in props.marks" :key="mark" class="navigation-row__mark">
      <Star :size="11" :stroke-width="2.25" aria-hidden="true" />
      {{ mark }}
    </span>
    <slot name="trail" />
    <ChevronRight
      v-if="!props.isStatic"
      class="navigation-row__chevron"
      :size="16"
      aria-hidden="true"
    />
  </component>
</template>

<style scoped>
.navigation-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--settings-row-min);
  padding: var(--settings-row-pad) var(--settings-card-pad);
  border: none;
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
  background: none;
  color: var(--numen-ink);
  font-family: inherit;
  font-size: var(--numen-text-2);
  text-align: start;
  cursor: pointer;
  transition: background-color var(--numen-motion-hover) ease;
}

.navigation-row:first-child {
  border-block-start: none;
}

.navigation-row:hover {
  background-color: var(--settings-hover-bg);
}

.navigation-row--static {
  cursor: default;
}

.navigation-row--static:hover {
  background-color: transparent;
}

.navigation-row:focus-visible {
  outline: none;
}

.navigation-row__glyph,
.navigation-row__chevron {
  flex: none;
  color: var(--numen-hushed);
}

.navigation-row__mark {
  display: inline-flex;
  gap: 0.3rem;
  align-items: center;
  padding: 0.125rem 0.5rem;
  border-radius: var(--numen-radius-tight);
  background-color: color-mix(in oklab, var(--numen-accent) 16%, transparent);
  color: var(--numen-accent);
  font-size: var(--numen-text-1);
  font-weight: 500;
  white-space: nowrap;
}

.navigation-row--dimmed .navigation-row__glyph,
.navigation-row--dimmed .navigation-row__name {
  opacity: 0.55;
}

.navigation-row__main {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-inline-size: 0;
}

.navigation-row__title {
  display: flex;
  gap: 0.5rem;
  align-items: center;
  min-inline-size: 0;
}

.navigation-row__name {
  min-inline-size: 0;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.navigation-row__detail {
  overflow: hidden;
  color: var(--numen-hushed);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.navigation-row__detail--wrapped {
  overflow-wrap: anywhere;
  white-space: normal;
}
</style>
