/**
 * The commands over files and folders: make a folder, move a file, and open a document in a tab.
 */
import { type FeatureCommands } from '@/entities/command'
import {
  COMMAND,
  ROW,
  flushTab,
  withWhen,
  type CommandInvocation,
  type Notes,
} from '@/shared/model/command'
import type { DownloadRegistry, FileApi } from '@/entities/file'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { formatError, getErrorWords } from '@/shared/api/errors'
import { generateUniqueName } from '@/shared/lib/paths'
import { t } from '@/shared/lib/t'

/** What the commands over files use of the window. */
export interface FileCommandsDeps {
  readonly files: Pick<FileApi, 'createFolder' | 'dropDownload' | 'listFiles' | 'moveFile'>
  readonly downloads: Pick<DownloadRegistry, 'fetch'>
  readonly notes: Notes
  readonly writeMessage: MessageWriter
}

const moveFileCommand = async (
  invocation: CommandInvocation,
  deps: FileCommandsDeps,
): Promise<void> => {
  if (!invocation.name || invocation.name === invocation.target.path) return
  const tab = await flushTab(invocation.target.path, deps.notes)
  if (tab.isWaiting) return deps.writeMessage(t('notes.unresolvedConflict'), 'warning')
  const answer = await deps.files.moveFile(invocation.target.path, invocation.name)
  if (answer.ok) return
  if (answer.error === 'alreadyExists') {
    return deps.writeMessage(t('files.alreadyExists'), 'error')
  }
  deps.writeMessage(getErrorWords(answer.error), 'error')
}

const downloadFileCommand = async (
  invocation: CommandInvocation,
  deps: FileCommandsDeps,
): Promise<void> => {
  try {
    await deps.downloads.fetch(invocation.target.path)
  } catch (error) {
    deps.writeMessage(formatError(error), 'error')
  }
}

const dropDownloadCommand = async (
  invocation: CommandInvocation,
  deps: FileCommandsDeps,
): Promise<void> => {
  try {
    await deps.files.dropDownload(invocation.target.path)
  } catch (error) {
    deps.writeMessage(formatError(error), 'error')
  }
}

const getUntitledFolderPath = async (
  invocation: CommandInvocation,
  deps: FileCommandsDeps,
): Promise<string> => {
  if (!invocation.target.isFolder) return ''
  const existing = (await deps.files.listFiles(invocation.target.path)).map((one) => one.name)
  const name = generateUniqueName(existing, t('files.newFolder'))
  return invocation.target.path ? `${invocation.target.path}/${name}` : name
}

const createFolderCommand = async (
  invocation: CommandInvocation,
  deps: FileCommandsDeps,
): Promise<string | void> => {
  const path = invocation.name || (await getUntitledFolderPath(invocation, deps))
  if (!path) return
  const answer = await deps.files.createFolder(path)
  if (!answer.ok) {
    if (answer.error === 'alreadyExists')
      return deps.writeMessage(t('files.alreadyExists'), 'error')
    return deps.writeMessage(getErrorWords(answer.error), 'error')
  }
  return path
}

/**
 * The commands over files: make a folder, move a file, and open a document in a tab. Opening a
 * document runs the command that opens a file, which the commands over a note declare. Moving a
 * file has no row in the palette; a plugin runs it.
 */
export const createFileCommands = (deps: FileCommandsDeps): FeatureCommands => ({
  commands: [
    // The slots draw these two over the row of a file; the palette offers no row for them.
    {
      id: COMMAND.downloadFile,
      get text() {
        return t('commands.downloadFile')
      },
      group: 'file',
      when: 'target.isNote || target.isFile',
      isAvailable: () => false,
      canRunOver: (target) => target.isAbsent === true,
    },
    {
      id: COMMAND.dropDownload,
      get text() {
        return t('commands.dropDownload')
      },
      group: 'file',
      when: 'target.isNote || target.isFile',
      isAvailable: () => false,
      canRunOver: (target) => target.isAbsent !== true && !!target.provider,
    },
    {
      id: COMMAND.createFolder,
      get text() {
        return t('commands.createFolder')
      },
      group: 'window',
      input: 'name',
      canOmitNameOverFolder: true,
      ...withWhen('window.isVaultReady'),
    },
    {
      id: ROW.openDocument,
      command: COMMAND.openFile,
      get text() {
        return t('commands.openDocument')
      },
      group: 'file',
      ...withWhen('target.isFile && !window.isTabOpen'),
    },
  ],
  handlers: {
    [COMMAND.downloadFile]: (invocation) => downloadFileCommand(invocation, deps),
    [COMMAND.dropDownload]: (invocation) => dropDownloadCommand(invocation, deps),
    [COMMAND.createFolder]: (invocation) => createFolderCommand(invocation, deps),
    [COMMAND.moveFile]: (invocation) => moveFileCommand(invocation, deps),
  },
})
