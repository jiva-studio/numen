<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertToast, ScreenSwitch } from '@numen/mobile-ui'
import type { Vault } from '@/entities/vault'
import { useAiPermission } from '@/features/ai-permission'
import { ChatActions, ChatPage, useNotePaths, useReplyIcons } from '@/features/agent-chat'
import { FeedbackSheet, useFeedback } from '@/features/feedback'
import { FileTextPage } from '@/features/file-text'
import { ProblemRows } from '@/features/problems'
import { VaultSheet } from '@/features/vault-switch'
import { t } from '@/shared/lib/t'
import { findPageFile, getAgentScreen, getFootPage, getPageChatId, getPlace } from '../../lib/home'
import { useChatPage } from '../../model/useChatPage'
import { LAYERS } from '../../model/screens'
import { useAgentTalk } from '../../model/useAgentTalk'
import { useAndroidBack } from '../../model/useAndroidBack'
import { useHomePlugins } from '../../model/useHomePlugins'
import { useNavigationStack, useSettingsStack } from '../../model/useNavigationStack'
import { useNotice } from '../../model/useNotice'
import { useRecordingPage } from '../../model/useRecordingPage'
import { useVaultListProblems } from '../../model/useVaultListProblems'
import HomeFoot from '../HomeFoot/HomeFoot.vue'
import HomeViews from '../HomeViews/HomeViews.vue'
import NotePage from '../NotePage/NotePage.vue'
import PluginPage from '../PluginPage/PluginPage.vue'
import SettingsPane from '../SettingsPane/SettingsPane.vue'
import type { HomeScreenProps } from './HomeScreen.types'
import { useHomeNotes } from './useHomeNotes'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<HomeScreenProps>()
const message = defineModel<string>('message', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  focus: [path: string]
  'vault-opened': [vault: Vault]
  record: [step: 'start' | 'stop' | 'cancel']
  'open-link': [url: string]
}>()

/* --------------------------------- State ---------------------------------- */
const view = ref('plex')
const isVaultsOpen = ref(false)
const isSwitching = ref(false)
const isComposing = ref(false)
const footHeight = ref(0)
const notice = useNotice(props.device.timer, () => props.device.dictationError)
const problems = useVaultListProblems(props.menu, isVaultsOpen, props.device.storage, notice.show)
const pages = useNavigationStack()
const audio = useRecordingPage(props, pages, notice.show)
const { items, search, footSearch, newNote, notesView } = useHomeNotes(props, pages, view, {
  onFocus: (path) => emit('focus', path),
  onFailure: notice.show,
})
const { openItem, focusItem } = search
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
const permission = useAiPermission({
  api: props.agent.permission,
  message,
  isComposing,
  getPlace: () => isVaultsOpen.value ? 'vaults' : getPlace(view.value, pages.stack.top.value),
  isFieldPinned: () => pages.stack.top.value?.kind === 'chat',
  getRefusedDictation: () => props.device.refusedDictation,
  isMicrophoneUndecided: props.device.isMicrophoneUndecided,
  getModel: agentTalk.getModel,
  send: agentTalk.send,
  startDictation: () => emit('record', 'start'),
  stopAnswers: talk.answers.stop,
  onFailure: notice.show,
})
const notePaths = useNotePaths(props.notes, talk, items.files)
const { goBack } = items.note.leaving
const settingsStack = useSettingsStack(pages.stack, goBack)
const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = useChatPage(talk, pages.shown)
const feedback = useFeedback(props.agent.feedback)
const { marks, onReplyIcon } = useReplyIcons(props, () => getPageChatId(pages.stack.top.value), feedback, notice.show)
const footPage = computed(() => getFootPage(pages.stack.top.value, items.note.isEditing.value))

/* --------------------------------- Hooks ---------------------------------- */
useAndroidBack(pages.stack, goBack)
const plugged = useHomePlugins(props, pages, { open: openItem, createNote: newNote.ask })
watch(isVaultsOpen, (open) => open && talk.dismiss())
watch(() => props.device.subscriptionRequest, (one) => one && onOpenSettings('subscription'), { immediate: true })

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
        :is-plex-empty="plexPath === ''"
        :is-simple-transition="device.isSimpleTabTransition"
        @open-item="openItem"
        @create-note="newNote.create"
        @new-note="newNote.ask"
        @open-chat="agentTalk.openChat"
        @open-target="agentTalk.openTarget"
        @search-scope="search.scope.value = $event"
        @search-scroll="search.scrollTop.value = $event"
        @new-chat="agentTalk.newChat"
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
        v-bind="{ ...chat, marks }"
        :files="items.files.value"
        :note-paths="notePaths"
        :foot-height="footHeight"
        @reply-icon="onReplyIcon"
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
      v-model:composing="isComposing"
      :inert="isSwitching || undefined"
      :vault="vault"
      :files="items.files.value"
      :text-search="footSearch"
      :answer="talk.card.value && { ...talk.card.value, notePaths }"
      :page="footPage"
      :device="device"
      :permission="permission.shown.value"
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
      @locked="permission.ask"
      @allow-ai="permission.allow"
      @refuse-ai="permission.refuse"
      @open-policy="emit('open-link', agent.permission.policyUrl)"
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
    :row="agentTalk.list.value.sheets.row"
    :archive="talk.archive"
    @close="agentTalk.list.value.sheets.row = undefined"
    @failure="notice.show"
  />
  <FeedbackSheet v-if="feedback.form.value" :form="feedback.form.value" @close="feedback.close" />
  <AlertToast
    :title="notice.failure.value?.title ?? ''"
    :text="notice.failure.value?.reason"
    data-testid="error"
    @dismiss="notice.dismiss"
  />
</template>

<style scoped src="./HomeScreen.css"></style>
