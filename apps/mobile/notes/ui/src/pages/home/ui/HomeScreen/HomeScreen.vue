<script setup lang="ts">
/**
 * The home screen of the vault the core opened: Plex, the notes and the chats side by side like desktops, a note,
 * a chat or Numen Sync opened over them, and the floating bar at the foot. The plex is the `plex` slot and Numen
 * Sync the `sync` slot, drawn only while its page is open. A file opened becomes the focus, emitted as `focus`; the
 * note the vault opens with is the first. A vault opened from the sheet of vaults is emitted as `vault-opened`. A
 * message is put to `ask`; without one no agent answers, and the message stays in its chat.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { ScreenSwitch, browserKeyboard, browserTimer } from '@numen/mobile-ui'
import type { Vault } from '@/entities/vault'
import { CHAT_WORDS, ChatPage, useChats } from '@/features/agent-chat'
import { VaultSheet } from '@/features/vault-switch'
import { findPageFile, getPageChatId, type NoteLink } from '../../lib/home'
import { LAYERS } from '../../model/screens'
import { useNotice } from '../../model/useNotice'
import { usePage } from '../../model/usePage'
import { useVaultItems } from '../../model/useVaultItems'
import HomeFoot from '../HomeFoot/HomeFoot.vue'
import HomeNotice from '../HomeNotice/HomeNotice.vue'
import HomeViews from '../HomeViews/HomeViews.vue'
import NotePage from '../NotePage/NotePage.vue'
import type { FootPage } from '../HomeFoot/HomeFoot.types'
import type { HomeScreenProps } from './HomeScreen.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<HomeScreenProps>(), {
  ask: () => () => Promise.resolve(null),
  chats: () => [],
  requested: null,
  focusPath: null,
  timer: () => browserTimer,
  keyboard: () => browserKeyboard,
})

const message = defineModel<string>('message', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  focus: [path: string]
  'vault-opened': [vault: Vault]
  record: [step: 'start' | 'stop' | 'cancel']
}>()

/* --------------------------------- State ---------------------------------- */
const view = ref('plex')
const query = ref('')
const isSearching = ref(false)
const isVaultsOpen = ref(false)
const isSwitching = ref(false)
const openingPath = ref('')
const from = computed(() => props.focusPath ?? openingPath.value)
const notice = useNotice(props.timer)
const pages = usePage(props.vault.id)
const items = useVaultItems({
  files: props.files,
  notes: props.notes,
  watch: props.watchVault,
  view,
  pages,
  onFocus: (path) => emit('focus', path),
  onError: notice.show,
})
const talk = useChats(props.chats, props.ask, CHAT_WORDS.now)

const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = computed(() =>
  talk.chats.value.find((one) => one.id === getPageChatId(pages.shown.value)),
)
const chatId = computed(() => getPageChatId(pages.page.value))
const footPage = computed<FootPage>(() => ({
  kind: pages.page.value?.kind ?? 'none',
  isEditing: items.note.isEditing.value,
}))
const answer = computed(() => {
  const turn = talk.answerTurn.value
  return turn ? { text: turn.action || turn.text, canUndo: Boolean(turn.action) } : null
})

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  runInBackground(
    props.notes.getOpeningPath().then((path) => {
      openingPath.value = path ?? ''
    }),
    reportFailure,
  )
})
watch(isSearching, (open) => {
  if (!open) query.value = ''
})
watch(
  () => props.requested,
  (asked) => {
    if (asked) onOpenItem(asked.path)
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  isSearching.value = false
  items.open(path)
}

function onCreateNote(title: string, link: NoteLink | null = null): void {
  isSearching.value = false
  items.create(title, link)
}

/** A search result chosen on the plex becomes its focus; the note does not open over it. */
function onFindItem(path: string): void {
  isSearching.value = false
  items.focus(path)
}

function onOpenChat(id: string): void {
  talk.dismiss()
  talk.remember(id)
  pages.open({ kind: 'chat', id })
}

function onOpenAnswer(): void {
  onOpenChat(talk.answer.value?.chatId ?? '')
}

function onUndoAnswer(): void {
  talk.undo(talk.answer.value?.chatId ?? '', talk.answer.value?.at ?? 0)
}

function onBack(): void {
  items.note.stop()
  pages.back()
}

function onSend(text: string): void {
  talk.send(text, chatId.value)
}
</script>

<template>
  <ScreenSwitch
    :model-value="pages.layer.value"
    class="home-screen"
    :screens="LAYERS"
    :is-swipeable="false"
    :inert="isSwitching || undefined"
    :aria-busy="isSwitching"
  >
    <template #views>
      <HomeViews
        v-model="view"
        :files="items.files.value"
        :recent="pages.recent.value"
        :query="query"
        :downloading="items.downloading.value"
        :chats="talk.chats.value"
        @open-item="onOpenItem"
        @drop-item="items.drop"
        @create-note="onCreateNote($event)"
        @open-chat="onOpenChat"
      >
        <slot name="plex" />
      </HomeViews>
    </template>
    <template #page>
      <NotePage
        v-if="noteFile && items.note.editor.value"
        :prose="items.note.editor.value.prose.value"
        :file="noteFile"
        :vault-name="vault.name"
        :files="items.files.value"
        :is-editing="items.note.isEditing.value"
        @update:prose="items.note.editor.value.setProse"
        @open="onOpenItem"
      />
      <ChatPage
        v-else-if="chat"
        :chat="chat"
        :files="items.files.value"
        @open="onOpenItem"
        @undo="talk.undo(chat.id, $event)"
      />
      <div v-else-if="pages.page.value?.kind === 'sync'" class="home-screen__sync">
        <slot name="sync" />
      </div>
    </template>
  </ScreenSwitch>
  <HomeFoot
    v-model:view="view"
    :inert="isSwitching || undefined"
    v-model:query="query"
    v-model:searching="isSearching"
    v-model:message="message"
    :vault="vault"
    :files="items.files.value"
    :downloading="items.downloading.value"
    :answer="answer"
    :page="footPage"
    :timer="timer"
    :keyboard="keyboard"
    @open-item="onFindItem"
    :from="from"
    @create-note="onCreateNote"
    @open-answer="onOpenAnswer"
    @undo-answer="onUndoAnswer"
    @dismiss-answer="talk.dismiss"
    @open-vaults="isVaultsOpen = true"
    @send="onSend"
    @record="emit('record', $event)"
    @back="onBack"
    @edit="items.note.toggle"
  />
  <VaultSheet
    v-model:open="isVaultsOpen"
    :vaults="vaults"
    :identity="identity"
    :open-id="vault.id"
    @opened="emit('vault-opened', $event)"
    @busy="isSwitching = $event"
    @error="notice.show"
    @open-settings="pages.open({ kind: 'sync' })"
  />
  <HomeNotice :text="notice.text.value" @dismiss="notice.dismiss" />
</template>

<style scoped>
.home-screen {
  position: absolute;
  inset: 0;
}

.home-screen__sync {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}
</style>
