<script setup lang="ts">
/**
 * What an answer changed, at its end: the names of the notes one after another, each opened by a tap, a deleted one
 * with a mark instead, then the actions for all of them. Of many changes the first ones show, and a tap shows the rest
 * and moves the focus to the first of them that opens, or to the actions.
 */
import { Trash2, Undo2 } from '@lucide/vue'
import { computed, ref, useTemplateRef, watch } from 'vue'
import type { AnswerAction } from '../answer-card'
import type { ReplyChange, ReplyChangeWords } from './ReplyText.types'

const props = defineProps<{
  changes: readonly ReplyChange[]
  actions: readonly AnswerAction[]
  words: ReplyChangeWords
}>()

const emit = defineEmits<{ open: [id: string]; act: [id: string] }>()

const SHOWN_AT_FIRST = 5

const list = useTemplateRef<HTMLElement>('list')
const isWhole = ref(false)
const shown = computed(() =>
  isWhole.value || props.changes.length <= SHOWN_AT_FIRST + 1
    ? props.changes
    : props.changes.slice(0, SHOWN_AT_FIRST),
)
const hiddenCount = computed(() => props.changes.length - shown.value.length)

watch(isWhole, focusFirstHidden, { flush: 'post' })

function onShowAll(): void {
  isWhole.value = true
}

function focusFirstHidden(): void {
  list.value?.querySelector<HTMLElement>(`li:nth-child(n + ${SHOWN_AT_FIRST + 1}) button`)?.focus()
}
</script>

<template>
  <ul ref="list" class="reply-changes">
    <li v-for="one in shown" :key="one.id" class="reply-changes__item">
      <Trash2
        v-if="one.isDeleted"
        class="reply-changes__icon"
        :size="14"
        role="img"
        :aria-label="words.deleted"
      />
      <span v-if="one.isDeleted" class="reply-changes__name">{{ one.text }}</span>
      <button v-else type="button" class="reply-changes__link" @click="emit('open', one.id)">
        {{ one.text }}
      </button>
    </li>
    <li v-if="hiddenCount > 0" class="reply-changes__item">
      <button type="button" class="reply-changes__link" @click="onShowAll">
        {{ words.getMore(hiddenCount) }}
      </button>
    </li>
    <li v-for="one in actions" :key="one.id" class="reply-changes__item">
      <Undo2 class="reply-changes__icon" :size="14" aria-hidden="true" />
      <button type="button" class="reply-changes__link" @click="emit('act', one.id)">
        {{ one.text }}
      </button>
    </li>
  </ul>
</template>

<style scoped>
.reply-changes {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem 1rem;
  justify-content: flex-end;
  align-self: flex-end;
  max-inline-size: 80%;
  margin: 0;
  padding: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
  line-height: var(--numen-phone-line);
  list-style: none;
}

.reply-changes__item {
  position: relative;
  display: flex;
  gap: 0.375rem;
  align-items: center;
  min-inline-size: 0;
}

.reply-changes__icon {
  flex: none;
}

.reply-changes__name,
.reply-changes__link {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reply-changes__link {
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-decoration: underline dotted;
  text-underline-offset: 0.25rem;
  cursor: pointer;
}

/* The mark and half of the gap around it take the tap too. */
.reply-changes__link::before {
  content: '';
  position: absolute;
  inset: -0.1875rem -0.5rem;
}

.reply-changes__link:active {
  color: var(--numen-accent);
}

.reply-changes__link:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}
</style>
