import type { RowKind } from '@numen/mobile-ui'
import type { Result } from '@numen/result'
import { getLanguage } from '@numen/ui'

/** A file of the vault as the phone lists it. An absent file is listed and its bytes are not on the phone. */
export interface VaultFile {
  readonly path: string
  readonly title: string
  readonly folder: string
  readonly kind: RowKind
  readonly isNote: boolean
  readonly isAbsent: boolean
  /** When the file was last changed, in milliseconds since the Unix epoch; left out where the vault does not know it. */
  readonly modifiedUnixMs?: number
}

export type TextSearchMode = 'words' | 'meaning'

export type SearchExcerpt = readonly { readonly text: string; readonly isMatch: boolean }[]

export type TextSearchHits = ReadonlyMap<string, SearchExcerpt>

export type SearchScope = 'notes' | 'files' | 'chats' | 'all'

export interface CollectionHit {
  readonly pluginId: string
  readonly collection: string
  readonly sourceId: string
  readonly groupId: string
  readonly title: string
  readonly at: string
  readonly excerpt: SearchExcerpt
}

export interface SourceHits {
  readonly files: TextSearchHits
  readonly collections: readonly CollectionHit[]
}

/** The calls of the file service, and the search of the text of the files, in the window's own types. */
export interface FileApi {
  /** Every file of the vault, found by listing each folder from the root, ordered by title and then by path. */
  listVaultFiles(): Promise<readonly VaultFile[]>
  /** Downloads an absent file; the failure is a clause that says why. */
  fetchFile(path: string): Promise<Result<null>>
  /** Removes the bytes of a file from the phone; the vault keeps the file. */
  dropDownload(path: string): Promise<Result<null>>
  /** Opens a file on the phone in the app of the phone that shows its kind; returns whether an app opened it. */
  openInPhoneApp(path: string): Promise<Result<boolean>>
  /** The matching file paths and their best excerpts, in search order. */
  findText(
    query: string,
    signal: AbortSignal,
    mode: TextSearchMode,
  ): Promise<Result<TextSearchHits>>
  findSources?(
    query: string,
    signal: AbortSignal,
    mode: TextSearchMode,
    scope: SearchScope,
  ): Promise<Result<SourceHits>>
}

const NOTE_EXTENSION = '.md'

const KINDS: Readonly<Record<string, RowKind>> = {
  md: 'text',
  txt: 'text',
  pdf: 'document',
  epub: 'document',
  djvu: 'document',
  doc: 'document',
  docx: 'document',
  png: 'image',
  jpg: 'image',
  jpeg: 'image',
  gif: 'image',
  webp: 'image',
  heic: 'image',
  svg: 'image',
  mp3: 'audio',
  m4a: 'audio',
  wav: 'audio',
  ogg: 'audio',
  opus: 'audio',
  flac: 'audio',
}

function getFileKind(path: string, isNote: boolean): RowKind {
  if (isNote) return 'text'
  const extension = path.slice(path.lastIndexOf('.') + 1).toLowerCase()
  return path.includes('.') ? (KINDS[extension] ?? 'other') : 'other'
}

/** A file by its path: the title of a note is its name without `.md`, the folder is the path before the last slash. */
export function createVaultFile(path: string, isNote: boolean, isAbsent: boolean): VaultFile {
  const slash = path.lastIndexOf('/')
  const name = path.slice(slash + 1)
  return {
    path,
    title: isNote && name.endsWith(NOTE_EXTENSION) ? name.slice(0, -NOTE_EXTENSION.length) : name,
    folder: path.slice(0, Math.max(slash, 0)),
    kind: getFileKind(path, isNote),
    isNote,
    isAbsent,
  }
}

/** The title of the file at `path`, as the lists show it. */
export const getFileTitle = (path: string): string =>
  createVaultFile(path, path.endsWith(NOTE_EXTENSION), false).title

/** Orders files by title, and files of one title by path. */
export const compareVaultFiles = (first: VaultFile, second: VaultFile): number =>
  first.title.localeCompare(second.title, getLanguage()) ||
  first.path.localeCompare(second.path, getLanguage())
