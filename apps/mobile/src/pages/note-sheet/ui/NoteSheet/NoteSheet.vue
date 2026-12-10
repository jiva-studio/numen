<script setup lang="ts">
/**
 * One note on the phone, as plain text until the note editor view is mounted here. It draws the prose it is
 * given, takes the focus once the note is read, and says what the person did.
 */
import { useTemplateRef, watch } from 'vue'
import NoteBar from '../NoteBar/NoteBar.vue'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ path: string; prose: string; isReading: boolean }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'change', prose: string): void
  (event: 'keep'): void
  (event: 'close'): void
}>()

/* --------------------------------- State ---------------------------------- */
const editor = useTemplateRef<HTMLTextAreaElement>('editor')

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => props.isReading,
  (isReading) => {
    if (!isReading) editor.value?.focus()
  },
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onInput(event: Event): void {
  if (event.target instanceof HTMLTextAreaElement) emit('change', event.target.value)
}
</script>

<template>
  <div class="note">
    <NoteBar :path="path" :is-reading="isReading" @close="emit('close')" @keep="emit('keep')" />
    <div class="note__prose">
      <textarea
        ref="editor"
        :value="prose"
        class="note__text"
        :aria-label="WORDS.note"
        :readonly="isReading"
        data-testid="editor"
        @input="onInput"
      />
    </div>
  </div>
</template>

<style scoped>
/* The note covers the underlying screen and is a column: the toolbar, then the prose. */
.note {
  position: fixed;
  inset: 0;
  z-index: var(--numen-lift-sheet);
  display: flex;
  flex-direction: column;
  background: var(--numen-surface);
}

.note__prose {
  flex: 1;
  min-block-size: 0;
}

.note__text {
  box-sizing: border-box;
  inline-size: 100%;
  block-size: 100%;
  padding: var(--numen-gutter);
  border: none;
  resize: none;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-reading-size);
  line-height: var(--numen-line-height-loose);
}

.note__text:focus {
  outline: none;
}
</style>
