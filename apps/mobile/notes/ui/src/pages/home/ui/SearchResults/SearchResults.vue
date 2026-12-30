<script setup lang="ts">
/**
 * Ranked title and text results with excerpts in a card above the bar, for a
 * view that lists none itself, and with a `newTitle` a button under them that makes a note called so, emitted as `create`.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { SearchScope } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import SearchGroups from './SearchGroups.vue'
import SearchStatus from './SearchStatus.vue'
import type { SearchResultsProps } from './SearchResults.types'
import { NewNoteButton } from '@/features/note-create'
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

const hasStatus = computed(() => !hasRows.value && (props.isSearchPending || !showCreate.value))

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
    <Transition name="search-status">
      <SearchStatus
        v-if="hasStatus"
        :class="{ 'search-status--separated': showCreate }"
        :is-pending="isSearchPending"
      />
    </Transition>
    <TransitionGroup name="search-row" tag="div" class="search-row-list">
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
    <template #foot>
      <NewNoteButton
        v-if="showCreate"
        class="search-create"
        :class="{ 'search-create--separated': hasRows }"
        :title="newTitle"
        @create="onCreate"
      />
    </template>
  </SearchGroups>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  padding: var(--numen-sheet-inset);
}

.search-results .search-status--separated {
  margin-block-end: var(--numen-sheet-inset);
}

/* The status comes and goes as the rows do, so it hands its room to the first row found. */
@media (prefers-reduced-motion: no-preference) {
  .search-status-enter-active,
  .search-status-leave-active {
    overflow: clip;
    transition:
      opacity var(--numen-motion-hover) ease,
      block-size var(--numen-motion) var(--numen-easing),
      margin-block-end var(--numen-motion) var(--numen-easing),
      padding-block var(--numen-motion) var(--numen-easing);
  }

  .search-status-enter-active {
    transition-delay: var(--numen-motion-hover), 0ms, 0ms, 0ms;
  }

  .search-results .search-status-enter-from,
  .search-results .search-status-leave-to {
    block-size: 0;
    margin-block-end: 0;
    padding-block: 0;
    opacity: 0;
  }
}
</style>
