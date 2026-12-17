<script setup lang="ts">
/**
 * The home screen of a vault: Plex, the notes and the chats side by side like desktops, a note or a chat opened
 * over them, and the floating bar at the foot. A message sent from the views is answered in a card above the bar,
 * which opens its chat; on a chat page the message field stays open. The avatar opens the sheet of vaults.
 */
import { computed, ref, watch } from 'vue'
import {
  AnswerCard,
  ChoiceSheet,
  FloatingBar,
  ScreenSwitch,
  browserKeyboard,
  browserTimer,
} from '@numen/mobile-ui'
import { useChats } from '../../model/useChats'
import { useNoteEdits } from '../../model/useNoteEdits'
import { LAYERS, VIEWS } from '../../model/screens'
import { usePage } from '../../model/usePage'
import { getBarWords, WORDS } from '../../words'
import ChatPage from '../ChatPage/ChatPage.vue'
import HomeViews from '../HomeViews/HomeViews.vue'
import NotePage from '../NotePage/NotePage.vue'
import PageButtons from '../PageButtons/PageButtons.vue'
import SearchResults from '../SearchResults/SearchResults.vue'
import type { HomeScreenProps } from './HomeScreen.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<HomeScreenProps>(), {
  requested: null,
  timer: () => browserTimer,
  keyboard: () => browserKeyboard,
})

const message = defineModel<string>('message', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  focus: [path: string]
  'choose-vault': [id: string]
  record: [step: 'start' | 'stop' | 'cancel']
}>()

/* --------------------------------- State ---------------------------------- */
const view = ref('plex')
const query = ref('')
const isSearching = ref(false)
const isComposing = ref(false)
const isVaultsOpen = ref(false)
const pages = usePage()
const edits = useNoteEdits()
const talk = useChats(props.chats, props.ask, WORDS.now)

const words = computed(() => getBarWords(props.vault.name))
const avatar = computed(() => ({
  ...props.vault,
  label: `${props.vault.name}, ${WORDS.switchVault}`,
}))
const note = computed(() => findNote(pages.shown.value))
const chat = computed(() => findChat(pages.shown.value))
const chatId = computed(() => (pages.page.value?.kind === 'chat' ? pages.page.value.id : null))
const isPlexSearch = computed(
  () => view.value === 'plex' && isSearching.value && query.value.trim() !== '',
)

watch(
  () => props.requested,
  (asked) => {
    if (asked) onOpenItem(asked.path)
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  const item = props.vault.items.find((one) => one.path === path)
  if (!item) return
  emit('focus', path)
  isSearching.value = false
  edits.stop()
  if (item.kind === 'text') pages.open({ kind: 'note', path })
  else view.value = 'plex'
}

function onOpenChat(id: string): void {
  talk.dismiss()
  talk.remember(id)
  pages.open({ kind: 'chat', id })
}

function onSend(text: string): void {
  talk.send(text, chatId.value)
}

/* -------------------------------- Helpers --------------------------------- */
function findNote(shown: typeof pages.shown.value) {
  return shown?.kind === 'note'
    ? (props.vault.items.find((one) => one.path === shown.path) ?? null)
    : null
}

function findChat(shown: typeof pages.shown.value) {
  return shown?.kind === 'chat'
    ? (talk.chats.value.find((one) => one.id === shown.id) ?? null)
    : null
}
</script>

<template>
  <ScreenSwitch
    :model-value="pages.layer.value"
    class="home-screen"
    :screens="LAYERS"
    :is-swipeable="false"
  >
    <template #views>
      <HomeViews
        v-model="view"
        :vault="vault"
        :recent="pages.recent.value"
        :query="query"
        :chats="talk.chats.value"
        @open-item="onOpenItem"
        @open-chat="onOpenChat"
      >
        <slot name="plex" />
      </HomeViews>
    </template>
    <template #page>
      <NotePage
        v-if="note"
        v-model:draft="edits.draft.value"
        :item="note"
        :vault="vault"
        :body="edits.getBody(note.path, note.body ?? '')"
        :is-editing="edits.isEditing.value"
        @open="onOpenItem"
      />
      <ChatPage
        v-else-if="chat"
        :chat="chat"
        :vault="vault"
        @open="onOpenItem"
        @undo="talk.undo(chat.id, $event)"
      />
    </template>
  </ScreenSwitch>
  <div class="home-screen__foot">
    <SearchResults v-if="isPlexSearch" :vault="vault" :query="query" @open="onOpenItem" />
    <AnswerCard
      v-else-if="talk.answerTurn.value"
      :text="talk.answerTurn.value.action || talk.answerTurn.value.text"
      :action-label="talk.answerTurn.value.action ? WORDS.undo : ''"
      :open-label="WORDS.openChat"
      @open="onOpenChat(talk.answer.value?.chatId ?? '')"
      @act="talk.undo(talk.answer.value?.chatId ?? '', talk.answer.value?.at ?? 0)"
      @dismiss="talk.dismiss"
    />
    <FloatingBar
      v-model:view="view"
      v-model:query="query"
      v-model:searching="isSearching"
      v-model:message="message"
      v-model:composing="isComposing"
      :views="VIEWS"
      :avatar="avatar"
      :words="words"
      :has-page="pages.page.value !== null"
      :is-pinned="chatId !== null"
      :timer="timer"
      :keyboard="keyboard"
      @open-avatar="isVaultsOpen = true"
      @send="onSend"
      @record="emit('record', $event)"
    >
      <template #page>
        <PageButtons
          :is-note="pages.page.value?.kind === 'note'"
          :is-editing="edits.isEditing.value"
          @back="pages.back"
          @edit="note && edits.toggle(note.path, note.body ?? '')"
        />
      </template>
    </FloatingBar>
  </div>
  <ChoiceSheet
    v-model:open="isVaultsOpen"
    :title="WORDS.vaults"
    :sections="vaults"
    :action-label="WORDS.newVault"
    :current-label="WORDS.currentVault"
    :away-label="WORDS.awayVault"
    @choose="emit('choose-vault', $event)"
  />
</template>

<style scoped>
.home-screen {
  position: absolute;
  inset: 0;
}

.home-screen__foot {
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

.home-screen__foot > * {
  pointer-events: auto;
}

.home-screen__foot > :not(:last-child) {
  margin-inline: 0.75rem;
}
</style>
