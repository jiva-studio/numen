import { computed, onMounted, ref, watch, type Ref } from 'vue'
import { editorNotePath, type EditorHandle, type NoteTabState } from '@numen/plugin-sdk'
import { createWikilinkExtension } from '../lib/wikilinks'
import { t } from '../lib/t'
import type { Extension } from '@codemirror/state'

export interface DocumentOptions {
  readonly modelValue?: string
  readonly path?: string
  readonly errorMessage?: string
  readonly state?: NoteTabState | undefined
}

export interface DocumentEmit {
  (e: 'update:modelValue', value: string): void
  (e: 'save'): void
  (e: 'change', value: string): void
}

function getNoteState(props: DocumentOptions): NoteTabState | undefined {
  return props.state && 'body' in props.state ? props.state : undefined
}

function getDocumentPath(props: DocumentOptions): string {
  return props.path || props.state?.path || ''
}

/** The extensions the caller passes, else the wikilink completion over the notes the host offers, then those other plugins add. */
export function getEditorExtensions(
  props: DocumentOptions & { readonly extensions?: Extension | readonly Extension[] | undefined },
  added: readonly Extension[],
): Extension | undefined {
  const links = props.state?.wikilinks
  let own: Extension | undefined
  if (props.extensions) own = props.extensions as Extension
  else if (links) own = createWikilinkExtension(links)
  const local = props.state?.extensions
  if (added.length === 0 && !local) return own
  const withPath = [editorNotePath.of(getDocumentPath(props)), ...added]
  if (local) withPath.push(local)
  return own ? [own, ...withPath] : withPath
}

export function useMarkdownDocument(
  props: DocumentOptions,
  emit: DocumentEmit,
  editorRef: Ref<EditorHandle | null>,
) {
  const activePath = computed(() => getDocumentPath(props))

  const getInitialBody = (): string => props.modelValue || getNoteState(props)?.body.value || ''

  /** A host tab supplies the body from its store, empty prose included. */
  const isHostOwned = (): boolean => getNoteState(props) !== undefined

  const docContent = ref(getInitialBody())
  const initialContent = ref(getInitialBody())
  const rejectedBaseline = ref<string>()
  const hasRejectedEdit = computed(() => rejectedBaseline.value !== undefined)

  const isDirty = computed(() => docContent.value !== initialContent.value)

  const isLoading = computed(() => getNoteState(props)?.isLoading.value === true)

  const displayErrorMessage = computed<string>(() => {
    if (hasRejectedEdit.value) return t('conflict.changed')
    return props.errorMessage?.trim() || getNoteState(props)?.errorMessage.value.trim() || ''
  })

  watch(getInitialBody, (next) => {
    if (hasRejectedEdit.value) return
    if ((next || isHostOwned()) && next !== docContent.value) {
      docContent.value = next
      initialContent.value = next
    }
  })

  watch(editorRef, (editor) => getNoteState(props)?.attachEditor?.(editor), { immediate: true })

  onMounted(() => {
    getNoteState(props)?.attachEditor?.(editorRef.value)
  })

  watch(activePath, (newPath, oldPath) => {
    if (oldPath !== undefined && newPath !== oldPath) {
      setContent(getInitialBody())
    }
  })

  function onUpdateModelValue(value: string) {
    if (value === docContent.value) return
    const observed = rejectedBaseline.value ?? docContent.value
    docContent.value = value
    if (getNoteState(props)?.updateBody(value, observed) === false) {
      rejectedBaseline.value = observed
      return
    }
    rejectedBaseline.value = undefined
    emit('update:modelValue', value)
    emit('change', value)
  }

  function onSave() {
    if (hasRejectedEdit.value) return
    initialContent.value = docContent.value
    emit('save')
    getNoteState(props)?.save()
  }

  function setContent(value: string) {
    rejectedBaseline.value = undefined
    docContent.value = value
    initialContent.value = value
  }

  return {
    docContent,
    isDirty,
    isLoading,
    displayErrorMessage,
    rejected: { hasRejectedEdit, restoreBody: () => setContent(getInitialBody()) },
    onUpdateModelValue,
    onSave,
    setContent,
  }
}
