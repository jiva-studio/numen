<script setup lang="ts">
/**
 * What the agent answered in a chat: plain text, not in a bubble. Anything the answer lists goes in the default slot,
 * under the text. The `note` and then the changes the answer made, with the `actions` for them, close the answer.
 */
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
</script>

<template>
  <div class="numen reply-text">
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
