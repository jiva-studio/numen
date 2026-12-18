<script setup lang="ts">
/**
 * The agent button of a floating bar and the message field that grows out of
 * it. A tap opens the field and moves focus into it; with words in the field
 * a tap sends them. A finger held on the button records while it is down
 * (`record` start and stop), and sliding it to the left cancels the recording,
 * marking the close button as it comes near. The field grows with its text up
 * to six lines and scrolls after that. A pinned field stays open and has no
 * close button; otherwise Escape or the close button closes and empties it.
 */
import { ArrowUp, FileText, MessageCircle, Mic, X } from '@lucide/vue'
import { computed, useTemplateRef, watch } from 'vue'
import { browserTimer, type Timer } from '@/shared/api/timer'
import { getSlideOpacity, getSlideShift, isCancelNear } from '@/shared/lib/gesture'
import { FloatingButton } from '@/shared/ui/floating-button'
import { useMessageField } from '../../model/useMessageField'
import {
  MESSAGE_FIELD_WORDS,
  type DictationStatus,
  type MessageFieldWords,
} from './MessageField.types'

const props = withDefaults(
  defineProps<{
    isPinned?: boolean
    startInset?: string
    words?: MessageFieldWords
    timer?: Timer
    dictation?: DictationStatus | undefined
  }>(),
  {
    isPinned: false,
    startInset: '0rem',
    words: () => MESSAGE_FIELD_WORDS,
    timer: () => browserTimer,
  },
)

const text = defineModel<string>({ default: '' })

const isOpen = defineModel<boolean>('open', { default: false })

const emit = defineEmits<{ send: [text: string]; record: [step: 'start' | 'stop' | 'cancel'] }>()

const field = useTemplateRef<HTMLTextAreaElement>('field')
const agent = useTemplateRef<InstanceType<typeof FloatingButton>>('agent')

const message = useMessageField({
  text,
  isOpen,
  isPinned: () => props.isPinned,
  hasDictationStatus: () => props.dictation !== undefined,
  timer: props.timer,
  send: (words) => emit('send', words),
  record: (step) => emit('record', step),
})

const { press, state, icon, tone } = message

const agentLabel = computed(() => {
  if (!state.value.isOpen) return props.words.openLabel
  return state.value.hasText ? props.words.sendLabel : props.words.talkLabel
})

const isFinishing = computed(() => props.dictation?.isFinishing === true)

const isCloseMarked = computed(() => isCancelNear(press.slide.value))

const slideStyle = computed(() => ({
  transform: `translateX(${getSlideShift(press.slide.value)}px)`,
  opacity: getSlideOpacity(press.slide.value),
}))

watch(
  isOpen,
  (open) => {
    if (open && !press.isHeld.value) field.value?.focus()
  },
  { flush: 'post' },
)

function onClose(): void {
  message.close()
}

function onKeyDown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || props.isPinned || isFinishing.value) return
  event.preventDefault()
  message.close()
  agent.value?.focus()
}
</script>

<template>
  <div
    class="numen message-field"
    :class="{ 'message-field--open': state.isOpen, 'message-field--pinned': isPinned }"
  >
    <div
      class="message-field__box"
      :style="{ insetInlineStart: startInset }"
      :inert="!state.isOpen || undefined"
    >
      <p
        v-if="state.isOpen && $slots.context"
        class="message-field__context"
        data-testid="message-context"
      >
        <FileText :size="14" aria-hidden="true" />
        <slot name="context" />
      </p>
      <label class="message-field__grow" :style="slideStyle" :data-text="`${text} `">
        <span class="message-field__label">{{ words.fieldLabel }}</span>
        <textarea
          ref="field"
          v-model="text"
          class="message-field__input"
          rows="1"
          :readonly="state.isRecording || isFinishing"
          :aria-busy="isFinishing || undefined"
          :placeholder="state.isRecording ? words.listening : words.placeholder"
          @keydown="onKeyDown"
        />
      </label>
      <p v-if="dictation?.error" class="message-field__feedback" role="alert">
        {{ dictation.error }}
      </p>
      <p v-else-if="isFinishing" class="message-field__feedback" role="status">
        {{ words.finishingDictation }}
      </p>
      <button
        v-if="!isPinned"
        type="button"
        class="message-field__close"
        :class="{ 'message-field__close--near': isCloseMarked }"
        :aria-label="state.isRecording ? words.cancelLabel : words.closeLabel"
        :disabled="isFinishing"
        @click="onClose"
      >
        <X :size="20" aria-hidden="true" />
      </button>
    </div>
    <FloatingButton
      ref="agent"
      class="message-field__agent"
      :tone="tone"
      :label="agentLabel"
      :disabled="isFinishing"
      @pointerdown="press.onPointerDown"
      @pointermove="press.onPointerMove"
      @pointerup="press.onPointerUp"
      @pointercancel="press.onPointerCancel"
      @keydown="press.onKeyDown"
      @click="press.onClick"
      @contextmenu.prevent
    >
      <MessageCircle v-if="icon === 'chat'" :size="24" fill="currentColor" aria-hidden="true" />
      <Mic v-else-if="icon === 'microphone'" :size="24" aria-hidden="true" />
      <ArrowUp v-else :size="24" aria-hidden="true" />
    </FloatingButton>
  </div>
