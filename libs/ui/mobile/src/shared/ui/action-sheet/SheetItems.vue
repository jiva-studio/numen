<script setup lang="ts">
/**
 * The items of an action sheet, one under another, each with the lead the caller draws for it. With a `moreLabel` the
 * current item ends in a button of that name, emitted as `more`.
 */
import { Ellipsis } from '@lucide/vue'
import type { SheetAction, SheetLead } from './ActionSheet.types'
import SheetItem from './SheetItem.vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    items: readonly SheetAction[]
    current: string | null
    awayLabel: string
    moreLabel?: string
    lead?: SheetLead | undefined
  }>(),
  { moreLabel: '', lead: undefined },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string]; more: [id: string] }>()
</script>

<template>
  <div v-for="item in items" :key="item.id" class="numen sheet-item-row">
    <SheetItem
      :item="item"
      :is-option="current !== null"
      :is-current="item.id === current"
      :away-label="awayLabel"
      :lead="lead"
      :class="{ 'sheet-item-row__item--more': moreLabel && item.id === current }"
      @act="emit('act', item.id)"
    />
    <button
      v-if="moreLabel && item.id === current"
      type="button"
      class="sheet-item-row__more"
      :aria-label="moreLabel"
      @click="emit('more', item.id)"
    >
      <Ellipsis :size="20" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.sheet-item-row {
  position: relative;
  display: grid;
  flex: none;
}

.sheet-item-row .sheet-item-row__item--more {
  padding-inline-end: 3rem;
}

.sheet-item-row__more {
  position: absolute;
  inset-block: 0;
  inset-inline-end: 0.25rem;
  display: grid;
  place-items: center;
  inline-size: 2.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.sheet-item-row__more:active {
  background-image: var(--numen-press-layer);
}

.sheet-item-row__more:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}
</style>
