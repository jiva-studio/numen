<script setup lang="ts">
/** The answer the agent gave outside its chat, with a button for each of its actions and OK after them. */
import { computed } from 'vue'
import { AnswerCard } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { t } from '@/shared/lib/t'
import ChatTurn from '../ChatTurn/ChatTurn.vue'
import { getActionButtons } from '../../lib/actionButtons'
import {
  getReplyLinkPieces,
  getUnresolvedReplyLinks,
  isExternalReplyLink,
  readReplyDestination,
} from '../../lib/replyLinks'
import type { ShownChatAnswer } from './ChatAnswer.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  answer: ShownChatAnswer
  files: readonly VaultFile[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: []
  'follow-link': [path: string]
  'follow-chat': [href: string]
  dismiss: []
  undo: []
}>()

/* --------------------------------- State ---------------------------------- */
const step = computed(
  () => props.answer.step || (props.answer.text ? t('chat.agent') : t('chat.waitingForAnswer')),
)
const buttons = computed(() => {
  const actions = getActionButtons(props.answer.actions)
  return actions.length > 0 ? [...actions, { id: 'ok', text: t('common.ok'), isMain: true }] : []
})
const links = computed(() => getReplyLinkPieces(props.answer.text, props.files, props.answer.notePaths))
const unresolvedLinks = computed(() => getUnresolvedReplyLinks(links.value))

/* -------------------------------- Handlers -------------------------------- */
function onFollow(href: string, press: MouseEvent): void {
  if (isExternalReplyLink(href)) return
  press.preventDefault()
  const target = readReplyDestination(href, props.files)
  if (target.kind === 'file') emit('follow-link', target.path)
  if (target.kind === 'chat' || target.kind === 'invalid') emit('follow-chat', href)
}

function onAct(id: string): void {
  if (id === 'undo') emit('undo')
  if (id === 'ok') emit('dismiss')
}
</script>

<template>
  <AnswerCard
    :title="answer.note ?? t('chat.agent')"
    :text="answer.text"
    :links="links"
    :unresolved="unresolvedLinks"
    :step="step"
    :is-running="answer.isRunning"
    :open-label="t('chat.openChat')"
    :actions="buttons"
    @open="emit('open')"
    @follow="onFollow"
    @dismiss="emit('dismiss')"
    @act="onAct"
  >
    <template v-if="answer.previous.length" #before>
      <div class="chat-answer__previous">
        <ChatTurn
          v-for="(turn, at) in answer.previous"
          :key="at"
          :turn="turn"
          :files="files"
          :note-paths="answer.notePaths"
          @open="emit('follow-link', $event)"
          @follow-chat="emit('follow-chat', $event)"
        />
      </div>
    </template>
  </AnswerCard>
</template>

<style scoped>
.chat-answer__previous {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  margin-block-end: 0.75rem;
}
</style>
