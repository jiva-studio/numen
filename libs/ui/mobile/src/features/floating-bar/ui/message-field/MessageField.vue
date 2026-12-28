<script setup lang="ts">
/**
 * The agent button of a floating bar and the message field that grows out of
 * it. A tap opens the field and leaves the focus out of it, so no keyboard
 * comes up; the next tap starts a dictation and one more stops it (`record`
 * start and stop); with words in the field a tap sends them, and a microphone
 * beside the button goes on with the dictation. A finger held on the button at
 * rest or on a microphone dictates while it is down and leaves the field open
 * with the words. While a dictation runs, waves take the row beside the button
 * and the words appear above them. The field grows with its text up to six
 * lines and scrolls after that; a text of more than one line takes the whole
 * width, over a row with the buttons. A finger that drags the field down moves
 * it into the button. A swipe down or Escape closes the field, stops a running
 * dictation and keeps the text as a draft; while the final words of a dictation
 * arrive neither closes it.
 * Clear, under a long text, empties it. A pinned field stays open. The `lead`
 * slot is a button at the start of the field, beside Clear under a long text.
 */
import { ArrowUp, MessageCircle, Mic, Square } from '@lucide/vue'
import { computed, useTemplateRef } from 'vue'
import { browserTimer, type Timer } from '@/shared/api/timer'
import { FloatingButton } from '@/shared/ui/floating-button'
import { getAgentLabel } from '../../lib/agent'
import { useClearedText } from '../../model/useClearedText'
import { useCloseDrag } from '../../model/useCloseDrag'
import { useMessageField } from '../../model/useMessageField'
import { useWideField } from '../../model/useWideField'
import ClearButton from './ClearButton.vue'
import ClearedText from './ClearedText.vue'
import DictateMoreButton from './DictateMoreButton.vue'
import DictationWaves from './DictationWaves.vue'
import type { DictationStatus, MessageFieldWords } from './MessageField.types'
import MessageText from './MessageText.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    isPinned?: boolean
    startInset?: string
    words: MessageFieldWords
    timer?: Timer | undefined
    dictation?: DictationStatus | undefined
  }>(),
  {
    isPinned: false,
    startInset: '0rem',
    timer: () => browserTimer,
  },
)

const text = defineModel<string>({ default: '' })

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ send: [text: string]; record: [step: 'start' | 'stop' | 'cancel'] }>()

/* --------------------------------- State ---------------------------------- */
const box = useTemplateRef<HTMLElement>('box')
const messageText = useTemplateRef<InstanceType<typeof MessageText>>('messageText')
const agent = useTemplateRef<InstanceType<typeof FloatingButton>>('agent')

const message = useMessageField({
  text,
  isOpen,
  isPinned: () => props.isPinned,
  isRecording: () => props.dictation?.isRecording === true,
  isFinishing: () => props.dictation?.isFinishing === true,
  timer: props.timer,
  send: (words) => emit('send', words),
  record: (step) => emit('record', step),
})

const { agentPress, microphonePress, state, icon, tone, isFinishing } = message

const agentLabel = computed(() => props.words[getAgentLabel(state.value)])

const hasWaves = computed(() => state.value.isRecording || isFinishing.value)
const isWide = useWideField(
  text,
  isOpen,
  () => messageText.value?.hasLines() ?? false,
  () => hasWaves.value,
)
const { cleared, keepText, dropText } = useClearedText(
  () => box.value,
  () => messageText.value?.getLook(),
)
const canClear = computed(() => state.value.isOpen && isWide.value && !hasWaves.value)
const canClose = computed(() => state.value.isOpen && !props.isPinned && !isFinishing.value)
const hasMicrophone = computed(() => state.value.isOpen && state.value.hasText && !hasWaves.value)

const drag = useCloseDrag({
  canClose: () => canClose.value,
  getTravel: () => (box.value?.offsetHeight ?? 0) - (agent.value?.$el.offsetHeight ?? 0),
  close: message.close,
})
const closing = drag.progress

/* -------------------------------- Handlers -------------------------------- */
function onDragStart(event: PointerEvent): void {
  // A mouse selects the text it is dragged over, and a finger scrolls a long one, so there only the grip is dragged.
  if (event.pointerType === 'mouse' && !isOnGrip(event)) return
  if (messageText.value?.canScroll(event.target)) return
  drag.onPointerDown(event)
}

