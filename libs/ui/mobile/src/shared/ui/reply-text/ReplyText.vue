<script setup lang="ts">
/**
 * What the agent answered in a chat: plain text, not in a bubble. Anything the answer lists goes in the default slot,
 * under the text. The `note` and then the changes the answer made, with the `actions` for them, close the answer.
 * The `foot` slot is the last line of the answer. The focus stays in the answer when the part that has it goes away.
 */
import { onBeforeUpdate, onUpdated, useTemplateRef } from 'vue'
import type { AnswerAction } from '../answer-card'
import ReplyChanges from './ReplyChanges.vue'
import type { ReplyChange, ReplyChangeWords } from './ReplyText.types'

withDefaults(
  defineProps<{
    text?: string
    note?: string
    changes?: readonly ReplyChange[]
    actions?: readonly AnswerAction[]
    changeWords: ReplyChangeWords
  }>(),
  { text: '', note: '', changes: () => [], actions: () => [] },
)

const emit = defineEmits<{ open: [id: string]; act: [id: string] }>()

const answer = useTemplateRef<HTMLElement>('answer')
let hadFocus = false

onBeforeUpdate(() => {
  hadFocus = hasFocus()
})
onUpdated(() => {
  if (hadFocus && !hasFocus()) answer.value?.focus()
})

function hasFocus(): boolean {
  return answer.value?.matches(':focus-within') ?? false
}
</script>

<template>
  <div ref="answer" class="numen reply-text" tabindex="-1">
    <p v-if="text" class="reply-text__text">{{ text }}</p>
    <slot />
    <p v-if="note" class="reply-text__note" role="status">{{ note }}</p>
    <ReplyChanges
      v-if="changes.length > 0 || actions.length > 0"
      :changes="changes"
      :actions="actions"
      :words="changeWords"
      @open="emit('open', $event)"
      @act="emit('act', $event)"
    />
    <slot name="foot" />
  </div>
</template>

<style scoped>
.reply-text {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  color: var(--numen-answer-fg);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}

.reply-text > :deep(.prose-numen) {
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
}

.reply-text:focus {
  outline: none;
}

.reply-text__note {
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
}

.reply-text__text {
  margin: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
