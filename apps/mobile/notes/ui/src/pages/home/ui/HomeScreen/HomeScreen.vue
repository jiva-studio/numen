<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { AlertToast, ScreenSwitch } from '@numen/mobile-ui'
import { useRecentNotes } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import { ChatActions, ChatPage } from '@/features/agent-chat'
import { FileTextPage } from '@/features/file-text'
import { ProblemRows } from '@/features/problems'
import { VaultSheet, type VaultNaming } from '@/features/vault-switch'
import { t } from '@/shared/lib/t'
import { findPageFile, getAgentScreen, getFootPage } from '../../lib/home'
import { useChatPage } from '../../model/useChatPage'
import { LAYERS } from '../../model/screens'
import { useAgentTalk } from '../../model/useAgentTalk'
import { useAndroidBack } from '../../model/useAndroidBack'
import { useHomePlugins } from '../../model/useHomePlugins'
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
import PluginPage from '../PluginPage/PluginPage.vue'
import SettingsPane from '../SettingsPane/SettingsPane.vue'
import type { HomeScreenProps } from './HomeScreen.types'
import { useNotesView } from './useNotesView'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<HomeScreenProps>()
const message = defineModel<string>('message', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  focus: [path: string]
  'vault-opened': [vault: Vault]
  'vault-renamed': [vault: Vault]
  record: [step: 'start' | 'stop' | 'cancel']
  'open-link': [url: string]
}>()

