<script setup lang="ts">
/**
 * The sheets of the list of chats, drawn over the whole screen: the menu of its options, with the order of the list and
 * "Chat settings" (emitted as `settings`), and, given a chat, the menu that renames or deletes it. Delete chat acts on
 * its tap; Rename asks for the name in a sheet. `close` says the sheets of the chat are over, and `failure` that the
 * chat could not be renamed or deleted.
 */
import { Settings } from '@lucide/vue'
import { ActionSheet, TextField, type SheetAction } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { ChatListRow } from '../../lib/chatList'
import { useChatActions } from '../../model/useChatActions'
import type { useChatArchive } from '../../model/useChatArchive'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row?: ChatListRow | undefined
  archive: ReturnType<typeof useChatArchive>
}>()

const isOptionsOpen = defineModel<boolean>('optionsOpen', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: []; settings: []; failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const sorts = [
  { id: 'lastMessageAt', text: WORDS.byMessage },
  { id: 'lastModifiedAt', text: WORDS.byChange },
]
const footActions = [{ id: 'settings', text: WORDS.chatSettings, icon: Settings }]
const items: readonly SheetAction[] = [
  { id: 'rename', text: WORDS.rename },
  { id: 'delete', text: WORDS.deleteChat, tone: 'alarm' },
]
const { isRenaming, title, deleteChat, rename } = useChatActions(
  () => props.row,
  () => props.archive.catalogue,
  (failure) => emit('failure', failure),
)

/* -------------------------------- Handlers -------------------------------- */
function onSort(id: string): void {
  if (id === 'lastMessageAt' || id === 'lastModifiedAt') {
    runInBackground(props.archive.catalogue.load({ sort: id, order: 'desc' }), reportFailure)
  }
}

function onAct(id: string): void {
  if (id === 'rename') {
    isRenaming.value = true
    return
  }
  if (props.row) deleteChat(props.row.id)
  emit('close')
}

function onRename(): void {
  const name = title.value.trim()
  if (props.row && name) rename(props.row.id, name)
  emit('close')
}
</script>

<template>
  <ActionSheet
    v-model:open="isOptionsOpen"
    :title="WORDS.sort"
    :items="sorts"
    :current="archive.catalogue.order.value.sort"
    :foot-actions="footActions"
    :cancel-label="WORDS.cancel"
    @act="onSort"
    @foot="emit('settings')"
  />
  <ActionSheet
    v-if="row && !isRenaming"
    open
    :title="row.title"
    :items="items"
    :cancel-label="WORDS.cancel"
    @act="onAct"
    @cancel="emit('close')"
  />
  <ActionSheet
    v-if="row && isRenaming"
    open
    :title="row.title"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.rename"
    @done="onRename"
    @cancel="emit('close')"
  >
    <TextField v-model="title" :label="WORDS.rename" is-selected-on-focus @enter="onRename" />
  </ActionSheet>
</template>
