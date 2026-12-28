<script setup lang="ts">
/**
 * The text of a message field. It grows with its lines up to six and scrolls after that, and fades out at an edge
 * that hides more of it. The words of a dictation are drawn over it while they appear.
 */
import { computed, ref, toRef, useTemplateRef, watch } from 'vue'
import { useScrollEdges } from '@/shared/ui/scroll-pane'
import type { TextLook } from '../../model/useClearedText'
import { useDictationPreview } from '../../model/useDictationPreview'
import { useFieldScroll } from '../../model/useFieldScroll'
import DictationPreview from './DictationPreview.vue'
import type { MessageTextProps } from './MessageField.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<MessageTextProps>()

const text = defineModel<string>({ required: true })

defineExpose({ hasLines, canScroll, getLook })

/* --------------------------------- State ---------------------------------- */
const area = useTemplateRef<HTMLElement>('area')
const field = useTemplateRef<HTMLTextAreaElement>('field')

const { preview, scrollTop, ...dictationPreview } = useDictationPreview(
  text,
  () => props.recognition,
  field,
)
const typedHeight = ref<number>()
const shownHeight = computed(() => (preview.value ? typedHeight.value : undefined))
const isLong = useFieldScroll(field, {
  text,
  isWide: toRef(props, 'isWide'),
  isOpen: () => props.isOpen,
  getRecognition: () => props.recognition,
  getShownHeight: () => shownHeight.value,
})
const { edges, updateEdges } = useScrollEdges(field)

/* --------------------------------- Hooks ---------------------------------- */
watch(text, updateEdges, { flush: 'post' })

/* -------------------------------- Handlers -------------------------------- */
function onScroll(): void {
  dictationPreview.onScroll()
  updateEdges()
}

function onGrow(height: number | undefined): void {
  typedHeight.value = height
}

/* -------------------------------- Helpers --------------------------------- */
function hasLines(): boolean {
  const { clientHeight = 0 } = area.value ?? {}
  const line = field.value ? parseFloat(getComputedStyle(field.value).lineHeight) : 0
  return line > 0 && clientHeight > line * 1.5
}

function canScroll(target: EventTarget | null): boolean {
  return isLong.value && target === field.value
}

function getLook(): TextLook | undefined {
  if (!area.value || !field.value) return undefined
  const { offsetLeft: left, offsetTop: top, offsetWidth: width, offsetHeight: height } = area.value
  return {
    text: text.value,
    scrollTop: field.value.scrollTop,
    edges: { ...edges },
    isOverRow: props.isOverRow,
    place: { left, top, width, height },
  }
}
</script>

<template>
  <label
    ref="area"
    class="message-text scroll-fade-numen"
    :class="{ 'message-text--over-row scroll-fade-row-numen': isOverRow }"
    :data-earlier="edges.hasEarlier || undefined"
    :data-later="edges.hasLater || undefined"
    :style="{ '--shown': shownHeight === undefined ? undefined : `${shownHeight}px` }"
    :data-text="`${text} `"
  >
    <span class="message-text__label">{{ label }}</span>
    <textarea
      ref="field"
      v-model="text"
      class="message-field__input"
      :class="{
        'message-field__input--previewed': preview,
        'message-field__input--long': isLong,
      }"
      rows="1"
      :readonly="isReadonly"
      :aria-busy="isFinishing || undefined"
      :placeholder="placeholder"
      @scroll="onScroll"
    />
    <DictationPreview
      v-if="preview"
      class="message-text__preview"
      :parts="preview.parts"
      :last-id="preview.lastId"
      :scroll-top="scrollTop"
      :is-wide="isWide"
      @grow="onGrow"
      @settled="dictationPreview.clear"
    />
  </label>
</template>

<style scoped>
.message-text {
  --row: 0rem;
  --shown: calc(6 * var(--numen-phone-line));
  position: relative;
  display: grid;
  min-inline-size: 0;
}

/* The room at the end of the text keeps its last line above the row when it is scrolled to its end. */
.message-text--over-row {
  --row: var(--numen-field-row);
}

.message-text::after,
.message-field__input,
.message-text__preview {
  grid-area: 1 / 1;
  box-sizing: border-box;
  max-block-size: calc(6 * var(--numen-phone-line) + var(--row));
  margin: 0;
  padding: 0 0 var(--row);
  border: 0;
  font: inherit;
  font-size: var(--numen-phone-text);
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

/* The field holds a dictated text at once, and takes the height of the lines that have begun to appear. */
.message-text::after {
  content: attr(data-text);
  max-block-size: calc(min(var(--shown), 6 * var(--numen-phone-line)) + var(--row));
  overflow: hidden;
  visibility: hidden;
}

.message-field__input {
  overflow-y: auto;
  scroll-padding-block-end: var(--row);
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

.message-text__label {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
</style>
