<script setup lang="ts">
/**
 * The foot of the home screen: the floating bar, and above it the files a search on the plex finds or the answer
 * the agent gave outside its chat. The avatar of the vault opens the vaults; on a page the bar offers Back, and Edit
 * or Done for a note.
 */
import { computed } from 'vue'
import { AnswerCard, FloatingBar } from '@numen/mobile-ui'
import { getVaultAvatar } from '@/entities/vault'
import { CHAT_WORDS } from '@/features/agent-chat'
import { VIEWS } from '../../model/screens'
import { getBarWords, WORDS } from '../../words'
import PageButtons from '../PageButtons/PageButtons.vue'
import SearchResults from '../SearchResults/SearchResults.vue'
import type { NoteLink } from '../../lib/home'
import type { HomeFootProps } from './HomeFoot.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<HomeFootProps>()

const view = defineModel<string>('view', { default: 'plex' })
const query = defineModel<string>('query', { default: '' })
const isSearching = defineModel<boolean>('searching', { default: false })
const message = defineModel<string>('message', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'open-item': [path: string]
  'create-note': [title: string, link: NoteLink | null]
  'open-answer': []
  'undo-answer': []
  'dismiss-answer': []
  'open-vaults': []
  send: [text: string]
  record: [step: 'start' | 'stop' | 'cancel']
  back: []
  edit: []
}>()

/* --------------------------------- State ---------------------------------- */
const words = computed(() => getBarWords(props.vault.name))
const avatar = computed(() => ({
  ...getVaultAvatar(props.vault.id, props.vault.name),
  label: `${props.vault.name}, ${WORDS.switchVault}`,
}))
const isPlexSearch = computed(
  () => view.value === 'plex' && isSearching.value && query.value.trim() !== '',
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  emit('open-item', path)
}

function onSend(text: string): void {
  emit('send', text)
}

function onRecord(step: 'start' | 'stop' | 'cancel'): void {
  emit('record', step)
}
</script>

<template>
  <div class="home-foot">
    <Transition name="home-foot-rise">
      <SearchResults
        v-if="isPlexSearch"
        :files="files"
        :query="query"
        :downloading="downloading"
        @open="onOpenItem"
        :from="from"
        @create="(title, link) => emit('create-note', title, link)"
      />
      <AnswerCard
        v-else-if="answer"
        :text="answer.text"
        :action-label="answer.canUndo ? CHAT_WORDS.undo : ''"
        :open-label="CHAT_WORDS.openChat"
        @open="emit('open-answer')"
        @act="emit('undo-answer')"
        @dismiss="emit('dismiss-answer')"
      />
    </Transition>
    <FloatingBar
      v-model:view="view"
      v-model:query="query"
      v-model:searching="isSearching"
      v-model:message="message"
      :views="VIEWS"
      :avatar="avatar"
      :words="words"
      :has-page="page.kind !== 'none'"
      :is-pinned="page.kind === 'chat'"
      :timer="timer"
      :keyboard="keyboard"
      @open-avatar="emit('open-vaults')"
      @send="onSend"
      @record="onRecord"
    >
      <template #page>
        <PageButtons
          :is-note="page.kind === 'note'"
          :is-editing="page.isEditing"
          @back="emit('back')"
          @edit="emit('edit')"
        />
      </template>
    </FloatingBar>
  </div>
</template>

<style scoped>
.home-foot-rise-enter-active,
.home-foot-rise-leave-active {
  transition:
    opacity var(--numen-motion) ease-out,
    transform var(--numen-motion) ease-out;
}

.home-foot-rise-enter-from,
.home-foot-rise-leave-to {
  opacity: 0;
  transform: translateY(0.5rem);
}

@media (prefers-reduced-motion: reduce) {
  .home-foot-rise-enter-active,
  .home-foot-rise-leave-active {
    transition: none;
  }
}

.home-foot {
  position: absolute;
  z-index: 6;
  inset-inline: 0;
  inset-block-end: 0;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding-block-start: 2.5rem;
  background: linear-gradient(transparent, var(--numen-surface) 60%);
  pointer-events: none;
}

.home-foot > * {
  pointer-events: auto;
}

.home-foot > :not(:last-child) {
  margin-inline: 0.75rem;
}
</style>
