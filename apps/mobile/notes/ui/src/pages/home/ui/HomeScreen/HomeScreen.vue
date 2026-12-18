<script setup lang="ts">
/**
 * The home screen of the vault the core opened: Plex, the notes and the chats side by side like desktops, a note,
 * a chat or Numen Sync opened over them, and the floating bar at the foot. The plex is the `plex` slot and Numen
 * Sync the `sync` slot, drawn only while its page is open. A file opened becomes the focus, emitted as `focus`; the
 * note the vault opens with is the first. A note made from a search on the plex is linked to `plexPath`, the note
 * the plex says it shows, or to the note the vault opens with until the plex says one. A vault opened from the sheet
 * of vaults is emitted as `vault-opened`; the health items of the plugins head that sheet. A message is put to `agent`; on a phone with no identity it opens
 * Numen Sync instead, where the identity is made, and the message stays in the field. A search finds the files by their title, then by their text.
 */
import { computed, ref, watch } from 'vue'
import { ScreenSwitch } from '@numen/mobile-ui'
import { useRecentNotes } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import { ChatPage, ModelSheet } from '@/features/agent-chat'
import { FileTextPage } from '@/features/file-text'
import { PluginHealthLines, usePluginHealth } from '@/features/plugin-health'
import { VaultSheet } from '@/features/vault-switch'
import { findPageChat, findPageFile } from '../../lib/home'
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
import type { FootPage } from '../HomeFoot/HomeFoot.types'
import type { HomeScreenProps } from './HomeScreen.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<HomeScreenProps>(), {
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
const health = usePluginHealth(props.menu.health, isVaultsOpen)
const isSwitching = ref(false)
const notice = useNotice(props.device.timer)
const search = useSearch(props.files, props.device.timer, notice.show)
const pages = usePage()
const { recording, fileText } = useRecordingPage(props.files.text, props.device.timer, pages)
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
const agentTalk = useAgentTalk({
  agent: props.agent,
  vaultId: props.vault.id,
  chats: props.chats,
  identity: props.identity,
  pages,
  message,
  onError: notice.show,
})
const { talk } = agentTalk

const noteFile = computed(() => findPageFile(items.files.value, pages.shown.value))
const chat = computed(() => findPageChat(talk.chats.value, pages.shown.value))
const footPage = computed<FootPage>(() => ({
  kind: pages.page.value?.kind ?? 'none',
  isEditing: items.note.isEditing.value,
}))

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

function onOpenAnswer(): void {
  agentTalk.openChat(talk.card.value?.chatId ?? '')
}

function onBack(): void {
  items.note.stop()
  const page = pages.page.value
  if (page?.kind === 'sync' && page.section === 'dictation') {
    pages.open({ kind: 'sync' })
    return
  }
  pages.back()
}

function onOpenDictationSettings(): void {
  pages.open({ kind: 'sync', section: 'dictation' })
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
        @open-chat="agentTalk.openChat"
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
        @open="onOpenItem"
        @choose-model="agentTalk.chooseModel"
      />
      <div v-else-if="pages.page.value?.kind === 'sync'" class="home-screen__sync">
        <slot
          name="sync"
          :is-dictation-open="pages.page.value.section === 'dictation'"
          :open-dictation="onOpenDictationSettings"
        />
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
    :answer="talk.card.value"
    :page="footPage"
    :device="device"
    :new-note="newNote.shown.value"
    @open-item="onFindItem"
    @create-note="newNote.start"
    @choose-role="newNote.choose"
    @open-answer="onOpenAnswer"
    @dismiss-answer="talk.dismiss"
    @open-vaults="isVaultsOpen = true"
    @send="agentTalk.send"
    @record="emit('record', $event)"
    @back="onBack"
    @edit="items.note.toggle"
  />
  <VaultSheet
    v-model:open="isVaultsOpen"
    :vaults="menu.vaults"
    :identity="identity"
    :open-id="vault.id"
    @opened="emit('vault-opened', $event)"
    @busy="isSwitching = $event"
    @error="notice.show"
    @open-settings="pages.open({ kind: 'sync' })"
  >
    <template v-if="health.lines.value.length > 0" #health>
      <PluginHealthLines :lines="health.lines.value" />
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