function onClear(event: MouseEvent): void {
  keepText()
  message.clear()
  // A click made by a key leaves the focus on Clear, which goes away.
  if (event.detail === 0) agent.value?.focus()
}

function onKeyDown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || !canClose.value) return
  event.preventDefault()
  message.close()
  agent.value?.focus()
}

/* -------------------------------- Helpers --------------------------------- */
function isOnGrip({ target }: PointerEvent): boolean {
  return target instanceof Element && target.matches('.message-field__grip')
}
</script>

<template>
  <div
    class="numen message-field"
    :class="{
      'message-field--open': state.isOpen,
      'message-field--pinned': isPinned,
      'message-field--dragged': closing !== null,
    }"
    :style="closing === null ? undefined : { '--closing': closing }"
    @keydown="onKeyDown"
  >
    <div
      ref="box"
      class="message-field__box"
      :class="{
        'message-field__box--wide': isWide,
        'message-field__box--two-buttons': hasMicrophone,
        'message-field__box--led': $slots.lead,
        'message-field__box--cleared': cleared,
      }"
      :style="{ marginInlineStart: startInset, '--cleared-height': `${cleared?.boxHeight ?? 0}px` }"
      :inert="!state.isOpen || undefined"
      @pointerdown="onDragStart"
      @animationend.self="dropText"
    >
      <div v-if="$slots.lead" class="message-field__lead"><slot name="lead" /></div>
      <span v-if="isWide && !isPinned" class="message-field__grip" />
      <ClearedText v-if="cleared" :cleared="cleared" />
      <MessageText
        ref="messageText"
        v-model="text"
        :label="words.fieldLabel"
        :placeholder="hasWaves ? '' : words.placeholder"
        :is-open="state.isOpen"
        :is-wide="isWide"
        :is-readonly="hasWaves"
        :is-finishing="isFinishing"
        :recognition="dictation?.recognition"
      />
      <p v-if="dictation?.error" class="message-field__feedback" role="alert">
        {{ dictation.error }}
      </p>
      <Transition name="message-field-waves">
        <DictationWaves
          v-if="hasWaves"
          class="message-field__waves"
          :get-level="dictation?.getLevel"
        />
      </Transition>
      <Transition name="message-field-action">
        <ClearButton
          v-if="canClear"
          class="message-field__clear"
          :label="words.clearLabel"
          @click="onClear"
        />
      </Transition>
    </div>
    <span class="message-field__label" role="status">
      {{ state.isRecording ? words.listening : '' }}
    </span>
    <Transition name="message-field-action">
      <DictateMoreButton
        v-if="hasMicrophone"
        class="message-field__more"
        :label="words.talkLabel"
        :press="microphonePress"
      />
    </Transition>
    <FloatingButton
      ref="agent"
      class="message-field__agent"
      :tone="tone"
      :label="agentLabel"
      :disabled="isFinishing"
      @pointerdown="agentPress.onPointerDown"
      @click="agentPress.onClick"
      @contextmenu.prevent
    >
      <MessageCircle v-if="icon === 'chat'" :size="24" fill="currentColor" aria-hidden="true" />
      <Mic v-else-if="icon === 'microphone'" :size="24" aria-hidden="true" />
      <Square v-else-if="icon === 'stop'" :size="20" fill="currentColor" aria-hidden="true" />
      <ArrowUp v-else :size="24" aria-hidden="true" />
    </FloatingButton>
  </div>
</template>

<style scoped>
/* How far the field has gone into its button: 0 while it is open, 1 once it is closed. */
@property --closing {
  syntax: '<number>';
  inherits: true;
  initial-value: 1;
}

.message-field--open {
  --closing: 0;
}

.message-field {
  position: relative;
  min-block-size: var(--numen-float-size);
  pointer-events: none;
}

/*
 * A closing field keeps its lower edge, its upper edge goes down and its left one to the button. In the first
 * twentieth of the way it only loses the room for its shadow, which would lie outside of the shape otherwise.
 */
