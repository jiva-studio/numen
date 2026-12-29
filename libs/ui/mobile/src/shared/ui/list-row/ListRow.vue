<script setup lang="ts">
/**
 * One row of a list on a phone: the icon of its kind, or `icon` when it is an action, a title on one line, a
 * quieter line under it, a `detail` and the time `when` at its end, and with `isAbsent` a mark named `absentLabel`
 * when its item is not on the device. The whole row is one button that opens it. A list sets the least height of its
 * rows and the width of their icons with `--list-row-height` and `--list-row-icon`.
 */
import { CloudDownload } from '@lucide/vue'
import { computed } from 'vue'
import { KIND_ICONS } from './kindIcons'
import type { ListRowProps } from './ListRow.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<ListRowProps>(), {
  meta: '',
  detail: '',
  when: '',
  kind: 'text',
  isAbsent: false,
  absentLabel: '',
  hasLeadingIcon: true,
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()

/* --------------------------------- State ---------------------------------- */
const shownIcon = computed(() => props.icon ?? KIND_ICONS[props.kind])

/* -------------------------------- Handlers -------------------------------- */
function onClick(): void {
  emit('open')
}
</script>

<template>
  <button
    type="button"
    class="numen list-row"
    :class="{ 'list-row--search': isSearchResult }"
    @click="onClick"
  >
    <span v-if="hasLeadingIcon" class="list-row__kind">
      <component :is="shownIcon" :size="18" aria-hidden="true" />
    </span>
    <span class="list-row__text">
      <span class="list-row__title">{{ title }}</span>
      <span v-if="excerpt?.length || meta" class="list-row__meta">
        <component
          :is="part.isMatch ? 'strong' : 'span'"
          v-for="(part, index) in excerpt"
          :key="index"
          class="list-row__part"
        >
          {{ part.text }}
        </component>
        <template v-if="!excerpt?.length">{{ meta }}</template>
      </span>
    </span>
    <span v-if="detail || when" class="list-row__end">
      <span v-if="detail" class="list-row__detail">{{ detail }}</span>
      <span v-if="when" class="list-row__when">{{ detail ? ` · ${when}` : when }}</span>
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
/* The measures where the caller sets neither. The selector weighs less than any class the caller puts on the row, so
   the caller's values win. */
:where(.list-row) {
  --list-row-height: var(--numen-sheet-row);
  --list-row-icon: var(--numen-sheet-lead);
}

.list-row {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--list-row-height);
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
  inline-size: var(--list-row-icon);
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

.list-row__end {
  display: flex;
  flex: 0 1 auto;
  max-inline-size: 50%;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  white-space: pre;
}

.list-row__detail {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.list-row__when {
  flex: none;
}

.list-row--search {
  gap: 0.55rem;
  min-block-size: 3.45rem;
  padding: 0.35rem 0.43rem;
}

.list-row--search .list-row__kind {
  inline-size: 1.5rem;
}

.list-row--search .list-row__kind svg {
  inline-size: 1.25rem;
  block-size: 1.25rem;
}

.list-row--search .list-row__title {
  font-size: 0.99rem;
  font-weight: var(--numen-weight-phone-search-title);
  line-height: var(--numen-line-height-phone-search-title);
}

.list-row--search .list-row__meta {
  margin-block-start: 0;
  overflow: hidden;
  font-size: 0.82rem;
  line-height: var(--numen-line-height-phone-search-excerpt);
  text-overflow: ellipsis;
  white-space: nowrap;
}

strong.list-row__part {
  color: var(--numen-ink);
  font-weight: var(--numen-weight-bold);
}

.list-row__absent {
  flex: none;
  color: var(--numen-hushed);
}
</style>
