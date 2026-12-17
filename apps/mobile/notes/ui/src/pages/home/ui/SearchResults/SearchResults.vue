<script setup lang="ts">
/**
 * The files whose title holds the query, in a card above the bar, for a view that lists none itself, and a row that
 * makes a note called after the query, emitted as `create`, unless a file already has that title. With a focus `from`,
 * that row turns the card into a choice of what the new note is to the focus: its parent, its child or a jump.
 */
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowLeft, ArrowUp } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { NoteRole } from '@/entities/note'
import { findItems, getItemMeta, getNewTitle, type NoteLink } from '../../lib/home'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  files: readonly VaultFile[]
  query: string
  downloading: string
  from?: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; create: [title: string, link: NoteLink | null] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RESULT_COUNT = 6
const ROLES = [
  { role: 'parent', icon: ArrowUp, label: WORDS.asParent },
  { role: 'child', icon: ArrowDown, label: WORDS.asChild },
  { role: 'jump', icon: ArrowLeft, label: WORDS.asJump },
] as const

const found = computed(() => findItems(props.files, props.query).slice(0, RESULT_COUNT))
const newTitle = computed(() => getNewTitle(props.files, props.query))
const isChoosing = ref(false)

/* ---------------------------------- Hooks --------------------------------- */
watch(
  () => props.query,
  () => {
    isChoosing.value = false
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onCreate(): void {
  if (props.from) isChoosing.value = true
  else emit('create', newTitle.value, null)
}

function onChoose(role: NoteRole): void {
  emit('create', newTitle.value, props.from ? { from: props.from, role } : null)
}
</script>

<template>
  <Transition name="search-results-rise" mode="out-in">
    <section
      v-if="!isChoosing"
      key="found"
      class="search-results card-numen"
      :aria-label="WORDS.results"
    >
      <ListRow
        v-for="item in found"
        :key="item.path"
        :title="item.title"
        :meta="getItemMeta(item, MARKS, item.path === downloading)"
        :kind="item.kind"
        :is-absent="item.isAbsent"
        :absent-label="WORDS.absent"
        @open="onOpen(item.path)"
      />
      <ListRow
        v-if="newTitle"
        :title="`${WORDS.createNote} “${newTitle}”`"
        kind="create"
        :absent-label="WORDS.absent"
        data-testid="create-note"
        @open="onCreate"
      />
      <p v-if="found.length === 0 && !newTitle" class="search-results__none">{{ WORDS.noMatch }}</p>
    </section>
    <section
      v-else
      key="link"
      class="search-results card-numen"
      :aria-label="`${WORDS.newNote} “${newTitle}”`"
    >
      <ListRow
        v-for="one in ROLES"
        :key="one.role"
        :title="one.label"
        :icon="one.icon"
        :absent-label="WORDS.absent"
        :data-testid="`create-${one.role}`"
        @open="onChoose(one.role)"
      />
    </section>
  </Transition>
</template>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  overflow-y: auto;
  padding: var(--numen-sheet-inset);
}

.search-results__none {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  margin: 0;
  padding: 0.5rem 0.75rem 0.5rem calc(0.75rem + var(--numen-sheet-lead) + 0.75rem);
  color: var(--numen-hushed);
}

.search-results-rise-enter-active,
.search-results-rise-leave-active {
  transition:
    opacity var(--numen-motion) ease-out,
    transform var(--numen-motion) ease-out;
}

.search-results-rise-enter-from,
.search-results-rise-leave-to {
  opacity: 0;
  transform: translateY(0.5rem);
}

@media (prefers-reduced-motion: reduce) {
  .search-results-rise-enter-active,
  .search-results-rise-leave-active {
    transition: none;
  }
}
</style>
