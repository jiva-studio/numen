<script setup lang="ts">
/**
 * Shows Plex, notes and chats in the open vault. Note, recording, chat and Sync open over those views.
 * The Plex focus supplies the parent for notes created from search. The opening note supplies the initial focus.
 * When the phone has no identity, sending a message opens Sync and keeps the draft.
 */
import { computed, ref, watch } from 'vue'
import { ScreenSwitch } from '@numen/mobile-ui'
import { useRecentNotes } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import { ChatPage, ModelSheet } from '@/features/agent-chat'
import { BackupReminder } from '@/features/backup-reminder'
import { FileTextPage } from '@/features/file-text'
import { PluginHealthStatus, usePluginHealth } from '@/features/plugin-health'
import { VaultSheet } from '@/features/vault-switch'
import { findPageChat, findPageFile, getAgentScreen, getFootPage } from '../../lib/home'
import { LAYERS } from '../../model/screens'
import { useAgentTalk } from '../../model/useAgentTalk'
import { useNewNote } from '../../model/useNewNote'
import { useNotice } from '../../model/useNotice'
import { usePage } from '../../model/usePage'
import { useRecordingPage } from '../../model/useRecordingPage'
import { useVaultItems } from '../../model/useVaultItems'
import { useSearch } from '../../model/useSearch'
import HomeFoot from '../HomeFoot/HomeFoot.vue'
import HomeNotice from '../HomeNotice/HomeNotice.vue'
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
const health = usePluginHealth(props.menu.health, isVaultsOpen)
const isSwitching = ref(false)
const footHeight = ref(0)
const notice = useNotice(props.device.timer)
const pages = usePage()
const { recording, fileText } = useRecordingPage(props.files.text, props.device.timer, pages)
const recent = useRecentNotes(props.vault.id, props.device.storage, props.device.timer)
const items = useVaultItems({
  files: props.files,
  notes: props.notes,
  watch: props.watchVault,
  pages,
  onOpenNote: recent.remember,
  onFocus: (path) => emit('focus', path),
  onError: notice.show,
})
const search = useSearch(props.files, items.files, props.device.timer, notice.show)
const newNote = useNewNote({
  notes: props.notes,
  files: () => items.files.value,
  search,
  focus: () => props.plexPath || items.openingPath.value,
  onCreated: recent.add,
  onFocus: (path) => emit('focus', path),
  onError: notice.show,
})
const { talk, ...agentTalk } = useAgentTalk({
  agent: props.agent,
  vaultId: props.vault.id,
  chats: props.chats,
  identity: props.identity,
  pages,
  message,
  getScreen: () =>
    getAgentScreen(view.value, pages.page.value, props.plexPath || items.openingPath.value),
  saveNote: items.note.saveEdits,
  leaveNote: items.note.leaving.save,
  onError: notice.show,
})

const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = computed(() => findPageChat(talk.chats.value, pages.shown.value))
const footPage = computed(() => getFootPage(pages.page.value, items.note.isEditing.value))

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => props.requested,
  (asked) => asked && ('path' in asked ? onOpenItem(asked.path) : newNote.ask()),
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
        :chats="talk.chats.value"
        :is-simple-transition="device.isSimpleTabTransition"
        @open-item="onOpenItem"
        @drop-item="items.drop"
        @create-note="newNote.create"
        @new-note="newNote.ask"
        @open-chat="agentTalk.openChat"
      >
        <slot name="plex" />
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
        v-else-if="recording"
        :title="recording.title"
        :state="fileText.state.value"
        @transcribe="fileText.transcribe"
      />
      <ChatPage
        v-else-if="chat"
        :chat="chat"
        :files="items.files.value"
        :live="agentTalk.getLive(chat.id)"
        :model-title="agentTalk.inUse.value?.title ?? ''"
        :foot-height="footHeight"
        @open="onOpenItem"
        @undo="talk.undo"
        @choose-model="agentTalk.chooseModel"
      />
      <div v-else-if="pages.page.value?.kind === 'sync'" class="home-screen__panel">
        <slot
          name="sync"
          :start="pages.page.value.start ?? []"
          :close="items.note.leaving.goBack"
        />
      </div>
    </template>
  </ScreenSwitch>
  <HomeFoot
    v-if="pages.page.value?.kind !== 'sync'"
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
    :device="device"
    :new-note="newNote.shown.value"
    @open-item="onFindItem"
    @create-note="newNote.start"
    @choose-role="newNote.choose"
    @open-answer="agentTalk.openChat(talk.card.value?.chatId ?? '')"
    @dismiss-answer="talk.dismiss"
    @follow-link="onOpenItem"
    @undo-answer="talk.undo(talk.card.value?.agentRun ?? '')"
    @open-vaults="isVaultsOpen = true"
    @send="agentTalk.send"
    @record="emit('record', $event)"
    @back="items.note.leaving.goBack"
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
    @error="notice.show"
    @open-settings="pages.open({ kind: 'sync', start: $event ? [$event] : [] })"
  >
    <template v-if="health.lines.value.length > 0" #health>
      <PluginHealthStatus :lines="health.lines.value" />
    </template>
  </VaultSheet>
  <ModelSheet
    v-model:open="agentTalk.isChoosing.value"
    :models="agentTalk.models.models.value"
    :in-use="agentTalk.inUse.value"
    :is-loading="agentTalk.models.isLoading.value"
    :problem="agentTalk.models.problem.value"
    @choose="agentTalk.models.choose"
  />
  <HomeNotice :text="notice.text.value" @dismiss="notice.dismiss" />
  <BackupReminder
    :identity="identity"
    :storage="device.storage"
    :is-allowed="!pages.page.value && !notice.text.value && !device.dictation?.isFinishing"
    :dictation-error="device.dictation?.error"
    @back-up="pages.open({ kind: 'sync', start: ['account'] })"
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
