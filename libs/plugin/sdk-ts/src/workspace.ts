import type { Component, Ref } from 'vue'
import type { JsonValue } from './json'
import type { Disposable, TextRange } from './types'
import type { Selector } from './texts'
import type { Severity } from './notices'
import type { ErrorCode, Result } from '@numen/result'

// NoteRef is one note of the vault: where it is filed, and what it is called.
export interface NoteRef {
  readonly path: string
  readonly title: string
}

// NoteType is what a note of the vault is: a note, or a type a plugin declares in its manifest.
export type NoteType = string

export const NOTE_TYPE: NoteType = 'note'

export interface NoteHeading {
  readonly text: string
  readonly level: number
  readonly line: number
}

// NoteRelation is how a related note is linked to the focused note.
export type NoteRelation = 'parent' | 'child' | 'jump' | 'sibling' | 'reference'

// LinkDirection tells which note wrote a text link: the note in focus ('outgoing'), the related note ('incoming'), or each of them ('both'). For a note found by depth 2 the note in focus is the one in its relatedTo.
export type LinkDirection = 'outgoing' | 'incoming' | 'both'

// LinkMarker is what a link record draws at the end that points at its target. A link without one draws nothing there.
export type LinkMarker = 'arrow'

// RelatedNote is one note joined to the note in focus. Its direction is present for a 'reference' only. Its relatedTo is the path of the related note it belongs to, set for a note found by depth 2 (its relation and direction are then relative to that note, not to the focus) and absent for a note related to the focus. A note found by depth 2 has no connection record, it may also be related to the focus, and its path can repeat in NoteGraph.related, once under each related note it belongs to. The records that join notes are in NoteGraph.noteConnections.
export interface RelatedNote {
  readonly path: string
  readonly title: string
  readonly relation: NoteRelation
  readonly type: NoteType
  readonly tabKind?: string
  readonly direction?: LinkDirection
  readonly relatedTo?: string
}

// NoteGraph is a note in focus, the notes joined to it, and one connection for every line drawn between
// them. A line joins the note in focus to a related note, or two related notes to each other. A connection of the
// hierarchy has the parent as its first note and the child as its second; a connection of jumps has the note drawn
// later as its first note.
export interface NoteGraph {
  readonly focus: NoteRef
  readonly focusType: NoteType
  readonly focusTabKind?: string
  readonly related: readonly RelatedNote[]
  readonly noteConnections: readonly NoteConnection[]
}

// VaultNotes is what a plugin reads of the notes of the vault, and writes to them.
export interface VaultNotes {
  // One graph for each path, in the order of the paths. A note the index does not know has a graph whose
  // focus path is empty and which relates nothing: it does not fail the other paths.
  listRelatedNotes(paths: readonly string[], depth?: 1 | 2): Promise<readonly NoteGraph[]>
  getHeadings(paths: readonly string[]): Promise<ReadonlyMap<string, readonly NoteHeading[]>>
  findNotes(query: string, limit?: number): Promise<readonly NoteRef[]>
  // A note made untitled at the root of the vault: its path, and empty where none was made.
  createUntitledNote(): Promise<string>
  // The prose of a note below its frontmatter, and why it could not be read: empty where it was.
  read(
    path: string,
  ): Promise<{ readonly body: string; readonly at?: string; readonly error?: string }>
  // Writes the prose below the frontmatter against the observed prose and file fingerprint, returning the
  // fingerprint of the saved note.
  writeBody(path: string, body: string, observed: { body: string; at: string }): Promise<string>
  // The frontmatter of the note at the path by its keys, and empty for a path holding no note.
  readProperties(path: string): Promise<Readonly<Record<string, JsonValue>>>
}

// NoteConnectionRole is what the second note of a connection is to the first: its parent, its child, or a jump.
// The role of the other note is derived by the core.
export type NoteConnectionRole = 'parent' | 'child' | 'jump'

// LinkRole is the role of a link as written: a NoteConnectionRole, a mention in prose, or an attachment.
export type LinkRole = NoteConnectionRole | 'ref' | 'attachment'

// NoteConnectionSide is the record one note writes about the other in a connection.
export interface NoteConnectionSide {
  readonly label: string
  readonly marker: LinkMarker | null
  readonly note: string
}

// NoteConnection is the relationship between two notes as a whole: up to two records, one written in each note.
export interface NoteConnection {
  readonly first: string
  readonly second: string
  readonly role: NoteConnectionRole | null
  readonly type: string
  readonly firstSide: NoteConnectionSide | null
  readonly secondSide: NoteConnectionSide | null
}

