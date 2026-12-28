<script setup lang="ts">
/**
 * The sheets of the list of chats, drawn over the whole screen: the menu of its options, with the order of the list and
 * "Chat settings" (emitted as `settings`), and, given a chat, the menu that renames or deletes it. Delete chat acts on
 * its tap; Rename asks for the name in a sheet. `close` says the sheets of the chat are over, and `failure` that the
 * chat could not be renamed or deleted.
 */
import { computed } from 'vue'
import { Settings } from '@lucide/vue'
import { ActionSheet, TextField, type SheetAction } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { ChatListRow } from '../../lib/chatList'
import { useChatActions } from '../../model/useChatActions'
import type { useChatArchive } from '../../model/useChatArchive'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row?: ChatListRow | undefined
  archive: ReturnType<typeof useChatArchive>
}>()

const isOptionsOpen = defineModel<boolean>('optionsOpen', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: []; settings: []; failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const sorts = computed(() => [
  { id: 'lastMessageAt', text: t('chat.byMessage') },
  { id: 'lastModifiedAt', text: t('chat.byChange') },
])
const footActions = computed(() => [{ id: 'settings', text: t('chat.chatSettings'), icon: Settings }])
const items = computed<readonly SheetAction[]>(() => [
  { id: 'rename', text: t('chat.rename') },
  { id: 'delete', text: t('chat.deleteChat'), tone: 'alarm' },
])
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
    :title="t('chat.sort')"
    :items="sorts"
    :current="archive.catalogue.order.value.sort"
    :foot-actions="footActions"
    :cancel-label="t('common.cancel')"
    @act="onSort"
    @foot="emit('settings')"
  />
  <ActionSheet
    v-if="row && !isRenaming"
    open
    :title="row.title"
    :items="items"
    :cancel-label="t('common.cancel')"
    @act="onAct"
    @cancel="emit('close')"
  />
  <ActionSheet
    v-if="row && isRenaming"
    open
    :title="row.title"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="t('chat.rename')"
    @done="onRename"
    @cancel="emit('close')"
  >
    <TextField v-model="title" :label="t('chat.rename')" is-selected-on-focus @enter="onRename" />
  </ActionSheet>
</template>
