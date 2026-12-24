<script setup lang="ts">
/**
 * One turn of a chat: the person's message in a bubble, or the agent's reply as Markdown. A reply that did
 * something lists the notes it changed; a reply that groups notes lists each group under its name. Undo is under a
 * reply while its changes can be undone, after the line that says how an undo of it went.
 */
import { computed } from 'vue'
import { Prose } from '@numen/ui'
import { ListRow, MessageBubble, ReplyText } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { getActionButtons } from '../../lib/actionButtons'
import { getNoteName, getReplyActions, getReplyChanges, type ChatTurn } from '../../lib/chat'
import { getReplyLinkPieces, isExternalReplyLink, readReplyDestination } from '../../lib/replyLinks'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ turn: ChatTurn; files: readonly VaultFile[]; isArriving?: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; 'follow-chat': [href: string]; undo: [] }>()

/* --------------------------------- State ---------------------------------- */
const links = computed(() => getReplyLinkPieces(props.turn.text, props.files))
const buttons = computed(() => getActionButtons(getReplyActions(props.turn)))
const changes = computed(() =>
  getReplyChanges(props.turn).map(({ path, isDeleted = false }) => ({
    id: path,
    text: getTitle(path) || getNoteName(path),
    isDeleted,
  })),
)

/* -------------------------------- Handlers -------------------------------- */
function onFollow(href: string, event: MouseEvent): void {
  if (isExternalReplyLink(href)) return
  event.preventDefault()
  const target = readReplyDestination(href, props.files)
  if (target.kind === 'file') onOpen(target.path)
  if (target.kind === 'chat' || target.kind === 'invalid') emit('follow-chat', href)
}

function onOpen(path: string | undefined): void {
  if (path) emit('open', path)
}

function onAct(id: string): void {
  if (id === 'undo') emit('undo')
}

/* -------------------------------- Helpers --------------------------------- */
function getTitle(path: string): string {
  return props.files.find((item) => item.path === path)?.title ?? ''
}
</script>

<template>
  <MessageBubble v-if="turn.isMine">{{ turn.text }}</MessageBubble>
  <ReplyText
    v-else
    :changes="changes"
    :change-words="WORDS"
    :note="turn.undo?.note ?? ''"
    :actions="buttons"
    @open="onOpen"
    @act="onAct"
  >
    <Prose
      v-if="turn.text"
      class="chat-turn__prose"
      :text="turn.text"
      :is-arriving="isArriving === true"
      :links="links"
      @follow="onFollow"
    />
    <section
      v-for="group in turn.groups ?? []"
      :key="group.name"
      class="chat-turn__group"
      :aria-label="group.name"
    >
      <h3 class="chat-turn__name">{{ group.name }}</h3>
      <ListRow
        v-for="path in group.paths"
        :key="path"
        :title="getTitle(path)"
        :absent-label="WORDS.absent"
        @open="onOpen(path)"
      />
    </section>
  </ReplyText>
</template>

<style scoped>
.chat-turn__prose {
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.chat-turn__group {
  display: flex;
  flex-direction: column;
}

.chat-turn__name {
  margin: 0.5rem 0 0.25rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