// RelationJoin is the record one note is made to write about another.
export interface RelationJoin {
  readonly role: NoteConnectionRole
  readonly type?: string
  readonly label?: string
  readonly marker?: LinkMarker
  readonly note?: string
}

// RelatedNoteRequest is a note to make joined to an existing one.
export interface RelatedNoteRequest {
  readonly from: string
  readonly role: NoteConnectionRole
  readonly title?: string
  readonly type?: string
  readonly marker?: LinkMarker
}

// Backlink is a link written in another note that points at a note.
export interface Backlink {
  readonly from: NoteRef
  readonly role: LinkRole | null
  readonly sourceRole: LinkRole | null
  readonly type: string
  readonly note: string
  readonly label: string
  readonly marker: LinkMarker | null
}

// RelationError is why an operation on relationships did not land: a vault error, a connection that is not one
// ('invalid'), a connection that would put a note above itself ('cycle'), or no free untitled name ('nameExhausted').
export type RelationError = ErrorCode | 'invalid' | 'cycle' | 'nameExhausted'

// VaultRelations is what a plugin reads and writes of the relationships between notes. The core derives the
// role each note writes and enforces the rules of the hierarchy.
export interface VaultRelations {
  readonly roles: readonly NoteConnectionRole[]
  // The relationship between two notes, restricted to the records of one type.
  getNoteConnection(
    first: string,
    second: string,
    type?: string,
  ): Promise<Result<NoteConnection, RelationError>>
  // Makes the records between two notes exactly the ones given, in both notes or in neither.
  saveNoteConnection(connection: NoteConnection): Promise<Result<void, RelationError>>
  // Removes the record one note writes about another and leaves the other note alone.
  deleteNoteConnectionSide(
    from: string,
    to: string,
    type?: string,
  ): Promise<Result<void, RelationError>>
  // Removes the records two notes write about each other.
  deleteNoteConnection(
    first: string,
    second: string,
    type?: string,
  ): Promise<Result<void, RelationError>>
  // Makes one note write a record about another and keeps the record the other note writes.
  join(from: string, to: string, side: RelationJoin): Promise<Result<void, RelationError>>
  // Makes a note joined to an existing one; the value is its path.
  createRelated(request: RelatedNoteRequest): Promise<Result<string, RelationError>>
  // The links written in other notes that point at a note.
  listBacklinks(path: string): Promise<readonly Backlink[]>
  // The wikilinks of a text, each raw form once. vault is the id of the vault the text belongs to;
  // a window that shows one vault may omit it.
  resolveLinks(text: string, vault?: string): Promise<readonly TextLink[]>
}

// TextLink is one wikilink of a text.
export interface TextLink {
  readonly raw: string
  readonly address: string
  readonly text: string
  readonly path: string
}

// FilePlacement is where a file opened from a tab is drawn: in the current pane, or in a split beside it.
export type FilePlacement = 'current' | 'split'

export interface OpenFileOptions {
  readonly title?: string
  readonly placement?: FilePlacement
  readonly line?: number
  readonly selector?: Selector
}

// MessageWriter writes one message under a name of its own, replacing what that name wrote last.
export type MessageWriter = (text: string, severity?: Severity) => void

// WorkspaceWindow is the state of the window a plugin's tabs are drawn in.
export interface WorkspaceWindow {
  readonly isReady: Readonly<Ref<boolean>>
  readonly openingPath: Readonly<Ref<string>>
  // The note the vault opens with, read from the vault again.
  readOpeningPath(): Promise<string>
  // The current day, with the day boundary set to the configured start hour.
  getToday(): string
}

// WorkspaceDragged is the paths of the files dragged inside the window.
export interface WorkspaceDragged {
  readonly paths: Readonly<Ref<readonly string[]>>
  setPaths(paths: readonly string[]): void
}

// WorkspaceFiles is how a plugin's tabs open the files of the vault.
export interface WorkspaceFiles {
  open(path: string, options?: OpenFileOptions): void
  // A file opened with the runs of its text marked.
  openAt(path: string, ranges: readonly TextRange[]): void
  // The tabs linked to tab `tabId` move to the path. False where none is linked to it.
  syncPath(tabId: string, path: string, title?: string): boolean
}

// WorkspaceMessages is what a plugin's tabs tell the user.
export interface WorkspaceMessages {
  showError(text: string): void
  // A writer of messages under the name given.
  getWriter(name: string): MessageWriter
}

