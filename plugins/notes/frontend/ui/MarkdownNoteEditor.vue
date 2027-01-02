<script setup lang="ts">
/**
 * The editor of a note tab: its Markdown prose in CodeMirror 6.
 */
import { computed, ref, useTemplateRef, watch } from 'vue'
import { Editor } from '../editor'
import type { EditorHandle } from '@numen/plugin-sdk'
import { getEditorExtensions, useMarkdownDocument } from '../model/useMarkdownDocument'
import { Button } from '@numen/ui'
import { t } from '../lib/t'
import type { MarkdownNoteEditorProps } from './MarkdownNoteEditor.types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<MarkdownNoteEditorProps>(), {
  modelValue: '',
  path: '',
  errorMessage: '',
  isReadOnly: false,
  tabSize: undefined,
  extensions: undefined,
  state: undefined,
  environment: undefined,
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  'update:modelValue': [value: string]
  save: []
  open: [url: string]
  change: [value: string]
}>()

defineExpose({
  focus: () => editorRef.value?.focus?.() ?? false,
  measure: () => editorRef.value?.measure?.(),
  reveal: (line: number) => editorRef.value?.reveal?.(line) ?? Promise.resolve(),
  get isDirty() {
    return isDirty.value
  },
  getContent: () => docContent.value,
  setContent: (value: string) => setContent(value),
})

/* --------------------------------- State ---------------------------------- */
const editorRef = useTemplateRef<EditorHandle>('editorRef')
const isDismissed = ref(false)

const {
  docContent,
  isDirty,
  isLoading,
  displayErrorMessage,
  rejected: { hasRejectedEdit, restoreBody },
  onUpdateModelValue,
  onSave,
  setContent,
} = useMarkdownDocument(props, emit, editorRef)

const editorExtensions = computed(() => {
  const plugins = props.environment?.extensions
  const extensions = getEditorExtensions(props, plugins?.list.value ?? [])
  return plugins ? { extensions, prose: plugins.prose.value } : extensions
})
const editorPreferences = computed(() => props.environment?.preferences.value)

const fileConflict = computed(() => props.state?.fileConflict?.value ?? null)
const hasUnsavedText = computed(() => props.state?.hasUnsavedText?.value ?? false)

const DEFAULT_TAB_SIZE = 2
const tabSize = computed(() => props.tabSize ?? DEFAULT_TAB_SIZE)

/* --------------------------------- Hooks ---------------------------------- */
watch(displayErrorMessage, () => {
  isDismissed.value = false
})

/* -------------------------------- Handlers -------------------------------- */
function onKeep() {
  props.state?.keepMine?.()
}

function onRetry() {
  if (hasUnsavedText.value && props.state?.keepMine) {
    props.state.keepMine()
    return
  }
  onSave()
}

function onTake() {
  if (hasRejectedEdit.value) {
    restoreBody()
    return
  }
  props.state?.takeFile?.()
}

function onDismiss() {
  isDismissed.value = true
}

function onTitleInView(isInView: boolean) {
  props.state?.updateTitleInView?.(isInView)
}

function onOpen(url: string) {
  emit('open', url)
  props.state?.followLink?.(url)
}
</script>

<template>
  <div class="markdown-note-editor note">
    <div v-if="fileConflict" class="caution" role="alert">
      <span class="caution__text">{{ t('conflict.gone') }}</span>
      <Button size="small" @click="onKeep">{{ t('conflict.makeAgain') }}</Button>
      <Button v-if="hasUnsavedText" size="small" @click="onTake">{{ t('conflict.take') }}</Button>
    </div>
    <div
      v-else-if="displayErrorMessage && (!isDismissed || hasRejectedEdit)"
      class="caution"
      role="alert"
    >
      <span class="caution__text">{{ displayErrorMessage }}</span>
      <Button v-if="hasRejectedEdit" size="small" @click="onTake">
        {{ t('conflict.restore') }}
      </Button>
      <Button
        v-else-if="state && (!state.isReadOnly?.value || hasUnsavedText)"
        size="small"
        @click="onRetry"
      >
        {{ t('conflict.retry') }}
      </Button>
      <Button v-if="hasUnsavedText && !hasRejectedEdit" size="small" @click="onTake">
        {{ t('conflict.take') }}
      </Button>
      <button
        v-if="!hasRejectedEdit"
        type="button"
        class="caution__dismiss"
        :aria-label="t('banner.dismiss')"
        @click="onDismiss"
      >
        &times;
      </button>
    </div>
    <Editor
      v-if="editorPreferences"
      ref="editorRef"
      :model-value="docContent"
      is-live
      :is-readonly="isReadOnly || state?.isReadOnly?.value === true || isLoading"
      :is-soft-wrap="editorPreferences.softWrap"
      :has-line-numbers="editorPreferences.lineNumbers"
      :tab-size="tabSize"
      v-bind="editorExtensions ? { extensions: editorExtensions } : {}"
      class="markdown-note-editor__pane note__text"
      @update:model-value="onUpdateModelValue"
      @save="onSave"
      @open="onOpen"
      @title-in-view="onTitleInView"
    />
  </div>
</template>

<style scoped>
.markdown-note-editor {
  display: flex;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
}

.caution {
  --caution-gap: 0.5rem;
  --caution-pad-block: 0.4rem;
  --caution-pad-inline: 1rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--caution-gap);
  margin: 0;
  padding: var(--caution-pad-block) var(--caution-pad-inline);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-text-2);
  background-color: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
  overflow-wrap: break-word;
}

.caution__text {
  flex: 1;
}

.caution__dismiss {
  --dismiss-pad-block: 0.125rem;
  --dismiss-pad-inline: 0.375rem;
  --dismiss-text: var(--numen-title-size);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: var(--dismiss-pad-block) var(--dismiss-pad-inline);
  background: transparent;
  border: none;
  color: inherit;
  font-size: var(--dismiss-text);
  line-height: var(--numen-line-height-none);
  cursor: pointer;
  border-radius: var(--numen-radius-pill);
  opacity: 0.8;
}

.caution__dismiss:hover {
  opacity: 1;
  background-color: var(--numen-highlight);
}

.markdown-note-editor__pane {
  flex: 1;
  min-block-size: 0;
  overflow: auto;
}
</style>
