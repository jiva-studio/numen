<script setup lang="ts">
/**
 * The backdrop and the panel of one open dialog: its markup, the focus inside it and the keys that cancel it. The
 * first control of the body and the actions takes the focus, so the close button of the head takes it last.
 */
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from 'vue'
import { X } from '@lucide/vue'
import { doc } from '@/shared/api/dom'
import { isComposingKey } from '@/shared/lib/dom/composition'
import type { DialogEvents, DialogPanelProps } from './Dialog.types'
import { getTabbables } from './focusables'
import { makeOutsideInert } from './inertOutside'
import { usePageEscape } from './pageEscape'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<DialogPanelProps>(), {
  hint: '',
  role: 'dialog',
  tone: 'default',
  describedBy: '',
  step: '',
  size: 'md',
  isForm: false,
})

const emit = defineEmits<DialogEvents>()

/* --------------------------------- State ---------------------------------- */
const titleId = useId()
const hintId = useId()
const backdrop = useTemplateRef<HTMLElement>('backdrop')
const panel = useTemplateRef<HTMLElement>('panel')
const content = useTemplateRef<HTMLElement>('content')
const active = doc.activeElement
const opener = active instanceof HTMLElement ? active : null
usePageEscape(backdrop, () => emit('cancel'))
let isPressInside = false

/* ---------------------------------- Hooks --------------------------------- */
let restorePage: (() => void) | undefined
onMounted(() => {
  if (backdrop.value) restorePage = makeOutsideInert(backdrop.value)
  focusFirst()
})
watch(() => props.step, focusFirst, { flush: 'post' })
onBeforeUnmount(() => {
  restorePage?.()
  if (opener?.isConnected) opener.focus()
})

/* -------------------------------- Handlers -------------------------------- */
function onPress(event: PointerEvent): void {
  isPressInside = event.target !== event.currentTarget
}

function onBackdropClick(): void {
  if (!isPressInside) emit('cancel')
  isPressInside = false
}

function onEscape(event: KeyboardEvent): void {
  if (!isComposingKey(event)) emit('cancel')
}

function onKeepFocus(event: KeyboardEvent): void {
  const items = getControls()
  const first = items[0]
  const last = items[items.length - 1]
  if (!first || !last) {
    event.preventDefault()
    panel.value?.focus()
    return
  }
  if (event.shiftKey && event.target === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && event.target === last) {
    event.preventDefault()
    first.focus()
  }
}

/* -------------------------------- Helpers --------------------------------- */
function getControls(): HTMLElement[] {
  return panel.value ? getTabbables(panel.value) : []
}

function focusFirst(): void {
  const first = content.value ? getTabbables(content.value)[0] : undefined
  if (first) first.focus()
  else panel.value?.focus()
}
</script>

<template>
  <div
    ref="backdrop"
    data-slot="dialog-backdrop"
    class="dialog-backdrop"
    :data-scope="scope"
    @pointerdown="onPress"
    @click.self="onBackdropClick"
    @keydown.esc="onEscape"
    @keydown.tab="onKeepFocus"
  >
    <component
      :is="isForm ? 'form' : 'div'"
      ref="panel"
      data-slot="dialog"
      class="dialog"
      :role="role"
      aria-modal="true"
      :aria-labelledby="titleId"
      :aria-describedby="describedBy !== '' ? describedBy : hint !== '' ? hintId : undefined"
      tabindex="-1"
      :data-tone="tone"
      :data-size="size"
      @submit.prevent="emit('submit')"
    >
      <header class="dialog__head">
        <div class="dialog__heading">
          <h2 :id="titleId" class="dialog__title">{{ label }}</h2>
          <p v-if="hint !== ''" :id="hintId" class="dialog__hint">{{ hint }}</p>
        </div>
        <button type="button" class="dialog__close" aria-label="Close" @click="emit('cancel')">
          <X :size="16" aria-hidden="true" />
        </button>
      </header>
      <div ref="content" class="dialog__content">
        <div class="dialog__body"><slot /></div>
        <div v-if="$slots['actions']" class="dialog__actions"><slot name="actions" /></div>
      </div>
    </component>
  </div>
</template>

<style scoped>
.dialog-backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--numen-lift-menu);
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in oklab, var(--numen-surface), transparent 30%);
}

.dialog-backdrop[data-scope='host'] {
  position: absolute;
}

.dialog[data-size='sm'] {
  --width: 22rem;
}

.dialog[data-size='md'] {
  --width: 28rem;
}

.dialog[data-size='lg'] {
  --width: 36rem;
}

.dialog[data-size='xl'] {
  --width: 46rem;
  border-radius: var(--numen-radius-panel);
}

.dialog {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  inline-size: min(calc(100% - 2rem), var(--width));
  max-block-size: calc(100% - 2rem);
  overflow: hidden;
  border: var(--numen-stroke) solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  background: var(--numen-raised);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height);
}

.dialog[data-tone='danger'] {
  border-color: var(--numen-alarm);
}

.dialog__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--numen-inset);
  min-block-size: 3rem;
  box-sizing: border-box;
  padding: var(--numen-inset) var(--numen-inset) var(--numen-inset)
    var(--numen-gutter);
  border-block-end: var(--numen-stroke) solid var(--numen-field-border);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 4%);
}

.dialog[data-size='lg'] .dialog__title,
.dialog[data-size='xl'] .dialog__title {
  font-size: var(--numen-title-size);
}

.dialog__heading {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-inline-size: 0;
}

.dialog__title {
  margin: 0;
  font-size: var(--numen-font-size);
  font-weight: 600;
}

.dialog__close {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 1.5rem;
  block-size: 1.5rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-tight);
  background: none;
  color: var(--numen-hushed);
  cursor: pointer;
}

.dialog__close:hover {
  color: var(--numen-ink);
}

.dialog__close:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.dialog__content {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-block-size: 0;
}

.dialog__hint {
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.dialog__head,
.dialog__actions {
  flex: none;
}

.dialog__body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: var(--numen-inset-wide);
  min-block-size: 0;
  padding: var(--numen-gutter);
  overflow-y: auto;
}

.dialog__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.5rem;
  padding: var(--numen-inset) var(--numen-inset) var(--numen-inset) var(--numen-gutter);
  border-block-start: var(--numen-stroke) solid var(--numen-field-border);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 4%);
}
</style>