</template>

<style scoped>
.message-field {
  position: relative;
  block-size: var(--numen-float-size);
  pointer-events: none;
}

.message-field__box {
  position: absolute;
  inset-inline-end: 0;
  inset-block-end: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: end;
  box-sizing: border-box;
  min-block-size: var(--numen-float-size);
  padding: 0.9375rem 3.625rem;
  border: 1px solid var(--numen-rule);
  border-radius: 1.75rem;
  background: var(--numen-raised);
  box-shadow: var(--numen-panel-shadow);
  opacity: 0;
  clip-path: inset(0 0 0 calc(100% - var(--numen-float-size)) round 1.75rem);
  transition:
    clip-path var(--numen-motion-float) var(--numen-easing),
    opacity var(--numen-motion-marker) ease,
    inset-inline-start var(--numen-motion-float) var(--numen-easing);
}

.message-field--pinned .message-field__box {
  padding-inline-start: 1.25rem;
}

.message-field--open .message-field__box {
  opacity: 1;
  clip-path: inset(-3rem round 4.75rem);
  pointer-events: auto;
}

.message-field__feedback {
  margin: 0.25rem 0 0;
  color: var(--numen-hushed);
  font-size: var(--numen-phone-text);
}

.message-field__context {
  display: flex;
  gap: 0.375rem;
  align-items: center;
  min-inline-size: 0;
  margin: 0 0 0.25rem;
  color: var(--numen-hushed);
  font-size: 0.8125rem;
}

.message-field__context :slotted(span) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.message-field__context svg {
  flex: none;
}

.message-field__grow {
  display: grid;
  min-inline-size: 0;
}

.message-field__grow::after,
.message-field__input {
  grid-area: 1 / 1;
  max-block-size: calc(6 * var(--numen-phone-line));
  margin: 0;
  padding: 0;
  border: 0;
  font: inherit;
  font-size: var(--numen-phone-text);
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.message-field__grow::after {
  content: attr(data-text);
  overflow: hidden;
  visibility: hidden;
}

.message-field__input {
  overflow-y: auto;
  background: transparent;
  color: var(--numen-ink);
  outline: none;
  resize: none;
}

.message-field__label {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.message-field__close {
  position: absolute;
  inset-inline-start: 0.5rem;
  inset-block-end: 0.4375rem;
  display: grid;
  place-items: center;
  inline-size: 2.5rem;
  block-size: 2.5rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-pill);
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
  transition:
    background-color var(--numen-motion) ease,
    color var(--numen-motion) ease;
}

.message-field__close--near {
  background: var(--numen-alarm);
  color: var(--numen-surface);
}

.message-field__close:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.message-field__agent {
  position: absolute;
  inset-block-start: 0;
  inset-inline-end: 0;
  pointer-events: auto;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
  transition:
    transform var(--numen-motion-float) var(--numen-easing),
    background-color var(--numen-motion) ease,
    color var(--numen-motion) ease;
}

.message-field--open .message-field__agent {
  transform: scale(0.714);
}

@media (prefers-reduced-motion: reduce) {
  .message-field__box,
  .message-field__close,
  .message-field__agent {
    transition: none;
  }
}
</style>