.message-field__box {
  --shrink: clamp(0, (var(--closing) - 0.05) / 0.95, 1);
  --shadow-room: calc(3rem * (1 - min(1, var(--closing) / 0.05)));
  touch-action: none;
  position: absolute;
  inset-inline: 0;
  inset-block-end: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: end;
  box-sizing: border-box;
  min-block-size: var(--numen-float-size);
  padding: 0.9375rem 3.625rem 0.9375rem 1.25rem;
  border: 1px solid var(--numen-rule);
  border-radius: 1.75rem;
  background: var(--numen-raised);
  box-shadow: var(--numen-panel-shadow);
  opacity: 0;
  transform: translateY(calc(var(--shrink) * (100% - var(--numen-float-size))));
  clip-path: inset(
    calc(-1 * var(--shadow-room)) calc(-1 * var(--shadow-room))
      calc(var(--shrink) * (100% - var(--numen-float-size)) - var(--shadow-room))
      calc(var(--shrink) * (100% - var(--numen-float-size)) - var(--shadow-room)) round
      calc(1.75rem + var(--shadow-room))
  );
  transition:
    --closing var(--numen-motion-float) var(--numen-easing),
    opacity var(--numen-motion-marker) ease,
    margin-inline-start var(--numen-motion-float) var(--numen-easing);
}

/* An open field takes the height of its text. */
.message-field--open .message-field__box {
  position: relative;
  opacity: 1;
  pointer-events: auto;
}

.message-field__box--cleared {
  animation: numen-field-cleared var(--numen-motion) ease;
}

@keyframes numen-field-cleared {
  from {
    min-block-size: var(--cleared-height);
  }
}

/* The buttons stand in a row of their own under a text of several lines. */
.message-field .message-field__box--wide {
  padding: 1.375rem 1.25rem 3.625rem;
}

.message-field--pinned .message-field__box--wide {
  padding-block-start: 0.9375rem;
}

.message-field .message-field__box--led:not(.message-field__box--wide) {
  padding-inline-start: 3.25rem;
}

.message-field__lead {
  position: absolute;
  inset-inline-start: 0.375rem;
  inset-block-end: 0.375rem;
}

.message-field__box--led .message-field__waves,
.message-field__box--led .message-field__clear {
  inset-inline-start: 3.125rem;
}

/* The grip takes a finger over a larger area than its mark. */
.message-field__grip {
  position: absolute;
  inset-inline: 0;
  inset-block-start: 0;
  display: grid;
  place-items: center;
  block-size: 1.5rem;
  margin-inline: auto;
  inline-size: 6rem;
}

.message-field__grip::before {
  content: '';
  inline-size: 2.25rem;
  block-size: 0.25rem;
  border-radius: var(--numen-radius-pill);
  background: color-mix(in srgb, var(--numen-hushed) 45%, transparent);
}

.message-field__more {
  filter: opacity(calc(1 - 2 * var(--closing)));
  transition: --closing var(--numen-motion-float) var(--numen-easing);
}

.message-field-waves-leave-active {
  transition: opacity 400ms ease;
}

/* Clear and the microphone stand where the waves were, so they come in after them. */
.message-field-action-enter-active {
  transition: opacity var(--numen-motion) ease 300ms;
}

/* What takes the place of Clear and the microphone is there at once, so they go at once. */
.message-field-action-leave-active {
  display: none;
  transition: none;
}

.message-field-waves-leave-to,
.message-field-action-enter-from {
  opacity: 0;
}

.message-field__feedback {
  margin: 0.25rem 0 0;
  color: var(--numen-hushed);
  font-size: var(--numen-phone-text);
}

.message-field__label {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.message-field__agent {
  position: absolute;
  inset-block-end: 0;
  inset-inline-end: 0;
  pointer-events: auto;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
  transform: scale(calc(0.714 + 0.286 * var(--closing)));
  transition:
    --closing var(--numen-motion-float) var(--numen-easing),
    background-color var(--numen-motion) ease,
    color var(--numen-motion) ease;
}

.message-field--dragged .message-field__box,
.message-field--dragged .message-field__more,
.message-field--dragged .message-field__agent {
  transition: none;
}

.message-field .message-field__box--two-buttons:not(.message-field__box--wide) {
  padding-inline-end: 6.375rem;
}

@media (prefers-reduced-motion: reduce) {
  .message-field__box,
  .message-field__more,
  .message-field__agent {
    transition: none;
  }

  /* An animation of no length still ends, which drops the cleared text. */
  .message-field__box--cleared {
    animation-duration: 0s;
  }
}
</style>
