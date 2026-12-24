<script setup lang="ts">
/**
 * Shows Plex, notes and chats in the open vault. Note, recording, chat and Sync open over those views.
 * The Plex focus supplies the parent for notes created from search. The opening note supplies the initial focus.
 * When the phone has no identity, sending a message opens Sync and keeps the draft.
 */
import { computed, ref, watch } from 'vue'
import { AlertToast, ScreenSwitch } from '@numen/mobile-ui'
import { useRecentNotes } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import { CHAT_WORDS, ChatPage, getChatRows } from '@/features/agent-chat'
import { FileTextPage } from '@/features/file-text'
import { ProblemRows } from '@/features/problems'
import { VaultSheet } from '@/features/vault-switch'
import { findPageChat, findPageFile, getAgentScreen, getFootPage } from '../../lib/home'
import { LAYERS } from '../../model/screens'
import { useAgentTalk } from '../../model/useAgentTalk'
import { useAndroidBack } from '../../model/useAndroidBack'
import { useNavigationStack, useSettingsStack } from '../../model/useNavigationStack'
import { useNewNote } from '../../model/useNewNote'
import { useNotice } from '../../model/useNotice'
import { useRecordingPage } from '../../model/useRecordingPage'
import { useVaultItems } from '../../model/useVaultItems'
import { useVaultListProblems } from '../../model/useVaultListProblems'
import { useSearch } from '../../model/useSearch'
import HomeFoot from '../HomeFoot/HomeFoot.vue'
import HomeViews from '../HomeViews/HomeViews.vue'
import NotePage from '../NotePage/NotePage.vue'
import type { HomeScreenProps } from './HomeScreen.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<HomeScreenProps>(), { chats: () => [] })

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
const footHeight = ref(0)
const notice = useNotice(props.device.timer)
const problems = useVaultListProblems(
  props.menu,
  isVaultsOpen,
  props.device.storage,
  notice.show,
)
const pages = useNavigationStack()
const audio = useRecordingPage(props.files.text, props.device.timer, pages, notice.show)
const recent = useRecentNotes(props.vault.id, props.device.storage, props.device.timer)
const items = useVaultItems({
  files: props.files,
  notes: props.notes,
  watch: props.watchVault,
  pages,
  onOpenNote: recent.remember,
  onFocus: (path) => emit('focus', path),
  onFailure: notice.show,
})
const search = useSearch(props.files, items.files, props.device.timer, notice.show)
const newNote = useNewNote({
  notes: props.notes,
  files: () => items.files.value,
  search,
  focus: () => props.plexPath || items.openingPath.value,
  onCreated: recent.add,
  onFocus: (path) => emit('focus', path),
  onFailure: notice.show,
})
const { talk, ...agentTalk } = useAgentTalk({
  agent: props.agent,
  history: props.createChatHistory?.(),
  timer: props.device.timer,
  onError: (reason) => notice.show({ title: CHAT_WORDS.chats, reason }),
  openFile: onOpenItem,
  vaultId: props.vault.id,
  chats: props.chats,
  identity: props.identity,
  stack: pages.stack,
  message,
  getScreen: () =>
    getAgentScreen(view.value, pages.stack.top.value, props.plexPath || items.openingPath.value),
  saveNote: items.note.saveEdits,
  leaveNote: items.note.leaving.save,
})

const { goBack } = items.note.leaving
const settingsStack = useSettingsStack(pages.stack, goBack)

const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = computed(() => findPageChat(talk.chats.value, pages.shown.value))
const chatTarget = computed(() => pages.shown.value?.kind === 'chat' ? pages.shown.value.target : undefined)
const chatRows = computed(() => {
  const archive = talk.archive
  return archive
    ? getChatRows(archive.catalogue.page.value?.chats ?? [], archive.catalogue.order.value.sort)
    : talk.chats.value
})
const footPage = computed(() => getFootPage(pages.stack.top.value, items.note.isEditing.value))

/* --------------------------------- Hooks ---------------------------------- */
useAndroidBack(pages.stack, goBack)
watch(
  () => props.requested,
  (asked) => asked && ('path' in asked ? onOpenItem(asked.path) : newNote.ask()),
)

/* -------------------------------- Handlers -------------------------------- */
function onOpenSettings(page = 'root'): void {
  isVaultsOpen.value = false
  pages.stack.push({ kind: 'sync', page })
}

function onOpenItem(path: string): void {
  search.isSearching.value = false
  items.open(path)
}

function onFindItem(path: string): void {
  search.isSearching.value = false
  items.focus(path)
}
</script>