/* --------------------------------- State ---------------------------------- */
const view = ref('plex')
const isVaultsOpen = ref(false)
const naming = shallowRef<VaultNaming | null>(null)
const isSwitching = ref(false)
const footHeight = ref(0)
const notice = useNotice(props.device.timer, () => props.device.dictationError)
const problems = useVaultListProblems(props.menu, isVaultsOpen, props.device.storage, notice.show)
const pages = useNavigationStack()
const audio = useRecordingPage(props.files.text, props.device.timer, pages, notice.show)
const recent = useRecentNotes(props.vault.id, props.device.storage, props.device.timer)
const items = useVaultItems({
  files: props.files,
  notes: props.notes,
  timer: props.device.timer,
  watch: props.watchVault,
  pages,
  onOpenNote: recent.remember,
  onFocus: (path) => emit('focus', path),
  onFailure: notice.show,
})
const search = useSearch(props.files, { ...items, view }, props.device.timer, notice.show)
const { openItem, focusItem } = search
const newNote = useNewNote({
  notes: props.notes,
  files: () => items.files.value,
  search,
  focus: () => props.plexPath || items.openingPath.value,
  onCreated: recent.add,
  onFocus: (path) => emit('focus', path),
  onFailure: notice.show,
})
const notesView = useNotesView(items, recent, search, newNote)
const { talk, ...agentTalk } = useAgentTalk({
  agent: props.agent,
  timer: props.device.timer,
  storage: props.device.storage,
  onError: (reason) => notice.show({ title: t('chat.chats'), reason }),
  openFile: openItem,
  onChatsChanged: search.askAgain,
  vaultId: props.vault.id,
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
const chat = useChatPage(talk, pages.shown)
const footPage = computed(() => getFootPage(pages.stack.top.value, items.note.isEditing.value))

/* --------------------------------- Hooks ---------------------------------- */
useAndroidBack(pages.stack, goBack)
const plugged = useHomePlugins(props, pages, { open: openItem, createNote: newNote.ask })

/* -------------------------------- Handlers -------------------------------- */
function onOpenSettings(page = 'root'): void {
  isVaultsOpen.value = false
  pages.stack.push({ kind: 'sync', page })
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
        :notes="{ ...notesView, footHeight, recentActions: plugged.recentActions.value }"
        :chats="agentTalk.list.value"
        :is-simple-transition="device.isSimpleTabTransition"
        @open-item="openItem"
        @drop-item="items.drop"
        @create-note="newNote.create"
        @new-note="newNote.ask"
        @open-chat="agentTalk.openChat"
        @open-target="agentTalk.openTarget"
        @search-scope="search.scope.value = $event"
        @search-scroll="search.scrollTop.value = $event"
        @new-chat="agentTalk.newChat"
        @chat-options="agentTalk.list.value.sheets.isOptionsOpen = true"
        @chat-menu="agentTalk.list.value.sheets.row = $event"
      >
        <slot name="plex" :show-failure="notice.show" />
      </HomeViews>
    </template>
    <template #page>
      <NotePage
        v-if="noteFile && items.note.editor.value"
        :key="noteFile.path"
        :file="noteFile"
        :vault-name="vault.name"
        :files="items.files.value"
        :editor="items.note.editor.value"
        :is-editing="items.note.isEditing.value"
        :plugins="plugins"
        :foot-height="footHeight"
        @open="openItem"
        @open-link="emit('open-link', $event)"
      />
      <FileTextPage
        v-else-if="audio.recording.value"
        :title="audio.recording.value.title"
        :state="audio.fileText.state.value"
        @transcribe="audio.fileText.transcribe"
      />
      <ChatPage
        v-else-if="chat"
        :key="chat.chat.id"
        v-bind="chat"
        :files="items.files.value"
        :live="agentTalk.getLive(chat.chat.id)"
        :foot-height="footHeight"
        @open="openItem"
        @follow-chat="agentTalk.follow($event, items.files.value)"
        @target="agentTalk.openTarget"
        @earlier="talk.archive.loadEarlier()"
        @later="talk.archive.loadLater()"
        @undo="talk.undo"
      />
      <PluginPage v-else-if="pages.shown.value?.kind === 'tab'" :page="plugged.page.value" />
      <SettingsPane v-else :is-open="pages.stack.top.value?.kind === 'sync'">
        <slot name="sync" :stack="settingsStack" :show-failure="notice.show" />
      </SettingsPane>
    </template>
  </ScreenSwitch>
  <Transition name="home-screen-foot" @before-leave="$event.toggleAttribute('inert', true)">
    <HomeFoot
      v-if="pages.stack.top.value?.kind !== 'sync'"
      v-model:view="view"
      v-model:query="search.query.value"
      v-model:searching="search.isSearching.value"
      v-model:message="message"
      v-model:naming="naming"
      :inert="isSwitching || undefined"
      :vault="vault"
      :files="items.files.value"
      :text-search="{ ...search.textSearch.value, downloading: items.downloading.value }"
      :answer="talk.card.value"
      :page="footPage"
      :device="device"
      :new-note="newNote.shown.value"
      @open-item="focusItem"
      @create-note="newNote.start"
      @choose-role="newNote.choose"
      @open-answer="agentTalk.openChat(talk.card.value?.chatId ?? '')"
      @dismiss-answer="talk.dismiss"
      @follow-link="openItem"
      @follow-chat="agentTalk.follow($event, items.files.value)"
      @search-target="agentTalk.openTarget"
      @search-scope="search.scope.value = $event"
      @search-scroll="search.scrollTop.value = $event"
      @undo-answer="talk.undo(talk.card.value?.agentRun ?? '')"
      @open-vaults="isVaultsOpen = true"
      @send="agentTalk.send"
      @record="emit('record', $event)"
      @back="goBack"
      @edit="items.note.toggle"
      @resize="footHeight = $event"
    />
  </Transition>
  <VaultSheet
    v-model:open="isVaultsOpen"
    :menu="menu"
    :identity="identity"
    :open-id="vault.id"
    @opened="emit('vault-opened', $event)"
    @renamed="emit('vault-renamed', $event)"
    @name="naming = $event"
    @busy="isSwitching = $event"
    @failure="notice.show"
    @sync-read="problems.setSync"
    @open-settings="onOpenSettings"
  >
    <template v-if="problems.worst.value.length > 0" #problems>
      <ProblemRows :problems="problems.worst.value" @open="onOpenSettings" />
    </template>
  </VaultSheet>
  <ChatActions
    v-model:options-open="agentTalk.list.value.sheets.isOptionsOpen"
    :row="agentTalk.list.value.sheets.row"
    :archive="talk.archive"
    @close="agentTalk.list.value.sheets.row = undefined"
    @settings="onOpenSettings('chat-history')"
    @failure="notice.show"
  />
  <AlertToast
    :title="notice.failure.value?.title ?? ''"
    :text="notice.failure.value?.reason"
    data-testid="error"
    @dismiss="notice.dismiss"
  />
</template>

<style scoped src="./HomeScreen.css"></style>
