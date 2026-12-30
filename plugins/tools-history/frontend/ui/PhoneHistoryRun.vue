<script setup lang="ts">
/** The files of one agent run or undo as one row that opens. */
import { computed, useId } from 'vue'
import { MessageCircle, Undo2 } from '@lucide/vue'
import { getDateLocale } from '@numen/ui'
import type { DayItem } from '../lib/days'
import { formatClock, getRunTitle, getTitle } from '../lib/dayText'
import { t } from '../lib/t'
import PhoneHistoryRow from './PhoneHistoryRow.vue'
import PhoneRunText from './PhoneRunText.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ item: DayItem; isOpen: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ toggle: []; open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const listId = useId()
const newest = computed(() => props.item.files[0]?.change)
const icon = computed(() => (newest.value?.revertsChangeSet ? Undo2 : MessageCircle))
const meta = computed(() =>
  newest.value?.isReverted ? t('phone.undone') : props.item.files.map(getTitle).join(', '),
)
const time = computed(() => (newest.value ? formatClock(newest.value.time, getDateLocale()) : ''))

/* -------------------------------- Handlers -------------------------------- */
function onToggle(): void {
  emit('toggle')
}

function onOpen(path: string): void {
  emit('open', path)
}
</script>

<template>
  <div class="history-phone-run" :class="{ 'history-phone-run--open': isOpen }">
    <button
      type="button"
      class="history-phone-row history-phone-row--tall"
      :aria-expanded="isOpen"
      :aria-controls="listId"
      data-testid="history-run"
      @click="onToggle"
    >
      <span class="history-phone-row__icon">
        <component :is="icon" :size="18" aria-hidden="true" />
      </span>
      <PhoneRunText :title="getRunTitle(item)" :meta="meta" />
      <span class="history-phone-row__time">{{ time }}</span>
    </button>
    <div :id="listId" class="history-phone-run__area">
      <div class="history-phone-run__files">
        <PhoneHistoryRow
          v-for="file in item.files"
          :key="file.change.id"
          :file="file"
          is-in-run
          @open="onOpen"
        />
      </div>
    </div>
  </div>
</template>

<style scoped src="./phoneRow.css"></style>

<style scoped>
.history-phone-run {
  border-radius: var(--numen-radius-sheet-row);
  transition-duration: var(--numen-motion-page);
  transition-property: margin, background-color;
  transition-timing-function: var(--numen-easing-screen);
}

/* The gap is only under an open run: a gap above it moves the row that was tapped. */
.history-phone-run--open {
  margin-block-end: 0.5rem;
  background: var(--numen-raised);
}

/* The files open and close by their height, and closed ones cannot be reached. */
.history-phone-run__area {
  display: grid;
  grid-template-rows: 0fr;
  visibility: hidden;
  transition-duration: var(--numen-motion-page);
  transition-property: grid-template-rows, visibility;
  transition-timing-function: var(--numen-easing-screen);
}

.history-phone-run--open .history-phone-run__area {
  grid-template-rows: 1fr;
  visibility: visible;
}

.history-phone-run__files {
  min-block-size: 0;
  overflow: hidden;
  padding-inline-start: calc(var(--numen-phone-list-icon) + var(--numen-sheet-row-pad));
}

/* Space under the last file that, unlike a padding, is hidden with the files. */
.history-phone-run__files::after {
  content: '';
  display: block;
  block-size: 0.125rem;
}

@media (prefers-reduced-motion: reduce) {
  .history-phone-run,
  .history-phone-run__area {
    transition: none;
  }
}
</style>
