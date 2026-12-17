<script setup lang="ts">
/**
 * The three views of a vault side by side like desktops: Plex, the default slot, then the notes, then the chats.
 * A swipe sideways goes to the next view.
 */
import { ScreenSwitch } from '@numen/mobile-ui'
import type { HomeChat, HomeVault } from '../../lib/home'
import { VIEWS } from '../../model/screens'
import ChatsView from '../ChatsView/ChatsView.vue'
import NotesView from '../NotesView/NotesView.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  vault: HomeVault
  recent: readonly string[]
  query: string
  chats: readonly HomeChat[]
}>()

const view = defineModel<string>({ default: 'plex' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-item': [path: string]; 'open-chat': [id: string] }>()

/* --------------------------------- State ---------------------------------- */
const SCREENS = VIEWS

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  emit('open-item', path)
}

function onOpenChat(id: string): void {
  emit('open-chat', id)
}
</script>

<template>
  <ScreenSwitch v-model="view" :screens="SCREENS">
    <template #plex><slot /></template>
    <template #notes>
      <NotesView :vault="vault" :recent="recent" :query="query" @open="onOpenItem" />
    </template>
    <template #chats><ChatsView :chats="chats" @open="onOpenChat" /></template>
  </ScreenSwitch>
</template>
