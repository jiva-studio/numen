<script setup lang="ts">
/**
 * Markdown, written and read in the same place.
 *
 * The text in the editor is the text of the file, character for character;
 * nothing here rewrites typed content. Only the rendering of a construct
 * changes: away from the caret it is rendered formatted, and at the caret its
 * markup characters are shown.
 */
import { useId, useTemplateRef } from 'vue'
import { WORDS as words } from '../../words'
import { useEditor } from '../model/editor'
import type { EditorProps } from './Editor.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<EditorProps>(), {
  isLive: true,
  isReadonly: false,
  placeholder: words.editorPlaceholder,
  name: words.editorName,
  keys: words.editorKeys,
  change: null,
  extensions: () => [],
  isSoftWrap: true,
  hasLineNumbers: false,
  tabSize: 2,
})

const text = defineModel<string>({ default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  /** A rendered link was followed. */
  (event: 'open', address: string): void
  /** The user pressed `Ctrl+S` to save the text now. */
  (event: 'save'): void
  /** The heading the text starts with came into view or left it; false for a text without one. */
  (event: 'title-in-view', isInView: boolean): void
}>()

defineExpose({
  /** Take the keyboard. False while there is no editor yet to take it. */
  focus: () => editor.focus(),
  /**
   * Remeasure the editor. An editor rendered while hidden has no measurements;
   * the caller signals when it is visible.
   */
  measure: () => editor.measure(),
  /**
   * Put the caret on one line of the prose and bring it into sight. Lines are
   * counted from the first line of the prose, and one past the end lands on the
   * last line there is.
   */
  reveal: (line: number) => editor.reveal(line),
})

/* ---------------------------------- State --------------------------------- */
const host = useTemplateRef<HTMLElement>('host')

/** What the words about the keyboard are addressed by, this editor's alone. */
const keysId = `${useId()}-keys`

const editor = useEditor({
  host,
  props,
  text,
  keysId,
  emit,
  shouldSoftWrap: () => props.isSoftWrap,
  shouldShowLineNumbers: () => props.hasLineNumbers,
  getTabSize: () => props.tabSize,
})
</script>

<template>
  <div ref="host" class="editor numen text-ink h-full min-h-0 overflow-auto font-sans text-base">
    <!-- Read out as the keyboard arrives, which is the one moment a person
         needs to know how to get away again. -->
    <span :id="keysId" class="sr-only">{{ keys }}</span>
  </div>
</template>

<style scoped>
/* The prose being edited is selectable; the caret and the clipboard operate
   on it. */
.editor {
  user-select: text;
  -webkit-user-select: text;
}
</style>

<style>
/* Text selection is suspended while a splitter is being dragged. */
[data-resizing] .editor .cm-content {
  user-select: none;
  -webkit-user-select: none;
}
</style>
