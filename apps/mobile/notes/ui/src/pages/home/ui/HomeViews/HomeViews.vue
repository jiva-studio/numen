<script setup lang="ts">
/**
 * The three views of a vault side by side like desktops: Plex, the default slot, then the notes, then the chats.
 * A swipe sideways goes to the next view.
 */
import { ScreenSwitch } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { ChatsView, type Chat } from '@/features/agent-chat'
import { VIEWS } from '../../model/screens'
import NotesView from '../NotesView/NotesView.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  files: readonly VaultFile[]
  recent: readonly string[]
  fresh: string
  query: string
  downloading: string
  chats: readonly Chat[]
}>()

const view = defineModel<string>({ default: 'plex' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'open-item': [path: string]
  'drop-item': [path: string]
  'create-note': [title: string]
  'open-chat': [id: string]
}>()

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  emit('open-item', path)
}

function onDropItem(path: string): void {
  emit('drop-item', path)
}

function onOpenChat(id: string): void {
  emit('open-chat', id)
}
</script>

<template>
  <ScreenSwitch v-model="view" :screens="VIEWS">
    <template #plex><slot /></template>
    <template #notes>
      <NotesView
        :files="files"
        :recent="recent"
        :fresh="fresh"
        :query="query"
        :downloading="downloading"
        @open="onOpenItem"
        @drop="onDropItem"
        @create="emit('create-note', $event)"
      />
    </template>
    <template #chats><ChatsView :chats="chats" @open="onOpenChat" /></template>
  </ScreenSwitch>
</template>
