<script setup lang="ts">
/**
 * Ranked title and text results with excerpts in a card above the bar, for a
 * view that lists none itself, and with a `newTitle` a row that makes a note called so, emitted as `create`.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { SearchScope } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import SearchGroups from './SearchGroups.vue'
import type { SearchResultsProps } from './SearchResults.types'
import { NewNoteRow } from '@/features/note-create'
import { t } from '@/shared/lib/t'
import { getItemMeta } from '../../lib/home'
import { useSearchRows } from '../../model/useSearchRows'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<SearchResultsProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  create: []
  scope: [scope: SearchScope]
  target: [target: ChatTarget]
  scroll: [offset: number]
}>()

/* --------------------------------- State ---------------------------------- */
const marks = computed(() => ({ absent: t('home.absentMeta'), downloading: t('home.downloading') }))
const TITLE_COUNT = 6

const { found, scope, scopes } = useSearchRows(props, TITLE_COUNT)
const hasRows = computed(() => found.value.length || props.groups?.chats.length)
const showCreate = computed(
  () => props.newTitle && scope.value !== 'chats' && scope.value !== 'files',
)
const isShown = computed<boolean>((wasShown) =>
  Boolean(wasShown || props.groups || hasRows.value || !props.isSearchPending),
)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onCreate(): void {
  emit('create')
}
</script>

<template>
  <SearchGroups
    v-if="isShown"
    class="search-results card-numen"
    role="region"
    :aria-label="t('home.results')"
    :scope="scope"
    :scopes="scopes"
    :groups="groups"
    @scroll="emit('scroll', $event)"
    @scope="emit('scope', $event)"
    @target="emit('target', $event)"
  >
    <TransitionGroup name="search-row" tag="div" class="search-row-list" appear>
      <ListRow
        v-for="{ file: item, excerpt } in found"
        :key="`file:${item.path}`"
        class="search-match"
        :title="item.title"
        :meta="getItemMeta(item, marks, item.path === downloading)"
        :excerpt="excerpt"
        :kind="item.kind"
        :is-absent="item.isAbsent"
        :absent-label="t('home.absent')"
        is-search-result
        @open="onOpen(item.path)"
      />
    </TransitionGroup>
    <div
      v-if="showCreate"
      class="search-create-footer"
      :class="{ 'search-create-footer--separated': hasRows }"
    >
      <NewNoteRow class="search-create" :title="newTitle" @create="onCreate" />
    </div>
    <p v-if="!isSearchPending && !hasRows && !showCreate" class="search-results__none">
      {{ t('common.noMatches') }}
    </p>
  </SearchGroups>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  padding: var(--numen-sheet-inset);
}

.search-results__none {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  margin: 0;
  padding: 0.5rem var(--numen-sheet-row-pad) 0.5rem var(--numen-sheet-text-start);
  color: var(--numen-hushed);
}
</style>
