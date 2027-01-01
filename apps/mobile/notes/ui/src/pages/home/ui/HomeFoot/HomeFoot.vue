<script setup lang="ts">
/**
 * The foot of the home screen: the floating bar, and above it one card: the question for the permission to send data to
 * AI companies, which closes the keyboard, the files a search on the plex finds with the button that makes the new note,
 * the choice of what that note is to the focus while the new note waits for it, or the answer the agent gave outside its
 * chat, with a button for each of its actions and OK after them. The avatar of the vault opens the vaults; on a page the bar offers Back, and Edit or Done for a note; a chat has Back in the message field.
 * `resize` gives the height of the foot in pixels.
 */
import { computed, useTemplateRef, watch } from 'vue'
import { useWholeViewport } from '@numen/ui'
import { FloatingBar, RiseTransition, type AgentTap } from '@numen/mobile-ui'
import { AiPermissionCard } from '@/entities/ai-permission'
import type { NoteRole } from '@/entities/note'
import type { SearchScope } from '@/entities/file'
import { ChatAnswer, type ChatTarget } from '@/features/agent-chat'
import { getVaultAvatar } from '@/entities/vault'
import { NoteRoleChoice } from '@/features/note-create'
import { t } from '@/shared/lib/t'
import { getBarWords } from '../../lib/barWords'
import { VIEWS } from '../../model/screens'
import ChatBack from '../ChatBack/ChatBack.vue'
import PageButtons from '../PageButtons/PageButtons.vue'
import SearchResults from '../SearchResults/SearchResults.vue'
import type { HomeFootProps } from './HomeFoot.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<HomeFootProps>()

const view = defineModel<string>('view', { default: 'plex' })
const query = defineModel<string>('query', { default: '' })
const isSearching = defineModel<boolean>('searching', { default: false })
const message = defineModel<string>('message', { default: '' })
const isComposing = defineModel<boolean>('composing', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'open-item': [path: string]
  'create-note': []
  'choose-role': [role: NoteRole]
  'open-answer': []
  'follow-link': [path: string]
  'follow-chat': [href: string]
  'search-target': [target: ChatTarget]
  'search-scope': [scope: SearchScope]
  'search-scroll': [offset: number]
  'dismiss-answer': []
  'undo-answer': []
  'open-vaults': []
  send: [text: string]
  record: [step: 'start' | 'stop' | 'cancel']
  locked: [tap: AgentTap]
  'allow-ai': []
  'refuse-ai': []
  'open-policy': []
  back: []
  edit: []
  resize: [height: number]
}>()

/* --------------------------------- State ---------------------------------- */
const foot = useTemplateRef<HTMLElement>('foot')
const { viewport } = useWholeViewport(foot)
const words = computed(() =>
  getBarWords({
    vault: props.vault.name,
    view: view.value,
    page: props.page.kind,
    isNaming: props.textSearch.newNote.isNaming,
    isAiOff: props.permission.lock === 'all',
  }),
)
const avatar = computed(() => ({
  ...getVaultAvatar(props.vault.id, props.vault.name),
  label: t('home.switchVault', { vault: props.vault.name }),
}))
const isPlexSearch = computed(
  () =>
    view.value === 'plex' &&
    props.page.kind === 'none' &&
    isSearching.value &&
    query.value.trim() !== '',
)

/* --------------------------------- Hooks ---------------------------------- */
watch(viewport, ({ height }) => emit('resize', height))
watch(
  () => props.permission.isAsking,
  (isAsking) => {
    const focused = foot.value?.ownerDocument.activeElement
    if (isAsking && focused instanceof HTMLElement) focused.blur()
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onLeaveMessage(): void {
  isComposing.value = false
}

function onChooseView(id: string): void {
  if (id === 'chats' && props.answer) {
    emit('open-answer')
    return
  }
  if (props.page.kind !== 'none') emit('back')
  view.value = id
}
</script>

<template>
  <div ref="foot" class="home-foot">
    <div
      v-if="isComposing && page.kind !== 'chat'"
      class="home-foot__veil"
      @click="onLeaveMessage"
    />
    <RiseTransition mode="out-in">
      <AiPermissionCard
        v-if="permission.isAsking"
        key="permission"
        :receiver="permission.receiver"
        :has-microphone-prompt="permission.hasMicrophonePrompt"
        @allow="emit('allow-ai')"
        @refuse="emit('refuse-ai')"
        @open-policy="emit('open-policy')"
      />
      <NoteRoleChoice
        v-else-if="isPlexSearch && textSearch.newNote.isChoosing"
        key="roles"
        :title="textSearch.newNote.title"
        :linked-title="textSearch.newNote.linkedTitle"
        @choose="emit('choose-role', $event)"
      />
      <SearchResults
        v-else-if="isPlexSearch"
        key="found"
        :files="files"
        :query="query"
        :text-hits="textSearch.hits"
        :groups="textSearch.groups"
        :is-search-pending="textSearch.isPending"
        :downloading="textSearch.downloading"
        :new-title="textSearch.newNote.title"
        @open="emit('open-item', $event)"
        @create="emit('create-note')"
        @scope="emit('search-scope', $event)"
        @target="emit('search-target', $event)"
        @scroll="emit('search-scroll', $event)"
      />
      <ChatAnswer
        v-else-if="answer"
        :key="answer.chatId"
        :answer="answer"
        :files="files"
        @follow-link="emit('follow-link', $event)"
        @follow-chat="emit('follow-chat', $event)"
        @dismiss="emit('dismiss-answer')"
        @undo="emit('undo-answer')"
      />
    </RiseTransition>
    <div class="home-foot__fade" aria-hidden="true" />
    <FloatingBar
      class="home-foot__bar"
      :view="view"
      @choose-view="onChooseView"
      v-model:query="query"
      v-model:searching="isSearching"
      v-model:message="message"
      v-model:composing="isComposing"
      :views="VIEWS"
      :avatar="avatar"
      :words="words"
      :has-page="page.kind !== 'none' && (!answer || page.kind === 'chat')"
      :is-pinned="page.kind === 'chat'"
      :agent-lock="permission.lock"
      :device="device"
      @open-avatar="emit('open-vaults')"
      @send="emit('send', $event)"
      @record="emit('record', $event)"
      @locked="emit('locked', $event)"
    >
      <template v-if="page.kind === 'chat'" #lead>
        <ChatBack @click="emit('back')" />
      </template>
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
.home-foot {
  position: absolute;
  z-index: 6;
  inset-inline: 0;
  inset-block-end: 0;
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  grid-template-columns: minmax(0, 1fr);
  box-sizing: border-box;
  max-block-size: calc(100% - 1.5rem);
  pointer-events: none;
}

.home-foot__fade,
.home-foot__bar {
  grid-area: 2 / 1;
}

.home-foot__fade {
  background: linear-gradient(transparent, var(--numen-surface) var(--numen-float-fade));
}

.home-foot__bar {
  margin-block-start: var(--numen-float-fade);
  pointer-events: auto;
}

.home-foot > :not(.home-foot__fade, .home-foot__bar) {
  min-block-size: 0;
  margin-inline: 0.75rem;
  pointer-events: auto;
}

/* Covers the screen under the card and the bar: a tap there only closes the message. */
.home-foot > .home-foot__veil {
  position: absolute;
  z-index: -1;
  inset-inline: 0;
  inset-block-end: 0;
  block-size: 100dvh;
  margin: 0;
}
</style>
