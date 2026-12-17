import { onMounted, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { FileApi } from '@/entities/file'
import type { NoteApi } from '@/entities/note'
import type { WatchVaultChanges } from '@/entities/vault'
import { formatError } from '@/shared/api/errors'
import type { HomePage, NoteLink } from '../lib/home'
import { createItemOpener } from './createItemOpener'
import { useDownload } from './useDownload'
import { useNotePage } from './useNotePage'
import { useVaultFiles } from './useVaultFiles'

/** The calls of the vault and the parts of the screen that opening a file reaches. */
interface VaultItemsDeps {
  readonly files: FileApi
  readonly notes: NoteApi
  readonly watch: WatchVaultChanges
  readonly view: Ref<string>
  readonly pages: { readonly open: (page: HomePage) => void; readonly back: () => void }
  readonly onFocus: (path: string) => void
  readonly onError: (text: string) => void
}

/**
 * The files of the vault and the opening of one: the listing, the download of a file that is not on the phone, and
 * the note open on the page, the removal of a download, and a new note, which opens in editing. The note the vault opens with becomes the focus once the
 * screen is drawn.
 */
export function useVaultItems(deps: VaultItemsDeps) {
  const listing = useVaultFiles(deps.files, deps.watch, deps.onError)
  const downloads = useDownload(deps.files, deps.onError)
  const note = useNotePage(deps.notes, deps.onError, deps.pages.back)
  const openItem = createItemOpener({
    files: listing.files,
    download: downloads.download,
    markDownloaded: (path) => listing.setAbsent(path, false),
    openNote: note.open,
    openPage: deps.pages.open,
    closePage: deps.pages.back,
    view: deps.view,
    onFocus: deps.onFocus,
  })

  async function focusOpeningNote(): Promise<void> {
    try {
      const path = await deps.notes.getOpeningPath()
      if (path) deps.onFocus(path)
    } catch (why) {
      deps.onError(formatError(why))
    }
  }

  async function createNote(title: string, link: NoteLink | null): Promise<void> {
    const made = link
      ? await deps.notes.createRelatedNote(link.from, link.role, title)
      : await deps.notes.createNote(title)
    if (!made.ok) {
      deps.onError(made.error)
      return
    }
    if (!link) deps.onFocus(made.value)
    note.open(made.value, true)
    deps.pages.open({ kind: 'note', path: made.value })
  }

  async function dropDownload(path: string): Promise<void> {
    if (await downloads.drop(path)) listing.setAbsent(path, true)
  }

  onMounted(() => runInBackground(focusOpeningNote(), reportFailure))

  return {
    files: listing.files,
    downloading: downloads.downloading,
    note,
    open: (path: string): void => runInBackground(openItem(path), reportFailure),
    focus: (path: string): void => runInBackground(openItem(path, true), reportFailure),
    drop: (path: string): void => runInBackground(dropDownload(path), reportFailure),
    create: (title: string, link: NoteLink | null = null): void =>
      runInBackground(createNote(title, link), reportFailure),
  }
}
