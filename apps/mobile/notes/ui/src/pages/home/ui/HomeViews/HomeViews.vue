<script setup lang="ts">
/**
 * The three views of a vault side by side like desktops: Plex, the default slot, then the notes, then the chats.
 * A swipe sideways goes to the next view.
 */
import { ScreenSwitch } from '@numen/mobile-ui'
import { ChatsView } from '@/features/agent-chat'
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
  'open-chat': [id: string]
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
        :files="files"
        :recent="recent"
        :fresh="fresh"
        :query="query"
        :text-hits="textHits"
        :is-search-pending="isSearchPending"
        :downloading="downloading"
        :new-title="newTitle"
        @open="onOpenItem"
        @drop="onDropItem"
        @create="onCreateNote"
      />
    </template>
    <template #chats><ChatsView :chats="chats" @open="onOpenChat" /></template>
  </ScreenSwitch>
</template>

<style scoped>
.home-views {
  --numen-screen-transition-duration: 550ms;
  --numen-screen-transition-scale: 0.91;
}
</style>
