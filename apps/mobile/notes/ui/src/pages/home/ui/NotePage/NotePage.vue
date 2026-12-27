<script setup lang="ts">
/**
 * A note opened over the views: its folder at the top and its text below, in the note pane a plugin registered. The
 * text is read until `isEditing`, and a link in it opens the file or the page of the web it leads to. Without the pane
 * the page shows a spinner while the plugins load, and then why there is none.
 */
import { computed, ref } from 'vue'
import { NoticeCard } from '@numen/mobile-ui'
import { usePluginStyles, type NoteTabState } from '@numen/plugin-host'
import { Spinner, reportFailure, runInBackground } from '@numen/ui'
import { findLinkChoices, findLinkTarget } from '../../lib/noteLinks'
import { useEmptyNoteFocus } from '../../model/useEmptyNoteFocus'
import { WORDS } from '../../words'
import type { NotePageProps } from './NotePage.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<NotePageProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; 'open-link': [url: string] }>()

/* --------------------------------- State ---------------------------------- */
const kind = computed(() => props.plugins.kinds.find((one) => one.kind === 'note'))
usePluginStyles(props.plugins.styles, () =>
  kind.value?.pluginId ? [{ pluginId: kind.value.pluginId }] : [],
)
const { attachEditor } = useEmptyNoteFocus(
  () => props.isEditing,
  () => props.editor.prose.value,
)
const state: NoteTabState = {
  path: props.file.path,
  body: computed(() => props.editor.prose.value),
  isLoading: computed(() => props.editor.isReading.value),
  errorMessage: ref(''),
  isReadOnly: computed(() => !props.isEditing),
  wikilinks: {
    search: (query) => Promise.resolve(findLinkChoices(props.files, query)),
    getHeadings: () => Promise.resolve([]),
  },
  updateBody: onUpdateBody,
  save: onSave,
  followLink: onFollow,
  attachEditor,
}

/* -------------------------------- Handlers -------------------------------- */
function onFollow(address: string): void {
  const target = findLinkTarget(address, props.file.folder, props.files)
  if (target?.kind === 'file') emit('open', target.path)
  if (target?.kind === 'web') emit('open-link', target.url)
}

function onUpdateBody(text: string): void {
  props.editor.setProse(text)
}

function onSave(): void {
  runInBackground(props.editor.saveEdits(), reportFailure)
}
</script>

<template>
  <div
    class="note-page"
    data-testid="note-page"
    :data-path="file.path"
    :style="{ '--foot': `${footHeight}px` }"
  >
    <p class="note-page__folder">{{ file.folder || vaultName }}</p>
    <component :is="kind.pane" v-if="kind" class="note-page__text" :state="state" />
    <div v-else class="note-page__empty" :aria-busy="plugins.isLoading">
      <Spinner v-if="plugins.isLoading" class="note-page__spinner" data-testid="note-loading" />
      <NoticeCard
        v-else
        class="note-page__notice"
        :title="WORDS.noEditor"
        :text="plugins.failure"
        data-testid="note-failure"
      />
    </div>
  </div>
</template>

<style scoped>
.note-page {
  position: relative;
  block-size: 100%;
}

/* The text scrolls under the folder and fades out there. */
.note-page__folder {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  margin: 0;
  padding: 3.5rem var(--numen-gutter) 2rem;
  background: linear-gradient(var(--numen-surface) calc(100% - 2rem), transparent);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  pointer-events: none;
}

.note-page__text {
  --editor-lead: 7rem;
  --editor-room-above: 7rem;
  --editor-room-below: calc(max(var(--numen-float-above), var(--foot)) + 2rem);
  --editor-block-gutter: var(--numen-gutter);
  block-size: 100%;
}

.note-page__empty {
  display: grid;
  place-items: center;
  box-sizing: border-box;
  block-size: 100%;
  padding: 1.25rem;
}

.note-page__spinner {
  --spinner-size: 1.75rem;
  --spinner-thickness: 0.1875rem;
}

.note-page__notice {
  margin: 0;
}
</style>
