<script setup lang="ts">
import { computed, ref } from 'vue'
import { ActionSheet, TextField, type SheetAction } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ChatListRow } from '../../lib/chatList'
import type { useChatArchive } from '../../model/useChatArchive'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ row: ChatListRow; archive: ReturnType<typeof useChatArchive> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ close: [] }>()

/* --------------------------------- State ---------------------------------- */
const action = ref('')
const title = ref(props.row.title)
const items: readonly SheetAction[] = [
  { id: 'rename', text: WORDS.rename },
  { id: 'delete', text: WORDS.deleteChat, tone: 'alarm' },
]
const deleting = computed(() => action.value === 'delete')

/* -------------------------------- Handlers -------------------------------- */
function onConfirm(): void {
  const catalogue = props.archive.catalogue
  if (deleting.value) runInBackground(catalogue.deleteChat(props.row.id), reportFailure)
  else if (title.value.trim()) runInBackground(catalogue.rename(props.row.id, title.value.trim()), reportFailure)
  emit('close')
}
</script>

<template>
  <ActionSheet
    v-if="!action"
    open
    :title="row.title"
    :items="items"
    :cancel-label="WORDS.cancel"
    @act="action = $event"
    @cancel="emit('close')"
  />
  <ActionSheet
    v-else
    open
    :title="row.title"
    :detail="deleting ? WORDS.deleteQuestion : ''"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="deleting ? WORDS.deleteChat : WORDS.rename"
    :done-tone="deleting ? 'alarm' : undefined"
    @done="onConfirm"
    @cancel="emit('close')"
  >
    <TextField v-if="!deleting" v-model="title" :label="WORDS.rename" is-selected-on-focus />
  </ActionSheet>
</template>
