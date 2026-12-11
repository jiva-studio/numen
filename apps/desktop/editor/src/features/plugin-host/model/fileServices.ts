/**
 * The files of the vault as a plugin's tabs are given them: the folders listed,
 * the files made and moved, the whole text files read and written, and the icons the window draws
 * commands and entries with.
 */
import { watch, type Component, type Ref } from 'vue'
import type { VaultChangeEvent, VaultFiles, WorkspaceIcons } from '@numen/plugin-loader'
import type { DownloadBytes, DownloadRegistry, Entry, FileApi, TextFileApi } from '@/entities/file'
import { COMMAND, findIcon, type CommandTarget } from '@/shared/model/command'
import type { NoteCreator } from '@/entities/note'
import { getEntryIcon } from './window/entryIcon'

/** What the files of the vault are listed, made and moved through. */
export interface VaultFilesDeps {
  readonly listFiles: FileApi['listFiles']
  readonly readTextFile: TextFileApi['readTextFile']
  readonly writeTextFile: TextFileApi['writeTextFile']
  readonly downloads: DownloadRegistry
  readonly making: NoteCreator
  readonly getTarget: () => CommandTarget
  readonly runCommand: (id: string, target: CommandTarget, name: string) => Promise<void>
}

const markEntry = (
  one: Entry,
  provider: string,
  isDownloading: boolean,
  progress: DownloadBytes | undefined,
): Entry => ({
  ...one,
  ...(!one.isFolder && !one.isAbsent && provider ? { provider } : {}),
  ...(isDownloading ? { isDownloading: true } : {}),
  ...(isDownloading && progress
    ? { downloadProgress: progress.bytesDone / progress.bytesTotal }
    : {}),
})

/** The files of the vault as a plugin lists and changes them, with an action to forget the cached file provider. */
export interface CachedVaultFiles extends VaultFiles {
  readonly clearProvider: () => void
}

export function createVaultFiles(deps: VaultFilesDeps): CachedVaultFiles {
  const { making, getTarget, runCommand: run } = deps
  /** The plugin that fills the absent files of the vault, once a listing has shown one. */
  let provider = ''
  let generation = 0
  return {
    clearProvider: () => {
      provider = ''
      generation += 1
    },
    list: async (folder) => {
      const startedAt = generation
      const listed = await deps.listFiles(folder)
      const found = listed.find((one) => one.isAbsent && one.provider)?.provider ?? ''
      if (startedAt === generation && found) provider = found
      const activeProvider = startedAt === generation ? provider : ''
      return listed.map((one) =>
        markEntry(
          one,
          activeProvider,
          deps.downloads.isRunning(one.path),
          deps.downloads.getProgress(one.path),
        ),
      )
    },
    watchDownloads: (handler) => {
      const stop = deps.downloads.watch((path) => handler([path]))
      return { dispose: stop }
    },
    move: (from, to) => run(COMMAND.moveFile, { ...getTarget(), path: from }, to),
    createFolder: (path) => run(COMMAND.createFolder, getTarget(), path),
    createNote: (folder) => making.createUntitledNote(folder),
    readText: (path) => deps.readTextFile(path),
    writeText: (path, text, baseline) => deps.writeTextFile(path, text, baseline),
  }
}

/** Clears the cached file provider on vault-wide changes and plugin list updates. */
export function syncFileProvider(
  files: Pick<CachedVaultFiles, 'clearProvider'>,
  onVaultChange: (pluginId: string, handler: (event: VaultChangeEvent) => void) => void,
  plugins: Readonly<Ref<readonly object[]>>,
): void {
  onVaultChange('window', (event) => {
    if (!event.paths?.length && !event.renamed?.length) {
      files.clearProvider()
    }
  })
  watch(plugins, files.clearProvider, { flush: 'sync' })
}

/** What the window finds the icons of commands and files with. */
export interface IconHostDeps {
  readonly getPluginCommandIcon?: (id: string) => Component | undefined
  readonly findFileIcon?: ((path: string) => Component | undefined) | undefined
  readonly findKindIcon?: ((tabKind: string) => Component | undefined) | undefined
}

/** The icons the window draws commands and the entries of the vault with. */
export function createIconHost(deps: IconHostDeps): WorkspaceIcons {
  return {
    getCommand: (id) => deps.getPluginCommandIcon?.(id) ?? findIcon(id) ?? null,
    getEntry: (entry, isOpen) => getEntryIcon(entry, isOpen, deps.findFileIcon, deps.findKindIcon),
  }
}
