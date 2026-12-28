/**
 * The openers that display a vault file.
 *
 * A note opens in the tab kind the core chooses for it. A note no tab kind takes and
 * any other file open in the reader the core selects for their content type, which a
 * plugin registers by extension. A tab kind registers how it opens a file and holds no
 * file state.
 */
import type { Component } from 'vue'
import type { Selector } from '@numen/plugin-host'
import type { FileKind } from '@/shared/model/fileTypes'
import type { TextRange } from '@/shared/lib/textRange'

/** Where a file opens: in the current pane or in a split. */
export type FilePlacement = 'current' | 'split'

interface OpenPlacement {
  where?: FilePlacement | undefined
  line?: number | undefined
  selector?: Selector | undefined
}

/**
 * Opens a file in one editor. `line` is a position inside the file; its
 * interpretation belongs to the editor.
 */
type FileOpener = (path: string, title: string, options?: FilePlacement | OpenPlacement) => void

import type { SourceReader } from '../lib/kinds'
import type { DownloadTabs } from './createDownloadTabs'
export type { SourceReader }

/**
 * The vault queries the window uses to open a file, and the starts of the plugins whose tab kind or
 * reader opens it, which register them as they start.
 */
export interface FileOpenerDeps {
  readFileKinds(paths: readonly string[]): Promise<ReadonlyMap<string, FileKind>>
  reconcileTab?(path: string, newKind: string): Promise<void>
  startTabKind?(kind: string): Promise<void>
  startExtensionReader?(extension: string): Promise<void>
  /** Whether the bytes of the file are not on this device. */
  isFileAbsent?(path: string): Promise<boolean>
  /** Brings the bytes of an absent file onto this device; rejects with the reason to show. */
  fetchFile?(path: string): Promise<void>
  downloadTabs?: DownloadTabs
  /** Records why a file that may be a note opens in the reader of its extension. */
  reportReaderFallback?(path: string, fallback: ReaderFallback): void
}

/**
 * Why a file opens in the reader of its extension where a note editor could take it: the core knows
 * no kind of the path, the core names it a note with no tab kind, or no editor of its tab kind is
 * registered after the plugin of the kind was started.
 */
export type ReaderFallback =
  | { readonly reason: 'no-file-kind' }
  | { readonly reason: 'no-tab-kind' }
  | { readonly reason: 'no-editor'; readonly tabKind: string }

/** A reader registered for an extension, with the icon its files carry. */
interface ExtensionReader {
  readonly read: SourceReader
  readonly icon: Component | undefined
}

/** The lower-case extension of the file name of the path, empty where the name has none. */
export const getExtension = (path: string): string => {
  // Stryker disable next-line LogicalOperator: split('/').pop() on a string always returns a string.
  const name = path.split('/').pop() ?? path
  const dot = name.lastIndexOf('.')
  // Stryker disable next-line StringLiteral: fallback when a filename has no extension matches no registered extension.
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : ''
}

const fetchFileKind = async (vault: FileOpenerDeps, path: string): Promise<FileKind | null> => {
  return (await vault.readFileKinds([path])).get(path) ?? null
}

const downloadFile = async (
  vault: FileOpenerDeps,
  path: string,
  title: string,
): Promise<boolean> => {
  if (!vault.fetchFile || !(await vault.isFileAbsent?.(path))) return true
  const { downloadTabs } = vault
  if (downloadTabs && !(await downloadTabs.start(path, title))) return false
  try {
    await vault.fetchFile(path)
  } catch (error) {
    downloadTabs?.fail(path, error)
    return false
  }
  if (!downloadTabs || downloadTabs.isOpen(path)) return true
  downloadTabs.finish(path)
  return false
}

const openDownloadedFile = async (
  vault: FileOpenerDeps,
  path: string,
  open: () => Promise<void>,
): Promise<void> => {
  try {
    await open()
  } catch (error) {
    vault.downloadTabs?.fail(path, error)
    throw error
  }
  vault.downloadTabs?.finish(path)
}

type NoteTarget = { readonly tabKind: string } | { readonly fallback: ReaderFallback | null }

const findNoteTarget = (kind: FileKind | null): NoteTarget => {
  if (!kind) return { fallback: { reason: 'no-file-kind' } }
  if (!kind.isNote) return { fallback: null }
  if (!kind.tabKind) return { fallback: { reason: 'no-tab-kind' } }
  return { tabKind: kind.tabKind }
}

