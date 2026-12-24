<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { Button } from '@numen/ui'
import { X } from '@lucide/vue'
import type { useAgentHistory } from '../model/useAgentHistory'
import type { ChatTarget } from '../types'
import { useHistoryRows } from '../model/useHistoryRows'
import { WORDS } from '../words'
import numenIcon from './numen.svg?url'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  history: ReturnType<typeof useAgentHistory>
  agentTitle: string
  isSearching: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const input = useTemplateRef<HTMLInputElement>('input')
const { catalogue } = props.history
const { query, term, items, isPending, error } = useHistoryRows(props.history)
const rows = computed(() => (props.isSearching ? items.value : items.value.slice(0, 10)))
const status = computed(() => {
  if (isPending.value || catalogue.isLoading.value) return ''
  if (error.value) return error.value
  if (catalogue.error.value) return catalogue.error.value.message
  if (rows.value.length) return ''
  return term.value ? WORDS.noMatches : WORDS.noChats
})

/* --------------------------------- Hooks ---------------------------------- */
watch(props.history.chatId, () => emit('close'))

watch(
  () => props.isSearching,
  async (isSearching) => {
    if (!isSearching) {
      query.value = ''
      return
    }
    await nextTick()
    input.value?.focus()
  },
  { immediate: true },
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
  void props.history.open(target)
  if (target.chatId === props.history.chatId.value) emit('close')
}
</script>

<template>
  <section
    class="agent-history"
    :class="{ 'agent-history--search': isSearching }"
    :aria-label="isSearching ? WORDS.searchChats : WORDS.recentChats"
    @keydown.esc="emit('close')"
  >
    <div v-if="isSearching" class="agent-history__search">
      <input
        ref="input"
        v-model="query"
        class="agent-history__input ring-numen rounded-node bg-field text-ink"
        type="text"
        role="searchbox"
        :aria-label="WORDS.searchChats"
        :placeholder="WORDS.searchChats"
      />
      <Button
        class="agent-history__clear"
        size="icon-small"
        variant="ghost"
        :aria-label="query ? WORDS.clearSearch : WORDS.close"
        @click="onClear"
      >
        <X :size="16" />
      </Button>
    </div>
    <h1 v-else class="agent-history__agent">
      <img
        v-if="agentTitle === WORDS.numen"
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
        :key="row.target.chatId + '/' + (row.target.messageId ?? '')"
        class="agent-history__row ring-numen rounded-node"
        type="button"
        @click="onSelect(row.target)"
      >
        <span class="agent-history__title">
          {{ row.title.before }}<strong v-if="row.title.match">{{ row.title.match }}</strong
          >{{ row.title.after }}
        </span>
        <span v-if="row.date" class="agent-history__date text-hushed">{{ row.date }}</span>
        <span v-if="row.excerpt" class="agent-history__excerpt text-hushed">
          {{ row.excerpt.before }}<strong class="text-ink">{{ row.excerpt.match }}</strong
          >{{ row.excerpt.after }}
        </span>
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
      {{ WORDS.loadMore }}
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
  font-weight: 600;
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