// WorkspaceIcons is the icons the window draws.
export interface WorkspaceIcons {
  // The icon the window draws a command with, and nothing for a command it draws none for.
  getCommand(id: string): Component | null
  // The icon the window draws an entry of the vault with: a folder open or shut, a note by its type.
  getEntry(entry: VaultEntry | null, isOpen: boolean): Component
}

// WorkspaceHost is the window a plugin's tabs are drawn in.
export interface WorkspaceHost {
  readonly window: WorkspaceWindow
  readonly dragged: WorkspaceDragged
  readonly files: WorkspaceFiles
  readonly messages: WorkspaceMessages
  readonly icons: WorkspaceIcons
  // The note the most recently active tool tab depends on; empty strings when none.
  getNoteInFocus(): NoteRef
}

export interface VaultEntry {
  readonly path: string
  readonly name: string
  readonly isFolder: boolean
  readonly isNote: boolean
  readonly type: NoteType
  readonly tabKind?: string
  readonly modifiedAt?: number
  readonly isAbsent?: boolean
  readonly provider?: string
  readonly isDownloading?: boolean
  readonly downloadProgress?: number
}

// FileText is the text of a vault file and the fingerprint of the file it was read from.
export interface FileText {
  readonly text: string
  readonly at: string
}

// FileFailure is why a file was not read or written: a vault error, or 'changed' where the file changed at every
// attempt, so nothing was written.
export type FileFailure = ErrorCode | 'changed'

// VaultAttachments is the file access for attachments in an open vault.
export interface VaultAttachments extends Pick<VaultFiles, 'list' | 'watchDownloads'> {
  // The bytes of a file at a path relative to the root of the vault.
  readBytes(path: string): Promise<Result<Uint8Array, FileFailure>>
  // Creates a file and returns its vault path. A path already in use fails with alreadyExists.
  createBytes(path: string, content: Uint8Array): Promise<Result<string, FileFailure>>
}

// VaultFiles is what a plugin lists of the folders of the vault, and makes and moves in them.
export interface VaultFiles {
  list(folder: string): Promise<readonly VaultEntry[]>
  move(from: string, to: string): Promise<void>
  createFolder(path: string): Promise<void>
  // Each answers with the path of what was made, and empty where nothing was.
  createNote(folder: string): Promise<string>
  // The whole file as UTF-8 text, as it is on disk, with its fingerprint. A note is read with its frontmatter.
  readText(path: string): Promise<Result<FileText, FileFailure>>
  // Replaces the whole file with the text. The baseline is the `at` of a read or of the last write. A version of the
  // file that is not the baseline, or any version with null, is put beside the file in a conflict copy, unless it has
  // the same text. A file gone since the baseline fails with 'notFound'; null makes the file. The value is the `at` of
  // the file written.
  writeText(
    path: string,
    text: string,
    baseline: string | null,
  ): Promise<Result<string, FileFailure>>
  // Calls the handler with the paths whose download starts or ends; the files of those paths are listed again.
  watchDownloads?(handler: (paths: readonly string[]) => void): Disposable
}

// PathRename is a move of a file or a folder: the previous path and the new path.
export interface PathRename {
  readonly from: string
  readonly to: string
}

// normalizeName returns the comparison key for a vault name or path.
export function normalizeName(name: string): string {
  return name.normalize('NFC').toLowerCase()
}

// getFileName returns the file name: the last segment of its vault path.
export function getFileName(path: string): string {
  return path.split('/').pop() ?? path
}

// getFileStem returns the file name without its extension, which is what a link writes.
export function getFileStem(path: string): string {
  const file = getFileName(path)
  const dot = file.lastIndexOf('.')
  return dot > 0 ? file.slice(0, dot) : file
}

// getRenamedPath returns the new path of a file, or empty when no rename moved it or a folder above it.
export function getRenamedPath(renames: readonly PathRename[], path: string): string {
  const moved = renames.find((one) => path === one.from || path.startsWith(`${one.from}/`))
  return moved ? moved.to + path.slice(moved.from.length) : ''
}

// isNotePath reports whether a vault path is a note: a file whose extension is md, in any case. A
// file name without an extension is no note, as the when vectors of libs/shared/protocol/when.json derive it.
export function isNotePath(path: string): boolean {
  const name = getFileName(path)
  const dot = name.lastIndexOf('.')
  return dot > 0 && name.slice(dot + 1).toLowerCase() === 'md'
}
