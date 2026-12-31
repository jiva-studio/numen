<script setup lang="ts">
import { computed } from 'vue'
import { GroupHeading, ListRow, ScrollPane, SegmentedControl } from '@numen/mobile-ui'
import { MessagesSquare } from '@lucide/vue'
import type { SearchScope } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import { t } from '@/shared/lib/t'
import type { SearchGroups } from './SearchGroups.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  groups?: SearchGroups | undefined
  scopes: readonly SearchScope[]
  scope: SearchScope
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  scope: [scope: SearchScope]
  target: [target: ChatTarget]
  scroll: [offset: number]
}>()

/* --------------------------------- State ---------------------------------- */
const LABELS = {
  all: 'home.allSources',
  notes: 'home.notes',
  files: 'home.files',
  chats: 'chat.chats',
} as const
const segments = computed(() => props.scopes.map((id) => ({ id, text: t(LABELS[id]) })))
const chats = computed(() =>
  props.scope === 'all' || props.scope === 'chats' ? props.groups?.chats : [],
)

/* -------------------------------- Handlers -------------------------------- */
function onScope(id: string): void {
  const selected = props.scopes.find((scope) => scope === id)
  if (selected) emit('scope', selected)
}
</script>

<template>
  <ScrollPane :offset="groups?.scrollTop" @scroll="emit('scroll', $event)">
    <template #head>
      <SegmentedControl
        v-if="segments.length > 2"
        class="search-groups__control"
        :segments="segments"
        :label="t('home.searchSources')"
        :model-value="scope"
        @update:model-value="onScope"
      />
    </template>
    <slot />
    <section v-if="chats?.length" :aria-label="t('chat.chats')">
      <GroupHeading class="search-heading" :title="t('chat.chats')" />
      <ListRow
        v-for="row in chats"
        :key="row.target.chatId + '/' + (row.target.messageId ?? '')"
        :title="row.title"
        :meta="row.when"
        :excerpt="row.excerpt"
        :icon="MessagesSquare"
        is-search-result
        @open="emit('target', row.target)"
      />
    </section>
    <template #foot><slot name="foot" /></template>
  </ScrollPane>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.search-groups__control {
  --segmented-radius: var(--numen-radius-sheet-row);
  flex: none;
  margin-block-end: var(--numen-sheet-inset);
}
</style>
