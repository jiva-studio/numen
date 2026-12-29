<script setup lang="ts">
/** What the chats say while there are none, with a button that starts one, emitted as `new-chat`. */
import { MessagesSquare } from '@lucide/vue'
import { EmptyState } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'new-chat': [] }>()
</script>

<template>
  <EmptyState
    :title="t('chat.noChats')"
    :hint="t('chat.noChatsHint')"
    :action-label="t('chat.newChat')"
    @act="emit('new-chat')"
  >
    <template #icon><MessagesSquare /></template>
  </EmptyState>
</template>