<template>
  <ScreenSwitch
    :model-value="pages.layer.value"
    class="home-screen"
    :screens="LAYERS"
    :is-swipeable="false"
    :motion="device.isSimpleTabTransition ? 'simple' : 'standard'"
    :inert="isSwitching || undefined"
    :aria-busy="isSwitching"
  >
    <template #views>
      <HomeViews
        v-model="view"
        :files="items.files.value"
        :is-listing="items.isListing.value"
        :recent="recent.recent.value"
        :fresh="recent.fresh.value"
        :query="search.query.value"
        :text-hits="search.textHits.value"
        :is-search-pending="search.isPending.value"
        :downloading="items.downloading.value"
        :new-title="newNote.title.value"
        :chats="chatRows"
        :archive="talk.archive"
        :chat-search="chatSearch"
        :is-simple-transition="device.isSimpleTabTransition"
        @open-item="onOpenItem"
        @drop-item="items.drop"
        @create-note="newNote.create"
        @new-note="newNote.ask"
        @open-chat="agentTalk.openChat"
        @open-target="agentTalk.openTarget"
        @new-chat="agentTalk.newChat"
        @chat-settings="onOpenSettings()"
      >
        <slot name="plex" :show-failure="notice.show" />
      </HomeViews>
    </template>
    <template #page>
      <NotePage
        v-if="noteFile && items.note.editor.value"
        :key="noteFile.path"
        :prose="items.note.editor.value.prose.value"
        :file="noteFile"
        :vault-name="vault.name"
        :files="items.files.value"
        :is-editing="items.note.isEditing.value"
        @update:prose="items.note.editor.value.setProse"
        @open="onOpenItem"
      />
      <FileTextPage
        v-else-if="audio.recording.value"
        :title="audio.recording.value.title"
        :state="audio.fileText.state.value"
        @transcribe="audio.fileText.transcribe"
      />
      <ChatPage
        v-else-if="chat"
        :chat="chat"
        :target="chatTarget"
        :has-earlier="talk.archive?.opened.value?.chat.chatId === chat.id && talk.archive?.opened.value?.hasEarlier"
        :has-later="talk.archive?.opened.value?.chat.chatId === chat.id && talk.archive?.opened.value?.hasLater"
        :has-history="!!talk.archive"
        :files="items.files.value"
        :live="agentTalk.getLive(chat.id)"
        :foot-height="footHeight"
        @open="onOpenItem"
        @follow-chat="agentTalk.follow($event, items.files.value)"
        @earlier="talk.archive?.loadEarlier()"
        @later="talk.archive?.loadLater()"
        @back="goBack"
        @undo="talk.undo"
      />
      <div v-else-if="pages.stack.top.value?.kind === 'sync'" class="home-screen__panel">
        <slot name="sync" :stack="settingsStack" :show-failure="notice.show" />
      </div>
    </template>
  </ScreenSwitch>
  <HomeFoot
    v-if="pages.stack.top.value?.kind !== 'sync'"
    v-model:view="view"
    v-model:query="search.query.value"
    v-model:searching="search.isSearching.value"
    v-model:message="message"
    :inert="isSwitching || undefined"
    :vault="vault"
    :files="items.files.value"
    :text-search="{ hits: search.textHits.value, isPending: search.isPending.value }"
    :downloading="items.downloading.value"
    :answer="talk.card.value"
    :page="footPage"
    :has-chat-history="!!talk.archive"
    :device="device"
    :new-note="newNote.shown.value"
    @open-item="onFindItem"
    @create-note="newNote.start"
    @choose-role="newNote.choose"
    @open-answer="agentTalk.openChat(talk.card.value?.chatId ?? '')"
    @dismiss-answer="talk.dismiss"
    @follow-link="onOpenItem"
    @follow-chat="agentTalk.follow($event, items.files.value)"
    @undo-answer="talk.undo(talk.card.value?.agentRun ?? '')"
    @open-vaults="isVaultsOpen = true"
    @send="agentTalk.send"
    @record="emit('record', $event)"
    @back="goBack"
    @edit="items.note.toggle"
    @resize="footHeight = $event"
  />
  <VaultSheet
    v-model:open="isVaultsOpen"
    :vaults="menu.vaults"
    :identity="identity"
    :open-id="vault.id"
    :usage="menu.usage"
    @opened="emit('vault-opened', $event)"
    @busy="isSwitching = $event"
    @failure="notice.show"
    @sync-read="problems.setSync"
    @open-settings="onOpenSettings"
  >
    <template v-if="problems.worst.value.length > 0" #problems>
      <ProblemRows :problems="problems.worst.value" @open="onOpenSettings" />
    </template>
  </VaultSheet>
  <AlertToast
    :title="notice.failure.value?.title ?? ''"
    :text="notice.failure.value?.reason"
    data-testid="error"
    @dismiss="notice.dismiss"
  />
</template>

<style scoped>
.home-screen {
  position: absolute;
  inset: 0;
}

.home-screen__panel {
  block-size: 100%;
}
</style>
