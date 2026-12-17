<script setup lang="ts">
/**
 * One row of a list on a phone: the icon of its kind, or `icon` when it is an action, a title on one line, a
 * quieter line under it, and with `isAbsent` a mark named `absentLabel` when its item is not on the device. The
 * whole row is one button that opens it.
 */
import { CloudDownload } from '@lucide/vue'
import { computed, type Component } from 'vue'
import { KIND_ICONS } from './kindIcons'
import type { RowKind } from './ListRow.types'

const props = withDefaults(
  defineProps<{
    title: string
    meta?: string
    kind?: RowKind
    icon?: Component
    isAbsent?: boolean
    absentLabel?: string
  }>(),
  { meta: '', kind: 'text', isAbsent: false, absentLabel: '' },
)

const emit = defineEmits<{ open: [] }>()

const shownIcon = computed(() => props.icon ?? KIND_ICONS[props.kind])

function onClick(): void {
  emit('open')
}
</script>

<template>
  <button type="button" class="numen list-row" @click="onClick">
    <span class="list-row__kind"><component :is="shownIcon" :size="18" aria-hidden="true" /></span>
    <span class="list-row__text">
      <span class="list-row__title">{{ title }}</span>
      <span v-if="meta" class="list-row__meta">{{ meta }}</span>
    </span>
    <CloudDownload
      v-if="isAbsent"
      class="list-row__absent"
      :size="20"
      role="img"
      :aria-label="absentLabel"
    />
  </button>
</template>

<style scoped>
.list-row {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem var(--numen-sheet-row-pad);
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.list-row:active {
  background: var(--numen-selection-match);
}

.list-row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.list-row__kind {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: var(--numen-sheet-lead);
  color: var(--numen-hushed);
}

.list-row__text {
  flex: 1;
  min-inline-size: 0;
}

.list-row__title {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.list-row__meta {
  display: block;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.list-row__absent {
  flex: none;
  color: var(--numen-hushed);
}
</style>
