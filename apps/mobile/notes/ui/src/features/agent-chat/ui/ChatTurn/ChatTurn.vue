<script setup lang="ts">
/**
 * One turn of a chat: the person's message in a bubble, or the agent's reply as Markdown. A reply that did
 * something lists the notes it changed. Undo is under a reply while its changes can be undone, after the line that
 * says how an undo of it went. A finished reply with words ends with the icons that copy and rate it.
 */
import { computed } from 'vue'
import { Prose } from '@numen/ui'
import { IconActions, MessageBubble, ReplyText } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { t } from '@/shared/lib/t'
import { getActionButtons } from '../../lib/actionButtons'
import { getNoteName, getReplyActions, getReplyChanges, type ChatTurn } from '../../lib/chat'
import { getReplyIcons, type ReplyIcon, type ReplyMarks } from '../../lib/replyIcons'
import {
  getReplyLinkPieces,
  getUnresolvedReplyLinks,
  isExternalReplyLink,
  readReplyDestination,
} from '../../lib/replyLinks'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  turn: ChatTurn
  files: readonly VaultFile[]
  notePaths?: ReadonlyMap<string, string>
  isArriving?: boolean
  marks?: ReplyMarks | undefined
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  'follow-chat': [href: string]
  undo: []
  'reply-icon': [icon: ReplyIcon]
}>()

/* --------------------------------- State ---------------------------------- */
const links = computed(() => getReplyLinkPieces(props.turn.text, props.files, props.notePaths))
const unresolved = computed(() => getUnresolvedReplyLinks(links.value))
const icons = computed(() => (props.turn.replyText ? getReplyIcons(props.marks) : []))
const buttons = computed(() => getActionButtons(getReplyActions(props.turn)))
const changes = computed(() =>
  getReplyChanges(props.turn).map(({ path, isDeleted = false }) => ({
    id: path,
    text: getTitle(path) || getNoteName(path),
    isDeleted,
  })),
)
const changeWords = computed(() => ({
  deleted: t('chat.deleted'),
  getMore: (count: number) => t('chat.getMore', { count }),
}))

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

function onIcon(id: string): void {
  const icon = icons.value.find((one) => one.id === id)
  if (icon) emit('reply-icon', icon.id)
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
    :change-words="changeWords"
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
      :unresolved="unresolved"
      @follow="onFollow"
    />
    <template v-if="icons.length > 0" #foot>
      <IconActions :actions="icons" @act="onIcon" />
    </template>
  </ReplyText>
</template>

<style scoped>
.chat-turn__prose {
  min-inline-size: 0;
  overflow-wrap: anywhere;
}
</style>
