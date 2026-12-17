<script setup lang="ts">
/**
 * The home screen of the vault the core opened: Plex, the notes and the chats side by side like desktops, a note,
 * a chat or Numen Sync opened over them, and the floating bar at the foot. The plex is the `plex` slot and Numen
 * Sync the `sync` slot, drawn only while its page is open. A file opened becomes the focus, emitted as `focus`; the
 * note the vault opens with is the first. A note made from a search on the plex is linked to `plexPath`, the note
 * the plex says it shows, or to the note the vault opens with until the plex says one. A vault opened from the sheet
 * of vaults is emitted as `vault-opened`. A message is put to `ask`; without one no agent answers, and the message
 * stays in its chat. A search finds the files by their title, then by their text.
 */
import { computed, ref, watch } from 'vue'
import { ScreenSwitch } from '@numen/mobile-ui'
import { useRecentNotes } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import { CHAT_WORDS, ChatPage, useChats } from '@/features/agent-chat'
import { VaultSheet } from '@/features/vault-switch'
import { findPageChat, findPageFile, getPageChatId } from '../../lib/home'
import { LAYERS } from '../../model/screens'
import { useNewNote } from '../../model/useNewNote'
import { useNotice } from '../../model/useNotice'
import { usePage } from '../../model/usePage'
import { useVaultItems } from '../../model/useVaultItems'
import { useSearch } from '../../model/useSearch'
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
  plexPath: null,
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
const isVaultsOpen = ref(false)
const isSwitching = ref(false)
const notice = useNotice(props.device.timer)
const search = useSearch(props.textSearch, props.device.timer, notice.show)
const pages = usePage()
const recent = useRecentNotes(props.vault.id, props.device.storage, props.device.timer)
const items = useVaultItems({
  files: props.files,
  notes: props.notes,
  watch: props.watchVault,
  view,
  pages,
  onOpenNote: recent.remember,
  onFocus: (path) => emit('focus', path),
  onError: notice.show,
})
const newNote = useNewNote({
  notes: props.notes,
  files: () => items.files.value,
  search,
  focus: () => props.plexPath || items.openingPath.value,
  onCreated: recent.add,
  onFocus: (path) => emit('focus', path),
  onError: notice.show,
})
const talk = useChats(props.chats, props.ask, CHAT_WORDS.now)

const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = computed(() => findPageChat(talk.chats.value, pages.shown.value))
const footPage = computed<FootPage>(() => ({
  kind: pages.page.value?.kind ?? 'none',
  isEditing: items.note.isEditing.value,
}))
const answer = computed(() => {
  const turn = talk.answerTurn.value
  return turn ? { text: turn.action || turn.text, canUndo: Boolean(turn.action) } : null
})

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => props.requested,
  (asked) => {
    if (asked) onOpenItem(asked.path)
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  search.isSearching.value = false
  items.open(path)
}

function onFindItem(path: string): void {
  search.isSearching.value = false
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
  talk.send(text, getPageChatId(pages.page.value))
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
        :recent="recent.recent.value"
        :fresh="recent.fresh.value"
        :query="search.query.value"
        :text-paths="search.textPaths.value"
        :downloading="items.downloading.value"
        :new-title="newNote.title.value"
        :chats="talk.chats.value"
        @open-item="onOpenItem"
        @drop-item="items.drop"
        @create-note="newNote.create"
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
    v-model:query="search.query.value"
    v-model:searching="search.isSearching.value"
    v-model:message="message"
    :inert="isSwitching || undefined"
    :vault="vault"
    :files="items.files.value"
    :text-paths="search.textPaths.value"
    :downloading="items.downloading.value"
    :answer="answer"
    :page="footPage"
    :timer="device.timer"
    :keyboard="device.keyboard"
    :new-note="newNote.shown.value"
    @open-item="onFindItem"
    @create-note="newNote.start"
    @choose-role="newNote.choose"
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
