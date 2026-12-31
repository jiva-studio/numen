<script setup lang="ts">
/**
 * The menu of a chat. Delete chat acts on its tap. Rename asks for the name in a sheet.
 * `close` ends the menu and `failure` reports a failed rename or deletion.
 */
import { computed } from 'vue'
import { ActionSheet, TextField, type SheetAction } from '@numen/mobile-ui'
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

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: []; failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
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
