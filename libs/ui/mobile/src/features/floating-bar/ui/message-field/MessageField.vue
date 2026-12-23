<script setup lang="ts">
/**
 * The agent button of a floating bar and the message field that grows out of
 * it. A tap opens the field and moves focus into it; with words in the field
 * a tap sends them. A finger held on the button records while it is down
 * (`record` start and stop). The field grows with its text up
 * to six lines and scrolls after that; a text of more than one line takes the
 * whole width, over a row with the buttons. A swipe down
 * or Escape closes the field and keeps its text as a draft. Clear, under a
 * long text, empties it. A pinned field stays open.
 */
import { ArrowUp, MessageCircle, Mic } from '@lucide/vue'
import { computed, useTemplateRef, watch } from 'vue'
import { browserTimer, type Timer } from '@/shared/api/timer'
import { isDismissSwipe } from '@/shared/lib/gesture'
import { FloatingButton } from '@/shared/ui/floating-button'
import { useDictationPreview } from '../../model/useDictationPreview'
import { useFieldScroll } from '../../model/useFieldScroll'
import { useMessageField } from '../../model/useMessageField'
import { useWideField } from '../../model/useWideField'
import DictationPreview from './DictationPreview.vue'
import {
  MESSAGE_FIELD_WORDS,
  type DictationStatus,
  type MessageFieldWords,
} from './MessageField.types'

/* --------------------------------- Props ---------------------------------- */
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

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ send: [text: string]; record: [step: 'start' | 'stop' | 'cancel'] }>()

/* --------------------------------- State ---------------------------------- */
const field = useTemplateRef<HTMLTextAreaElement>('field')
const grow = useTemplateRef<HTMLElement>('grow')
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
const dictationPreview = useDictationPreview(text, () => props.dictation?.recognition, field)
const { preview, scrollTop } = dictationPreview

const isWide = useWideField(text, isOpen, () => {
  const { clientHeight = 0 } = grow.value ?? {}
  const line = field.value ? parseFloat(getComputedStyle(field.value).lineHeight) : 0
  return line > 0 && clientHeight > line * 1.5
})
const isLong = useFieldScroll(field, {
  text,
  isWide,
  isOpen: () => state.value.isOpen,
  getRecognition: () => props.dictation?.recognition,
})
const canClear = computed(
  () => state.value.isOpen && isWide.value && !state.value.isRecording && !isFinishing.value,
)

let swipeFrom: number | null = null

/* --------------------------------- Hooks ---------------------------------- */
watch(
  isOpen,
  (open) => {
    if (open && !press.isHeld.value) field.value?.focus()
  },
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onClose(): void {
  if (!props.isPinned && !isFinishing.value && !state.value.isRecording) message.close()
}

function onSwipeStart(event: PointerEvent): void {
  // A mouse selects the text it is dragged over, so only its drag of the grip closes the field.
  const isOnGrip = event.target instanceof Element && event.target.matches('.message-field__grip')
  swipeFrom = event.pointerType === 'mouse' && !isOnGrip ? null : event.clientY
}

function onSwipeEnd(event: PointerEvent): void {
  const from = swipeFrom
  swipeFrom = null
  if (from !== null && isDismissSwipe(event.clientY - from)) onClose()
}

function onClear(): void {
  message.clear()
  field.value?.focus()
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
      :class="{ 'message-field__box--wide': isWide }"
      :style="{ marginInlineStart: startInset }"
      :inert="!state.isOpen || undefined"
      @pointerdown="onSwipeStart"
      @pointerup="onSwipeEnd"
    >
      <span v-if="isWide && !isPinned" class="message-field__grip" />
      <label ref="grow" class="message-field__grow" :data-text="`${text} `">
        <span class="message-field__label">{{ words.fieldLabel }}</span>
        <textarea
          ref="field"
          v-model="text"
          class="message-field__input"
          :class="{
            'message-field__input--previewed': preview,
            'message-field__input--long': isLong,
          }"
          rows="1"
          :readonly="state.isRecording || isFinishing"
          :aria-busy="isFinishing || undefined"
          :placeholder="state.isRecording ? words.listening : words.placeholder"
          @keydown="onKeyDown"
          @scroll="dictationPreview.onScroll"
        />
        <DictationPreview
          v-if="preview"
          :key="preview.id"
          class="message-field__preview"
          :before="preview.before"
          :parts="preview.parts"
          :last-word="preview.lastWord"
          :scroll-top="scrollTop"
          @settled="dictationPreview.clear"
        />
      </label>
      <p v-if="dictation?.error" class="message-field__feedback" role="alert">
        {{ dictation.error }}
      </p>
      <button v-if="canClear" type="button" class="message-field__clear" @click="onClear">
        {{ words.clearLabel }}
      </button>
    </div>
    <FloatingButton
      ref="agent"
      class="message-field__agent"
      :tone="tone"
      :label="agentLabel"
      :disabled="isFinishing"
      @pointerdown="press.onPointerDown"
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
  min-block-size: var(--numen-float-size);
  pointer-events: none;
}

.message-field__box {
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
  clip-path: inset(0 0 0 calc(100% - var(--numen-float-size)) round 1.75rem);
  transition:
    clip-path var(--numen-motion-float) var(--numen-easing),
    opacity var(--numen-motion-marker) ease,
    margin-inline-start var(--numen-motion-float) var(--numen-easing);
}

/* An open field takes the height of its text. */
.message-field--open .message-field__box {
  position: relative;
  opacity: 1;
  clip-path: inset(-3rem round 4.75rem);
  pointer-events: auto;
}

/* The buttons stand in a row of their own under a text of several lines. */
.message-field .message-field__box--wide {
  padding: 1.375rem 1.25rem 3.625rem;
}

.message-field--pinned .message-field__box--wide {
  padding-block-start: 0.9375rem;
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

.message-field__clear {
  position: absolute;
  inset-inline-start: 0.5rem;
  inset-block-end: 0.4375rem;
  display: grid;
  place-items: center;
  block-size: 2.5rem;
  padding: 0 0.75rem;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  font: inherit;
  font-size: 0.9375rem;
  font-weight: var(--numen-weight-semibold);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.message-field__clear:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius);
}

.message-field__feedback {
  margin: 0.25rem 0 0;
  color: var(--numen-hushed);
  font-size: var(--numen-phone-text);
}

.message-field__grow {
  position: relative;
  display: grid;
  min-inline-size: 0;
}

.message-field__grow::after,
.message-field__input,
.message-field__preview {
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
  touch-action: none;
  background: transparent;
  color: var(--numen-ink);
  outline: none;
  resize: none;
}

/* A text longer than the field scrolls under the finger, so a swipe down that closes the field starts at the grip. */
.message-field__input--long {
  touch-action: pan-y;
}

@media (prefers-reduced-motion: no-preference) {
  .message-field__input--previewed {
    color: transparent;
    caret-color: var(--numen-ink);
  }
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
  .message-field__agent {
    transition: none;
  }
}
</style>
