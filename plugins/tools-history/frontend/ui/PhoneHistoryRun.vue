<script setup lang="ts">
/** The files of one agent run or undo as one row that opens. */
import { computed, useId } from 'vue'
import { ChevronDown, MessageCircle, Undo2 } from '@lucide/vue'
import { getDateLocale } from '@numen/ui'
import type { DayItem } from '../lib/days'
import { formatClock, getRunTitle, getTitle } from '../lib/dayText'
import { t } from '../lib/t'
import PhoneHistoryRow from './PhoneHistoryRow.vue'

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
const time = computed(() =>
  newest.value ? formatClock(newest.value.time, getDateLocale()) : '',
)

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
      class="history-phone-row"
      :aria-expanded="isOpen"
      :aria-controls="listId"
      data-testid="history-run"
      @click="onToggle"
    >
      <span class="history-phone-row__icon">
        <component :is="icon" :size="18" aria-hidden="true" />
      </span>
      <span class="history-phone-row__text">
        <span class="history-phone-run__head">
          <span class="history-phone-row__title">{{ getRunTitle(item) }}</span>
          <ChevronDown class="history-phone-run__mark" :size="16" aria-hidden="true" />
        </span>
        <span class="history-phone-row__meta">{{ meta }}</span>
      </span>
      <span class="history-phone-row__time">{{ time }}</span>
    </button>
    <div v-show="isOpen" :id="listId" class="history-phone-run__files">
      <PhoneHistoryRow
        v-for="file in item.files"
        :key="file.change.id"
        :file="file"
        is-in-run
        @open="onOpen"
      />
    </div>
  </div>
</template>

<style scoped src="./phoneRow.css"></style>

<style scoped>
.history-phone-run {
  border-radius: var(--numen-radius-sheet-row);
}

.history-phone-run__head {
  display: flex;
  gap: 0.375rem;
  align-items: center;
}

.history-phone-run--open {
  background: var(--numen-raised);
}

.history-phone-run__files {
  padding-block-end: 0.125rem;
  padding-inline-start: calc(1.125rem + var(--numen-sheet-row-pad));
}

.history-phone-run__mark {
  flex: none;
  color: var(--numen-hushed);
  transition: rotate var(--numen-motion) var(--numen-easing);
}

.history-phone-run--open .history-phone-run__mark {
  rotate: 180deg;
}

@media (prefers-reduced-motion: reduce) {
  .history-phone-run__mark {
    transition: none;
  }
}
</style>
