<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'
import { Button, reportFailure, runInBackground } from '@numen/ui'
import { X } from '@lucide/vue'
import type { useAgentHistory } from '../model/useAgentHistory'
import type { SearchPosition } from '../model/useHistoryReturn'
import type { ChatTarget } from '../types'
import { useHistoryRows } from '../model/useHistoryRows'
import HistoryExcerpt from './HistoryExcerpt.vue'
import { t } from '../lib/t'
import numenIcon from './numen.svg?url'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  history: ReturnType<typeof useAgentHistory>
  agentTitle: string
  isSearching: boolean
  position: SearchPosition | undefined
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  close: []
  select: [position: SearchPosition]
  menu: [event: MouseEvent, chat: { chatId: string; title: string }]
}>()

/* --------------------------------- State ---------------------------------- */
const input = useTemplateRef<HTMLInputElement>('input')
const section = useTemplateRef<HTMLElement>('section')
const buttons = useTemplateRef<HTMLButtonElement[]>('buttons')
const { catalogue } = props.history
const { query, term, items, isPending, status } = useHistoryRows(
  props.history,
  props.position?.query,
)
const rows = computed(() => (props.isSearching ? items.value : items.value.slice(0, 10)))

/* --------------------------------- Hooks ---------------------------------- */
watch(props.history.chatId, () => emit('close'))

watch(
  isPending,
  (pending) => {
    if (!pending && props.position && query.value === props.position.query) restore(props.position)
  },
  { flush: 'post' },
)

watch(
  input,
  (field) => {
    if (field) field.focus()
    else query.value = ''
  },
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onClear() {
  if (!query.value) {
    emit('close')
    return
  }
  query.value = ''
  input.value?.focus()
}

function onSelect(target: ChatTarget) {
  const { chatId, messageId } = target
  emit('select', {
    target: messageId ? { chatId, messageId } : { chatId },
    query: query.value,
    scrollTop: section.value?.parentElement?.scrollTop ?? 0,
  })
  runInBackground(props.history.actions.open(target), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
function getKey(target: ChatTarget) {
  return target.chatId + '/' + (target.messageId ?? '')
}

function restore(position: SearchPosition) {
  const row = buttons.value?.find((button) => button.dataset.target === getKey(position.target))
  const area = section.value?.parentElement
  if (!row || !area) return input.value?.focus()
  area.scrollTop = position.scrollTop
  row.focus({ preventScroll: true })
}
</script>

<template>
  <section
    ref="section"
    class="agent-history"
    :class="{ 'agent-history--search': isSearching }"
    :aria-label="isSearching ? t('history.searchChats') : t('history.recentChats')"
    @keydown.esc="emit('close')"
  >
    <div v-if="isSearching" class="agent-history__search">
      <input
        ref="input"
        v-model="query"
        class="agent-history__input ring-numen rounded-node bg-field text-ink"
        type="text"
        role="searchbox"
        :aria-label="t('history.searchChats')"
        :placeholder="t('history.searchChats')"
      />
      <Button
        class="agent-history__clear"
        size="icon-small"
        variant="ghost"
        :aria-label="query ? t('history.clearSearch') : t('history.close')"
        @click="onClear"
      >
        <X :size="16" />
      </Button>
    </div>
    <h1 v-else class="agent-history__agent">
      <img
        v-if="agentTitle === 'Numen'"
        :src="numenIcon"
        :alt="agentTitle"
        width="48"
        height="48"
      />
      <template v-else>{{ agentTitle }}</template>
    </h1>
    <div class="agent-history__rows" :aria-busy="isPending">
      <button
        v-for="row in rows"
        :key="getKey(row.target)"
        ref="buttons"
        :data-target="getKey(row.target)"
        class="agent-history__row ring-numen rounded-node"
        type="button"
        @click="onSelect(row.target)"
        @contextmenu.stop="emit('menu', $event, { chatId: row.target.chatId, title: row.text })"
      >
        <HistoryExcerpt class="agent-history__title" :excerpt="row.title" />
        <span v-if="row.date" class="agent-history__date text-hushed">{{ row.date }}</span>
        <HistoryExcerpt
          v-if="row.excerpt"
          class="agent-history__excerpt text-hushed"
          :excerpt="row.excerpt"
        />
      </button>
    </div>
    <p v-if="status" class="agent-history__status text-hushed" role="status">
      {{ status }}
    </p>
    <Button
      v-if="isSearching && !term && catalogue.cursor.value"
      variant="ghost"
      size="small"
      @click="catalogue.loadMore()"
    >
      {{ t('history.loadMore') }}
    </Button>
  </section>
</template>

<style scoped>
.agent-history {
  inline-size: min(100%, 26rem);
  margin: auto;
  padding-block: 2rem;
}

.agent-history--search {
  inline-size: min(100%, 36rem);
  margin-block-start: 0;
  padding-block-start: 0;
}

.agent-history__agent,
.agent-history__search {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  margin-block-end: 1.5rem;
}

.agent-history__agent {
  justify-content: center;
  font-size: 1.5rem;
  font-weight: var(--numen-weight-semibold);
}

.agent-history__input {
  min-inline-size: 0;
  flex: 1;
  border: 1px solid var(--numen-panel-border);
  padding: 0.55rem 0.85rem;
  padding-inline-end: 2.5rem;
  outline: none;
}

.agent-history__search {
  position: relative;
}

.agent-history__clear {
  position: absolute;
  inset-inline-end: 0.35rem;
}

.agent-history__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: baseline;
  column-gap: 0.75rem;
  inline-size: 100%;
  padding: 0.55rem 0.65rem;
  text-align: start;
  cursor: pointer;
  outline: none;
}

.agent-history__row:hover {
  background: var(--numen-selection-match);
}

.agent-history__title,
.agent-history__excerpt {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-history__date,
.agent-history__excerpt {
  font-size: 0.85em;
}

.agent-history__excerpt {
  grid-column: 1 / -1;
}

.agent-history__status {
  text-align: center;
}
</style>
