<script setup lang="ts">
/**
 * Native Plex-style thought creation combobox: the input and its options in one frame.
 */
import { computed, ref, useTemplateRef, watch } from 'vue'
import { SearchableList, type ListItem } from '@numen/ui'
import { useQuickLinkPosition } from '../model/useQuickLinkPosition'
import { useSearchResults } from '../model/useSearchResults'
import { WORDS as words } from '../words'
import type { PlexRelation } from '../lib/plexGraph'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  at: { readonly x: number; readonly y: number }
  relation: PlexRelation
  search: (query: string) => Promise<readonly { path: string; title: string }[]>
}>()

const emit = defineEmits<{
  (event: 'select-note', path: string): void
  (event: 'create-note', title: string): void
  (event: 'dismiss'): void
}>()

/* --------------------------------- State ---------------------------------- */
const query = ref('')
const { results, isLoading, setQuery } = useSearchResults(() => props.search)

/** The notes found, each named by its path and written by its title. */
const items = computed<readonly ListItem[]>(() =>
  results.value.map((note) => ({ id: note.path, text: note.title || note.path })),
)

const popover = useTemplateRef<HTMLElement>('popover')
const frame = useTemplateRef<InstanceType<typeof SearchableList>>('frame')
const position = useQuickLinkPosition({
  popover,
  getFrame: () => frame.value?.$el,
  getAnchor: () => props.at,
})

const positionStyle = computed(() => ({
  left: `${Math.round(position.value.x)}px`,
  top: `${Math.round(position.value.y)}px`,
  '--relation-color': `var(--numen-relation-${props.relation}, var(--numen-accent))`,
}))

/* --------------------------------- Hooks ---------------------------------- */
watch(query, (text) => setQuery(text))
</script>

<template>
  <div
    ref="popover"
    class="plex-quick-link"
    :class="`plex-quick-link--${relation}`"
    :style="positionStyle"
    role="dialog"
    :aria-label="words.newThought"
  >
    <SearchableList
      ref="frame"
      v-model:query="query"
      class="plex-quick-link__frame"
      :items="items"
      :words="{ label: words.quickLinkLabel, placeholder: words.quickLinkPlaceholder }"
      :is-filtered="false"
      :is-pending="isLoading"
      has-action
      is-query-required
      @select="(path) => emit('select-note', path)"
      @act="(title) => emit('create-note', title)"
      @close="emit('dismiss')"
    >
      <template #action="{ query: typed }">{{ words.createNote(typed) }}</template>
    </SearchableList>
  </div>
</template>

<style scoped>
.plex-quick-link {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inline-size: 0;
  block-size: 0;
  pointer-events: auto;
  font-family: var(--numen-font-sans);
  --plex-quick-link-width: 14rem;
}

/* The frame is centered on the point of the popover by the middle of its search line. */
.plex-quick-link :deep(.plex-quick-link__frame) {
  position: absolute;
  margin-inline-start: calc(var(--plex-quick-link-width) / -2);
  margin-block-start: calc(var(--numen-action-size) / -2);
  inline-size: var(--plex-quick-link-width);
}

/* The frame takes the color of the relation it makes. */
.plex-quick-link :deep(.plex-quick-link__frame) {
  border-color: var(--relation-color);
}
</style>
