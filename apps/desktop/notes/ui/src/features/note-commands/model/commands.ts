/**
 * The commands offered over the note in front, and what carries each out.
 */
import { runInBackground, win } from '@numen/ui'
import { type Command, type FeatureCommands } from '@/entities/command'
import {
  ARGUMENT,
  COMMAND,
  ROW,
  createRowKeys,
  flushTab,
  withWhen,
  type CommandInvocation,
  type CommandPlace,
  type Notes,
} from '@/shared/model/command'
import type { FileApi } from '@/entities/file'
import type { NoteApi, NoteCreator } from '@/entities/note'
import { formatError, getErrorWords } from '@/shared/api/errors'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { NoteConnectionRole } from '@numen/plugin-host'
import { formatNames, joinAll } from '../lib/voice'
import { t } from '@/shared/lib/t'

/** Where a command takes the window. */
export interface NoteNavigator {
  /** Shows a note in the plugin that displays notes. */
  travel(path: string): Promise<void>
  /** Every tab standing on a note moves to another one. */
  leave(from: string, to: string): Promise<void>
  /** The note the vault opens with. */
  getOpeningNote(): string
  /** The tab of a kind last in front, or a new one, shown at a path. */
  showTab(kind: string, path: string): void
}

/** What the commands over a note use of the window. */
export interface NoteCommandsDeps {
  readonly files: Pick<FileApi, 'getFileKinds' | 'removeFile'>
  readonly renameNote: NoteApi['renameNote']
  readonly making: NoteCreator
  readonly notes: Notes
  readonly navigator: NoteNavigator
  readonly writeMessage: MessageWriter
}

const getPlace = (invocation: CommandInvocation): CommandPlace | undefined => {
  const { selector, line } = invocation.target
  if (selector !== undefined) return { selector }
  return line === undefined ? undefined : { line }
}

const openFile = (invocation: CommandInvocation, deps: NoteCommandsDeps): void => {
  const file = invocation.target.path || invocation.target.file
  const placement = invocation.values?.[ARGUMENT.placement] === 'split' ? 'split' : 'current'
  deps.notes.openFile(file, invocation.target.title || file, placement, getPlace(invocation))
}

const revealFile = (invocation: CommandInvocation, deps: NoteCommandsDeps): void => {
  const kind = invocation.values?.[ARGUMENT.kind]
  if (kind) deps.navigator.showTab(kind, invocation.target.path)
}

const findNoteKind = async (path: string, deps: NoteCommandsDeps): Promise<string | undefined> => {
  try {
    return (await deps.files.getFileKinds([path])).get(path)?.tabKind
  } catch {
    return undefined
  }
}

const createNoteCommand = async (
  invocation: CommandInvocation,
  deps: NoteCommandsDeps,
  relation: NoteConnectionRole | null,
): Promise<string | void> => {
  if (!invocation.name) {
    if (invocation.target.isFolder) return deps.making.createUntitledNote(invocation.target.path)
    return
  }
  const made = await deps.making.createWithTitle(
    invocation.name,
    relation ? invocation.target.path : '',
    relation,
  )
  if (!made) return
  const { kind } = invocation.target
  if (made.path && kind && kind === (await findNoteKind(made.path, deps))) {
    deps.notes.openFile(made.path, made.title, 'split')
  } else if (made.path) {
    await deps.navigator.travel(made.path)
  } else {
    deps.writeMessage(t('notes.noStartNote'), 'warning')
  }
  return made.path
}

const renameNoteCommand = async (
  invocation: CommandInvocation,
  deps: NoteCommandsDeps,
): Promise<void> => {
  if (!invocation.name || invocation.name === invocation.target.title) return
  const tab = await flushTab(invocation.target.path, deps.notes)
  if (tab.isWaiting) return deps.writeMessage(t('notes.unresolvedConflict'), 'warning')
  const answer = await deps.renameNote(invocation.target.path, invocation.name)
  if (answer.ok) return
  if (answer.error === 'changed') return deps.writeMessage(t('notes.changedOnDisk'), 'warning')
  deps.writeMessage(getErrorWords(answer.error), 'error')
}

