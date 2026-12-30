import { computed, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, VaultFile } from '@/entities/file'
import type { NoteApi } from '@/entities/note'
import { UNKNOWN_DOWNLOAD, useFirstDownload, type SyncApi } from '@/entities/synced-vault'
import { followRenames, type WatchVaultChanges } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { createItemOpener } from './createItemOpener'
import { useDownload } from './useDownload'
import type { useNavigationStack } from './useNavigationStack'
import { useNotePage } from './useNotePage'
import { useOpeningNote } from './useOpeningNote'
import { useVaultFiles } from './useVaultFiles'

/** The calls of the vault and the parts of the screen that opening a file reaches. */
interface VaultItemsDeps {
  readonly files: FileApi & { readonly syncStatus: Pick<SyncApi, 'watchStatus'> }
  readonly notes: NoteApi
  readonly timer: Timer
  readonly watch: WatchVaultChanges
  readonly pages: Pick<ReturnType<typeof useNavigationStack>, 'stack' | 'followRenames'>
  readonly getFocus: () => string | null | undefined
  readonly onOpenNote: (path: string) => void
  readonly onFocus: (path: string) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/**
 * The files of the vault and the opening of one: the listing, the download of a file that is not on the phone, the
 * note open on the page, a file opened in an app of the phone, and the removal of a download. Each note opened is passed to `onOpenNote`. The note the
 * vault opens with is `openingPath`. `firstDownload` is followed while the vault has no files or `getFocus` gives an empty
 * path, and is unknown until the files and the opening note are read. Both are read once more when it ends, so the notes
 * that came last are found before the vault is shown as empty.
 */
export function useVaultItems(deps: VaultItemsDeps) {
  const reportFailed = createFailureReporter(deps.onFailure)
  const note = useNotePage(deps.notes, deps.timer, deps.onFailure, deps.pages.stack.back)
  const opening = useOpeningNote(deps.notes, deps.onFocus, deps.onFailure)
  const listing = useVaultFiles(deps.files, deps.watch, deps.onFailure, (event) => {
    note.applyChange(event.paths ?? [], event.renamed)
    deps.pages.followRenames(event)
    followRenames(event, [opening.path])
  })
  const syncedDownload = useFirstDownload(
    deps.files.syncStatus,
    () =>
      !listing.isLoading.value && (listing.files.value.length === 0 || deps.getFocus() === ''),
  )
  watch(
    () => syncedDownload.value.state,
    (state, previous) => {
      if (state !== 'ended' || previous === 'unknown') return
      listing.reload()
      if (!deps.getFocus()) opening.read()
    },
  )
  const downloads = useDownload(deps.files, deps.onFailure)

  async function openInPhoneApp(file: VaultFile): Promise<void> {
    const answer = await deps.files.openInPhoneApp(file.path)
    if (answer.ok && answer.value) return
    reportFailed(
      t('home.notOpened', { title: file.title }),
      answer.ok ? t('home.noApp') : answer.error,
    )
  }

  const openItem = createItemOpener({
    files: listing.files,
    download: downloads.download,
    markDownloaded: (path) => listing.setAbsent(path, false),
    leavePage: note.leaving.save,
    onOpenNote: deps.onOpenNote,
    openPage: deps.pages.stack.push,
    openInPhoneApp,
    onFocus: deps.onFocus,
  })

  watch(deps.pages.stack.top, (page) => {
    if (page?.kind === 'note') note.open(page.path)
    else note.stop()
  })

  async function dropDownload(path: string): Promise<void> {
    if (await downloads.drop(path)) listing.setAbsent(path, true)
  }

  return {
    files: listing.files,
    firstDownload: computed(() =>
      listing.isLoading.value || opening.isReading.value ? UNKNOWN_DOWNLOAD : syncedDownload.value,
    ),
    openingPath: opening.path,
    downloading: downloads.downloading,
    note,
    open: (path: string): void => runInBackground(openItem(path), reportFailure),
    focus: (path: string): void => runInBackground(openItem(path, true), reportFailure),
    drop: (path: string): void => runInBackground(dropDownload(path), reportFailure),
  }
}
