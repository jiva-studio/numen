import { onMounted, ref } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import type { FileApi, VaultFile } from '@/entities/file'
import type { NoteApi } from '@/entities/note'
import { followRenames, type WatchVaultChanges } from '@/entities/vault'
import { formatError } from '@/shared/api/errors'
import type { HomePage } from '../lib/home'
import { getNoAppWords } from '../words'
import { createItemOpener } from './createItemOpener'
import { useDownload } from './useDownload'
import { useNotePage } from './useNotePage'
import { useVaultFiles } from './useVaultFiles'

/** The calls of the vault and the parts of the screen that opening a file reaches. */
interface VaultItemsDeps {
  readonly files: FileApi
  readonly notes: NoteApi
  readonly watch: WatchVaultChanges
  readonly pages: {
    readonly open: (page: HomePage) => void
    readonly back: () => void
    readonly followRenames: (event: VaultChangeEvent) => void
  }
  readonly onOpenNote: (path: string) => void
  readonly onFocus: (path: string) => void
  readonly onError: (text: string) => void
}

/**
 * The files of the vault and the opening of one: the listing, the download of a file that is not on the phone, the
 * note open on the page, a file opened in an app of the phone, and the removal of a download. Each note opened is passed to `onOpenNote`. The note the
 * vault opens with, `openingPath`, becomes the focus once the screen is drawn; a vault with no note gives an empty
 * focus, so Plex can say the vault is empty. `isListing` holds until the files are first listed.
 */
export function useVaultItems(deps: VaultItemsDeps) {
  const note = useNotePage(deps.notes, deps.onError, deps.pages.back)
  const openingPath = ref('')
  const listing = useVaultFiles(deps.files, deps.watch, deps.onError, (event) => {
    note.applyChange(event.paths ?? [], event.renamed)
    deps.pages.followRenames(event)
    followRenames(event, [openingPath])
  })
  const downloads = useDownload(deps.files, deps.onError)

  async function openInPhoneApp(file: VaultFile): Promise<void> {
    const answer = await deps.files.openInPhoneApp(file.path)
    if (!answer.ok) deps.onError(answer.error)
    else if (!answer.value) deps.onError(getNoAppWords(file.title))
  }

  const openItem = createItemOpener({
    files: listing.files,
    download: downloads.download,
    markDownloaded: (path) => listing.setAbsent(path, false),
    leavePage: note.leaving.save,
    openNote: (path) => {
      note.open(path)
      deps.onOpenNote(path)
    },
    openPage: deps.pages.open,
    openInPhoneApp,
    onFocus: deps.onFocus,
  })

  async function focusOpeningNote(): Promise<void> {
    try {
      const path = await deps.notes.getOpeningPath()
      openingPath.value = path ?? ''
      deps.onFocus(path ?? '')
    } catch (why) {
      deps.onError(formatError(why))
    }
  }

  async function dropDownload(path: string): Promise<void> {
    if (await downloads.drop(path)) listing.setAbsent(path, true)
  }

  onMounted(() => runInBackground(focusOpeningNote(), reportFailure))

  return {
    files: listing.files,
    isListing: listing.isLoading,
    openingPath,
    downloading: downloads.downloading,
    note,
    open: (path: string): void => runInBackground(openItem(path), reportFailure),
    focus: (path: string): void => runInBackground(openItem(path, true), reportFailure),
    drop: (path: string): void => runInBackground(dropDownload(path), reportFailure),
  }
}