const removeFiles = async (
  invocation: CommandInvocation,
  deps: NoteCommandsDeps,
): Promise<void> => {
  const dangling: string[] = []
  const errors: string[] = []
  let isWaiting = false
  const opening = deps.navigator.getOpeningNote()

  for (const path of [invocation.target.path, ...invocation.target.others]) {
    const tab = await flushTab(path, deps.notes)
    if (tab.isWaiting) {
      isWaiting = true
      continue
    }
    const answer = await deps.files.removeFile(path)
    if (!answer.ok) {
      errors.push(getErrorWords(answer.error))
      continue
    }
    if (tab.tabId) deps.notes.close(tab.tabId, path)
    dangling.push(...answer.value.dangling)
    if (opening) await deps.navigator.leave(path, opening)
  }

  if (errors.length > 0) return deps.writeMessage(joinAll(...errors), 'error')
  if (isWaiting) return deps.writeMessage(t('notes.unresolvedConflict'), 'warning')
  deps.writeMessage(formatNames(t('notes.brokenLinks'), dangling), 'warning')
}

const copyPath = (invocation: CommandInvocation, deps: NoteCommandsDeps): void => {
  const clipboard = win.navigator.clipboard as Clipboard | undefined
  if (!clipboard) return
  runInBackground(clipboard.writeText(invocation.target.path), (error) =>
    deps.writeMessage(formatError(error), 'error'),
  )
}

const createOpenCommands = (): readonly Command[] => [
  {
    id: COMMAND.openFile,
    get text() {
      return t('commands.openNote')
    },
    group: 'note',
    ...withWhen('target.isNote'),
    also: ROW.openNoteBeside,
  },
  {
    id: ROW.openNoteBeside,
    command: COMMAND.openFile,
    values: { [ARGUMENT.placement]: 'split' },
    get text() {
      return t('commands.openNoteBeside')
    },
    group: 'note',
    ...withWhen('target.isNote'),
  },
  // The slots draw this command with the kind of place each entry names; the palette offers its rows.
  {
    id: COMMAND.revealFile,
    get text() {
      return t('commands.showNote')
    },
    group: 'note',
    when: 'target.isNote',
    isAvailable: () => false,
  },
]

const createRows = (agent: string): readonly Command[] => [
  ...createOpenCommands(),
  {
    id: COMMAND.createChildNote,
    get text() {
      return t('commands.createChildNote')
    },
    ...createRowKeys(COMMAND.createChildNote, agent),
    group: 'note',
    input: 'name',
    ...withWhen('target.isNote'),
  },
  {
    id: COMMAND.createParentNote,
    get text() {
      return t('commands.createParentNote')
    },
    group: 'note',
    input: 'name',
    ...withWhen('target.isNote'),
  },
  {
    id: COMMAND.createJumpNote,
    get text() {
      return t('commands.createJumpNote')
    },
    group: 'note',
    input: 'name',
    ...withWhen('target.isNote'),
  },
  {
    id: COMMAND.renameNote,
    get text() {
      return t('commands.renameNote')
    },
    group: 'note',
    input: 'name',
    ...withWhen('target.isNote'),
    getFieldText: (target) => target.title,
  },
  // The file moves to the vault's .trash folder, and restoring it is a move. Any file can go, a folder
  // cannot.
  {
    id: COMMAND.removeFile,
    get text() {
      return t('commands.moveToTrash')
    },
    group: 'note',
    ...withWhen('target.isNote || target.isFile'),
  },
  {
    id: COMMAND.copyFilePath,
    get text() {
      return t('commands.copyNotePath')
    },
    group: 'note',
    ...withWhen('target.isNote'),
  },
  {
    id: COMMAND.createNote,
    get text() {
      return t('commands.createNote')
    },
    ...createRowKeys(COMMAND.createNote, agent),
    group: 'window',
    iconName: 'file-plus',
    input: 'name',
    canOmitNameOverFolder: true,
    ...withWhen('window.isVaultReady'),
  },
]

/**
 * The commands over the note in front, and the one that makes a note. A command reached by Shift
 * and Enter on another one's row is declared too; the row it belongs to is the one that names it.
 */
export const createNoteCommands = (deps: NoteCommandsDeps, agent: string): FeatureCommands => ({
  commands: createRows(agent),
  handlers: {
    [COMMAND.openFile]: (invocation) => openFile(invocation, deps),
    [COMMAND.revealFile]: (invocation) => revealFile(invocation, deps),
    [COMMAND.createChildNote]: (invocation) => createNoteCommand(invocation, deps, 'child'),
    [COMMAND.createParentNote]: (invocation) => createNoteCommand(invocation, deps, 'parent'),
    [COMMAND.createJumpNote]: (invocation) => createNoteCommand(invocation, deps, 'jump'),
    [COMMAND.createNote]: (invocation) => createNoteCommand(invocation, deps, null),
    [COMMAND.renameNote]: (invocation) => renameNoteCommand(invocation, deps),
    [COMMAND.removeFile]: (invocation) => removeFiles(invocation, deps),
    [COMMAND.copyFilePath]: (invocation) => copyPath(invocation, deps),
  },
})
