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
 * A press the `lock` keeps from its action is reported as `locked` and changes nothing; with every tap locked the
 * button is grey.
 * Clear, under a long text, empties it. A pinned field stays open. The `lead`
 * slot is a button at the start of the field, beside Clear under a long text; without it a field of one line has Back
 * there, which closes it, and a long text has the grip instead.
 */
import { ArrowUp, MessageCircle, Mic, Square } from '@lucide/vue'
import { computed, useTemplateRef } from 'vue'
import { browserTimer, type Timer } from '@/shared/api/timer'
import { FloatingButton } from '@/shared/ui/floating-button'
import { getAgentLabel, type AgentLock, type AgentTap } from '../../lib/agent'
import { useClearedText } from '../../model/useClearedText'
import { useCloseDrag } from '../../model/useCloseDrag'
import { useMessageField } from '../../model/useMessageField'
import { useWideField } from '../../model/useWideField'
import ClearButton from './ClearButton.vue'
import ClearedText from './ClearedText.vue'
import DictateMoreButton from './DictateMoreButton.vue'
import DictationWaves from './DictationWaves.vue'
import FieldCard from './FieldCard.vue'
import FieldLead from './FieldLead.vue'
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
    lock?: AgentLock | undefined
  }>(),
  {
    isPinned: false,
    startInset: '0rem',
    timer: () => browserTimer,
    lock: 'none',
  },
)

const text = defineModel<string>({ default: '' })

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  send: [text: string]
  record: [step: 'start' | 'stop' | 'cancel']
  locked: [tap: AgentTap]
}>()

/* --------------------------------- State ---------------------------------- */
const card = useTemplateRef<InstanceType<typeof FieldCard>>('card')
const messageText = useTemplateRef<InstanceType<typeof MessageText>>('messageText')
const agent = useTemplateRef<InstanceType<typeof FloatingButton>>('agent')

const message = useMessageField({
  text,
  isOpen,
  isPinned: () => props.isPinned,
  isRecording: () => props.dictation?.isRecording === true,
  isFinishing: () => props.dictation?.isFinishing === true,
  getLock: () => props.lock,
  timer: props.timer,
  send: (words) => emit('send', words),
  record: (step) => emit('record', step),
  reportLocked: (tap) => emit('locked', tap),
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
  () => card.value?.getBox() ?? null,
  () => messageText.value?.getLook(),
)
const canClear = computed(() => state.value.isOpen && isWide.value && !hasWaves.value)
const canClose = computed(() => state.value.isOpen && !props.isPinned && !isFinishing.value)
const hasBack = computed(() => !props.isPinned && !isWide.value)
const hasMicrophone = computed(() => state.value.isOpen && state.value.hasText && !hasWaves.value)

const drag = useCloseDrag({
  canClose: () => canClose.value,
  getTravel: () => (card.value?.getBox()?.offsetHeight ?? 0) - (agent.value?.$el.offsetHeight ?? 0),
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
  onClose()
}

function onClose(): void {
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
    <FieldCard
      ref="card"
      :start-inset="startInset"
      :is-open="state.isOpen"
      :layout="{
        isWide,
        isOverRow: isWide,
        hasTwoButtons: hasMicrophone,
        isLed: Boolean($slots.lead) || hasBack,
        isCleared: Boolean(cleared),
      }"
      @pointerdown="onDragStart"
    >
      <FieldLead
        :is-led="Boolean($slots.lead)"
        :has-back="hasBack && state.isOpen"
        :label="words.closeLabel"
        :is-disabled="!canClose"
        @close="onClose"
      >
        <slot name="lead" />
      </FieldLead>
      <span v-if="isWide && !isPinned" class="message-field__grip" />
      <ClearedText v-if="cleared" :cleared="cleared" @shrunk="dropText" />
      <MessageText
        ref="messageText"
        v-model="text"
        :label="words.fieldLabel"
        :placeholder="hasWaves ? '' : words.placeholder"
        :is-open="state.isOpen"
        :is-wide="isWide"
        :is-over-row="isWide"
        :is-readonly="hasWaves"
        :is-finishing="isFinishing"
        :recognition="dictation?.recognition"
      />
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
    </FieldCard>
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
      :class="{ 'message-field__agent--off': lock === 'all' && !state.isRecording }"
      :tone="tone"
      :label="agentLabel"
      :disabled="isFinishing"
      @pointerdown="agentPress.onPointerDown"
      @click="agentPress.onClick"
      @contextmenu.prevent
    >
      <Transition name="message-field-icon">
        <MessageCircle
          v-if="icon === 'chat'"
          class="message-field__icon"
          :size="24"
          fill="currentColor"
          aria-hidden="true"
        />
        <Mic
          v-else-if="icon === 'microphone'"
          class="message-field__icon"
          :size="24"
          aria-hidden="true"
        />
        <Square
          v-else-if="icon === 'stop'"
          class="message-field__icon"
          :size="20"
          fill="currentColor"
          aria-hidden="true"
        />
        <ArrowUp v-else class="message-field__icon" :size="24" aria-hidden="true" />
      </Transition>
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

.message-field__box--led .message-field__waves,
.message-field__box--led .message-field__clear {
  inset-inline-start: 2.625rem;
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
  --shown: max(0, 1 - 2 * var(--closing));
  filter: opacity(calc(var(--shown) * var(--shown)));
  transition: --closing var(--numen-motion-page) var(--numen-easing);
}

.message-field-waves-leave-active {
  pointer-events: none;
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
    --closing var(--numen-motion-page) var(--numen-easing),
    background-color var(--numen-motion) ease,
    color var(--numen-motion) ease;
}

/* One icon fades into the next in the same place. */
.message-field__icon {
  grid-area: 1 / 1;
}

.message-field-icon-enter-active,
.message-field-icon-leave-active {
  transition:
    opacity var(--numen-motion) ease,
    transform var(--numen-motion) var(--numen-easing);
}

.message-field-icon-enter-from,
.message-field-icon-leave-to {
  opacity: 0;
  transform: scale(0.6);
}

/* The surface of the card is the ground of the button at rest. */
.message-field .message-field__agent.glass-numen {
  border-color: transparent;
  background-color: transparent;
  box-shadow: none;
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
}

.message-field .message-field__agent--off {
  color: var(--numen-hushed);
}

.message-field--open .message-field__agent--off {
  background: var(--numen-bubble-bg);
}

.message-field--dragged .message-field__more,
.message-field--dragged .message-field__agent {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .message-field__more,
  .message-field__agent,
  .message-field__icon {
    transition: none;
  }
}
</style>