interface NoteOpening {
  readonly path: string
  readonly kind: FileKind | null
  readonly title: string
  readonly placement?: OpenPlacement | undefined
}

const openNote = async (
  vault: FileOpenerDeps,
  editors: ReadonlyMap<string, FileOpener>,
  note: NoteOpening,
): Promise<boolean> => {
  const target = findNoteTarget(note.kind)
  if (!('tabKind' in target)) {
    if (target.fallback) vault.reportReaderFallback?.(note.path, target.fallback)
    return false
  }
  const { tabKind } = target
  if (!editors.has(tabKind)) await vault.startTabKind?.(tabKind)
  const editor = editors.get(tabKind)
  if (!editor) {
    vault.reportReaderFallback?.(note.path, { reason: 'no-editor', tabKind })
    return false
  }
  await vault.reconcileTab?.(note.path, tabKind)
  const { selector: _selector, ...rest } = note.placement ?? {}
  editor(note.path, note.title, rest)
  return true
}

export function createFileOpeners(vault: FileOpenerDeps) {
  /** How each tab kind opens a file, by the kind. */
  const editors = new Map<string, FileOpener>()

  /** The reader of each extension, as the core chose it for the extension's content type. */
  const extensionReaders = new Map<string, ExtensionReader>()

  /** A tab kind registers how it opens a file. */
  const registerEditor = (kind: string, open: FileOpener): (() => void) => {
    editors.set(kind, open)
    return () => {
      if (editors.get(kind) === open) editors.delete(kind)
    }
  }

  /** A reader takes the files of an extension, which carry its icon. */
  const registerExtensionReader = (
    extension: string,
    read: SourceReader,
    icon?: Component,
  ): (() => void) => {
    const ext = (extension.startsWith('.') ? extension.slice(1) : extension).toLowerCase()
    const entry: ExtensionReader = { read, icon }
    extensionReaders.set(ext, entry)
    return () => {
      if (extensionReaders.get(ext) === entry) extensionReaders.delete(ext)
    }
  }

  /** The icon of the reader that opens a file, and nothing where none does. */
  const findFileIcon = (path: string): Component | undefined =>
    extensionReaders.get(getExtension(path))?.icon

  /**
   * Opens a file in its reader at a place, with text ranges highlighted, once the plugin of the reader
   * has started; a file with no reader is not opened.
   */
  const readFile = async (
    path: string,
    selector: Selector | null,
    ranges?: readonly TextRange[],
  ): Promise<void> => {
    const extension = getExtension(path)
    if (!extensionReaders.has(extension)) await vault.startExtensionReader?.(extension)
    const reader = extensionReaders.get(extension)
    if (!reader) return
    if (ranges) reader.read(path, selector, ranges)
    else reader.read(path, selector)
  }

  /**
   * Opens a file: a note in the tab kind the core chose for it, a note no tab kind takes and any
   * other file in its reader at the given selector. A failed kind query rejects and opens nothing.
   */
  const openFile = async (
    path: string,
    title = '',
    options?: FilePlacement | OpenPlacement,
  ): Promise<void> => {
    const placement = typeof options === 'string' ? { where: options } : options
    if (!(await downloadFile(vault, path, title))) return
    await openDownloadedFile(vault, path, async () => {
      const kind = await fetchFileKind(vault, path)
      if (await openNote(vault, editors, { path, kind, title, placement })) return
      await readFile(path, placement?.selector ?? null)
    })
  }

  /** Opens a file at ranges of its text: a note in its editor, whole, any other file in its reader. */
  const openFileAt = async (path: string, spans: readonly TextRange[]): Promise<void> => {
    if (!(await downloadFile(vault, path, ''))) return
    await openDownloadedFile(vault, path, async () => {
      const kind = await fetchFileKind(vault, path)
      if (await openNote(vault, editors, { path, kind, title: '' })) return
      await readFile(path, null, spans)
    })
  }

  return {
    registerEditor,
    registerExtensionReader,
    findFileIcon,
    openFile,
    openFileAt,
  }
}

/** The openers the window uses to display files. */
export type FileOpeners = ReturnType<typeof createFileOpeners>
