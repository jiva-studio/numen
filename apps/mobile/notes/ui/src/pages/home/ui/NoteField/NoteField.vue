<script setup lang="ts">
/**
 * The Markdown of a note in a field. A change from elsewhere replaces only the characters that differ. While the
 * keyboard composes a word the field shows the change only after the word, because a change of the text ends the
 * composition; the model has both at once.
 */
import { ref, useTemplateRef, watch } from 'vue'
import { mergeText } from '@/entities/note'
import { setFieldText } from '../../lib/fieldText'

/* --------------------------------- Props ---------------------------------- */
const prose = defineModel<string>({ required: true })

/* --------------------------------- State ---------------------------------- */
const field = useTemplateRef<HTMLTextAreaElement>('field')
const shown = ref(prose.value)
const isComposing = ref(false)

/* --------------------------------- Hooks ---------------------------------- */
// Runs before the field is drawn, which would set its whole text and lose the caret.
watch([prose, isComposing], () => {
  if (isComposing.value || !field.value) return
  setFieldText(field.value, prose.value)
  shown.value = prose.value
})

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: Event): void {
  if (!field.value) return
  isComposing.value = event instanceof InputEvent && event.isComposing
  prose.value = mergeText(shown.value, field.value.value, prose.value)
  shown.value = field.value.value
}

function onCompositionEnd(): void {
  isComposing.value = false
}
</script>

<template>
  <textarea
    ref="field"
    class="note-field"
    data-testid="editor"
    :value="shown"
    @input="onInput"
    @compositionend="onCompositionEnd"
  />
</template>

<style scoped>
.note-field {
  box-sizing: border-box;
  inline-size: 100%;
  block-size: 100%;
  padding: 0.875rem;
  border: 1px solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
  resize: none;
}
</style>
