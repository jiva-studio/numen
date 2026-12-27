import { onMounted, ref, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, VaultFile } from '@/entities/file'
import type { NoteApi } from '@/entities/note'
import { followRenames, type WatchVaultChanges } from '@/entities/vault'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { FAILURE_WORDS } from '../words'
import { createItemOpener } from './createItemOpener'
import { useDownload } from './useDownload'
import type { useNavigationStack } from './useNavigationStack'
import { useNotePage } from './useNotePage'
import { useVaultFiles } from './useVaultFiles'

/** The calls of the vault and the parts of the screen that opening a file reaches. */
interface VaultItemsDeps {
  readonly files: FileApi
  readonly notes: NoteApi
  readonly timer: Timer
  readonly watch: WatchVaultChanges
  readonly pages: Pick<ReturnType<typeof useNavigationStack>, 'stack' | 'followRenames'>
  readonly onOpenNote: (path: string) => void
  readonly onFocus: (path: string) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/**
 * The files of the vault and the opening of one: the listing, the download of a file that is not on the phone, the
 * note open on the page, a file opened in an app of the phone, and the removal of a download. Each note opened is passed to `onOpenNote`. The note the
 * vault opens with, `openingPath`, becomes the focus once the screen is drawn; a vault with no note gives an empty
 * focus, so Plex can say the vault is empty. `isListing` holds until the files are first listed.
 */
export function useVaultItems(deps: VaultItemsDeps) {
  const reportFailed = createFailureReporter(deps.onFailure)
  const note = useNotePage(deps.notes, deps.timer, deps.onFailure, deps.pages.stack.back)
  const openingPath = ref('')
  const listing = useVaultFiles(deps.files, deps.watch, deps.onFailure, (event) => {
    note.applyChange(event.paths ?? [], event.renamed)
    deps.pages.followRenames(event)
    followRenames(event, [openingPath])
  })
  const downloads = useDownload(deps.files, deps.onFailure)

  async function openInPhoneApp(file: VaultFile): Promise<void> {
    const answer = await deps.files.openInPhoneApp(file.path)
    if (answer.ok && answer.value) return
    reportFailed(
      FAILURE_WORDS.notOpened(file.title),
      answer.ok ? FAILURE_WORDS.noApp : answer.error,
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

  async function focusOpeningNote(): Promise<void> {
    try {
      const path = await deps.notes.getOpeningPath()
      openingPath.value = path ?? ''
      deps.onFocus(path ?? '')
    } catch (why) {
      reportFailed(FAILURE_WORDS.firstNoteNotOpened, formatCallClause(why))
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
