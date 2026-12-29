<script setup lang="ts">
/**
 * The three views of a vault side by side like desktops: Plex, the default slot, then the notes, then the chats.
 * A swipe sideways goes to the next view. Create note in an empty vault is emitted as `new-note`.
 */
import { ScreenSwitch } from '@numen/mobile-ui'
import { ChatsView, type ChatListRow, type ChatTarget } from '@/features/agent-chat'
import type { SearchScope } from '@/entities/file'
import { VIEWS } from '../../model/screens'
import NotesView from '../NotesView/NotesView.vue'
import type { HomeViewsProps } from './HomeViews.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<HomeViewsProps>()

const view = defineModel<string>({ default: 'plex' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'open-item': [path: string]
  'drop-item': [path: string]
  'create-note': []
  'new-note': []
  'open-chat': [id: string]
  'open-target': [target: ChatTarget]
  'search-scope': [scope: SearchScope]
  'search-scroll': [offset: number]
  'new-chat': []
  'chat-options': []
  'chat-menu': [row: ChatListRow]
}>()

/* -------------------------------- Handlers -------------------------------- */
function onOpenItem(path: string): void {
  emit('open-item', path)
}

function onDropItem(path: string): void {
  emit('drop-item', path)
}

function onCreateNote(): void {
  emit('create-note')
}

function onNewNote(): void {
  emit('new-note')
}

function onOpenChat(id: string): void {
  emit('open-chat', id)
}
</script>

<template>
  <ScreenSwitch
    v-model="view"
    class="home-views"
    :screens="VIEWS"
    :motion="isSimpleTransition ? 'simple' : 'standard'"
  >
    <template #plex><slot /></template>
    <template #notes>
      <NotesView
        v-bind="notes"
        @open="onOpenItem"
        @target="emit('open-target', $event)"
        @scope="emit('search-scope', $event)"
        @scroll="emit('search-scroll', $event)"
        @drop="onDropItem"
        @create="onCreateNote"
        @new-note="onNewNote"
      />
    </template>
    <template #chats>
      <ChatsView
        :chats="chats.rows"
        :archive="chats.archive"
        :query="notes.query"
        :matches="notes.groups?.chats ?? []"
        :is-search-pending="notes.isSearchPending"
        @open="onOpenChat"
        @target="emit('open-target', $event)"
        @new-chat="emit('new-chat')"
        @options="emit('chat-options')"
        @menu="emit('chat-menu', $event)"
      />
    </template>
  </ScreenSwitch>
</template>

<style scoped>
.home-views {
  --screen-duration: 550ms;
  --screen-scale: 0.91;
}
</style>
