<script setup lang="ts">
/**
 * A note opened over the views: its folder at the top and its text below, in the note pane a plugin registered. While
 * the heading the text starts with is out of view, or the text has none, the title of the note takes the place of the
 * folder. The text is read until `isEditing`, and a link in it opens the file or the page of the web it leads to.
 * Without the pane the page shows a spinner while the plugins load, and then why there is none.
 */
import { computed, ref, watch } from 'vue'
import { NoticeCard } from '@numen/mobile-ui'
import { usePluginStyles, type NoteTabState } from '@numen/plugin-host'
import { Spinner, reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import { findLinkChoices, findLinkTarget } from '../../lib/noteLinks'
import { useEmptyNoteFocus } from '../../model/useEmptyNoteFocus'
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
const isTitleInView = ref(true)
// The editor is drawn once the first read is done, and stays while the note is read again after Done.
const hasText = ref(false)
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
  updateTitleInView: onUpdateTitleInView,
  attachEditor,
}

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => props.editor.isReading.value,
  (isReading) => {
    if (!isReading) hasText.value = true
  },
  { immediate: true },
)

/* -------------------------------- Handlers -------------------------------- */
function onFollow(address: string): void {
  const target = findLinkTarget(address, props.file.folder, props.files)
  if (target?.kind === 'file') emit('open', target.path)
  if (target?.kind === 'web') emit('open-link', target.url)
}

function onUpdateBody(text: string): void {
  props.editor.setProse(text)
}

function onUpdateTitleInView(isInView: boolean): void {
  isTitleInView.value = isInView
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
    <div class="note-page__head">
      <Transition name="note-page__swap">
        <p v-if="isTitleInView" class="note-page__folder">{{ file.folder || vaultName }}</p>
        <h1 v-else class="note-page__title">{{ file.title }}</h1>
      </Transition>
    </div>
    <template v-if="kind">
      <component :is="kind.pane" v-if="hasText" class="note-page__text" :state="state" />
    </template>
    <div v-else class="note-page__empty" :aria-busy="plugins.isLoading">
      <Spinner v-if="plugins.isLoading" class="note-page__spinner" data-testid="note-loading" />
      <NoticeCard
        v-else
        class="note-page__notice"
        :title="t('home.noEditor')"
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

/* The text scrolls under the head and fades out there. */
.note-page__head {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  display: grid;
  grid-template: 1.5rem / minmax(0, 1fr);
  padding: 3.5rem var(--numen-gutter) 2rem;
  background: linear-gradient(var(--numen-surface) calc(100% - 2rem), transparent);
  pointer-events: none;
}

.note-page__folder,
.note-page__title {
  overflow: hidden;
  grid-area: 1 / 1;
  align-self: center;
  margin: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.note-page__folder {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.note-page__title {
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
}

.note-page__swap-enter-active,
.note-page__swap-leave-active {
  transition: opacity var(--numen-motion) var(--numen-easing);
}

.note-page__swap-enter-from,
.note-page__swap-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .note-page__swap-enter-active,
  .note-page__swap-leave-active {
    transition: none;
  }
}

.note-page__text {
  --editor-lead: 7rem;
  --editor-room-above: 6rem;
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
  --spinner-size: var(--numen-loading-ring);
  --spinner-thickness: var(--numen-loading-ring-line);
}

.note-page__notice {
  margin: 0;
}
</style>
