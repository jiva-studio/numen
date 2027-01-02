/**
 * Reactive CodeMirror editor instance management.
 */
import { doc } from '@numen/ui'
import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'
import type { Extension } from '@codemirror/state'
import { EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import type { EditorChange } from '../lib/change/change'
import { createProseExtension } from '../lib/config/prose'
import {
  extensionsCompartment,
  proseCompartment,
  previewCompartment,
  createEditableExtension,
  editableCompartment,
  getLineNumbersExtension,
  getTabSizeExtension,
  getWrapExtension,
  lineNumbersCompartment,
  createPreviewExtension,
  setup,
  showChange,
  changeCompartment,
  tabSizeCompartment,
  wrapCompartment,
} from './setup'
import { addressOpener, addressResolver, saveHandler, titleHandler } from '../lib/outside'
import { createOutsideText } from './outsideText'

interface EditorConfiguration {
  readonly prose: Extension
  readonly extensions: Extension | undefined
}

export interface EditorProps {
  isLive?: boolean | undefined
  isReadonly?: boolean | undefined
  placeholder?: string | undefined
  name?: string | undefined
  keys?: string | undefined
  change?: EditorChange | null | undefined
  resolve?: ((address: string) => string) | undefined
  extensions?: Extension | EditorConfiguration | undefined
  isSoftWrap?: boolean | undefined
  hasLineNumbers?: boolean | undefined
  tabSize?: number | undefined
}

interface EditorEmit {
  (event: 'open', address: string): void
  (event: 'save'): void
  (event: 'title-in-view', isInView: boolean): void
}

export interface EditorStateOptions {
  readonly host: Ref<HTMLElement | null>
  readonly props: EditorProps
  readonly text: Ref<string>
  readonly keysId: string
  readonly emit: EditorEmit
  readonly shouldSoftWrap?: () => boolean | undefined
  readonly shouldShowLineNumbers?: () => boolean | undefined
  readonly getTabSize?: () => number | undefined
}

function createSettingReaders(options: EditorStateOptions) {
  return {
    readSoftWrap: (): boolean | undefined =>
      options.shouldSoftWrap ? options.shouldSoftWrap() : options.props.isSoftWrap,
    readLineNumbers: (): boolean | undefined =>
      options.shouldShowLineNumbers
        ? options.shouldShowLineNumbers()
        : options.props.hasLineNumbers,
    readTabSize: (): number | undefined =>
      options.getTabSize ? options.getTabSize() : options.props.tabSize,
  }
}

type SettingReaders = ReturnType<typeof createSettingReaders>

function releaseFocus(view: EditorView): void {
  const active = view.root.activeElement
  if (active instanceof HTMLElement && view.dom.contains(active)) active.blur()
}

function getConfiguration(value: EditorProps['extensions']) {
  if (value && 'prose' in value) return value
  return { extensions: value, prose: undefined }
}

function watchConfiguration(
  props: EditorProps,
  readers: SettingReaders,
  getView: () => EditorView | null,
): void {
  watch(
    () => props.isLive,
    (on) =>
      getView()?.dispatch({
        effects: previewCompartment.reconfigure(createPreviewExtension(on ?? true)),
      }),
  )

  watch(
    () => props.isReadonly,
    (off) => {
      const view = getView()
      if (off && view) releaseFocus(view)
      view?.dispatch({ effects: editableCompartment.reconfigure(createEditableExtension(!off)) })
    },
  )

  watch(
    () => props.change,
    (change) =>
      getView()?.dispatch({ effects: changeCompartment.reconfigure(showChange(change ?? null)) }),
  )

  watch(
    () => props.extensions,
    (next, previous) => {
      const { extensions, prose } = getConfiguration(next)
      const before = getConfiguration(previous)
      const effects = []
      if (extensions !== before.extensions)
        effects.push(extensionsCompartment.reconfigure(extensions ?? []))
      if (prose !== before.prose)
        effects.push(proseCompartment.reconfigure(prose ?? createProseExtension()))
      getView()?.dispatch({ effects })
    },
  )

  watch(readers.readSoftWrap, (softWrap) =>
    getView()?.dispatch({
      effects: wrapCompartment.reconfigure(getWrapExtension(softWrap ?? true)),
    }),
  )

  watch(readers.readLineNumbers, (show) =>
    getView()?.dispatch({
      effects: lineNumbersCompartment.reconfigure(getLineNumbersExtension(show ?? false)),
    }),
  )

  watch(readers.readTabSize, (tabSize) =>
    getView()?.dispatch({
      effects: tabSizeCompartment.reconfigure(getTabSizeExtension(tabSize ?? 2)),
    }),
  )
}

function createLineRequests(getView: () => EditorView | null) {
  let owed: { readonly line: number; readonly settle: () => void } | null = null

  const apply = (): void => {
    const view = getView()
    if (!owed || !view || view.state.doc.length === 0) return
    const { line, settle } = owed
    owed = null
    const lineNumber = Math.min(Math.max(Math.trunc(line), 0) + 1, view.state.doc.lines)
    const { from } = view.state.doc.line(lineNumber)
    view.dispatch({
      selection: { anchor: from },
      effects: EditorView.scrollIntoView(from, { y: 'start' }),
    })
    view.focus()
    settle()
  }

  return {
    apply,
    cancel: (): void => {
      owed?.settle()
      owed = null
    },
    reveal: (line: number): Promise<void> =>
      new Promise((resolve) => {
        owed?.settle()
        owed = { line, settle: resolve }
        apply()
      }),
  }
}

export function useEditor(options: EditorStateOptions) {
  let view: EditorView | null = null
  let ownerText: string | null = null
  const lines = createLineRequests(() => view)
  const outside = createOutsideText(() => view)

  const readers = createSettingReaders(options)

  onMounted(() => {
    if (!options.host.value) return
    const rootNode = options.host.value.getRootNode()
    const root =
      rootNode instanceof Document ||
      (typeof ShadowRoot !== 'undefined' && rootNode instanceof ShadowRoot)
        ? rootNode
        : doc
    view = new EditorView({
      parent: options.host.value,
      root,
      state: EditorState.create({
        doc: options.text.value,
        extensions: [
          setup({
            isLivePreview: options.props.isLive,
            readonly: options.props.isReadonly,
            placeholder: options.props.placeholder,
            name: options.props.name,
            describedBy: options.keysId,
            change: options.props.change,
            ...getConfiguration(options.props.extensions),
            softWrap: readers.readSoftWrap(),
            lineNumbers: readers.readLineNumbers(),
            tabSize: readers.readTabSize(),
          }),
          addressResolver.of((address) => options.props.resolve?.(address) ?? address),
          addressOpener.of((address) => options.emit('open', address)),
          saveHandler.of(() => options.emit('save')),
          titleHandler.of((isInView) => options.emit('title-in-view', isInView)),
          EditorView.updateListener.of((update) => {
            if (!update.docChanged) return
            ownerText = outside.readText(update)
            options.text.value = ownerText
          }),
        ],
      }),
    })
    lines.apply()
  })

  onBeforeUnmount(() => {
    outside.cancel()
    view?.destroy()
    view = null
    lines.cancel()
  })

  watch(options.text, (newText) => {
    if (!view || newText === ownerText) return
    outside.put(view, newText)
    ownerText = newText
    lines.apply()
  })

  watchConfiguration(options.props, readers, () => view)

  const focus = (): boolean => {
    if (!view) return false
    view.focus()
    return true
  }

  const measure = (): void => {
    view?.requestMeasure()
  }

  return {
    focus,
    measure,
    reveal: lines.reveal,
  }
}
