import type { Ref } from 'vue'
import { createVaultFile, type VaultFile } from '@/entities/file'
import type { HomePage } from '../lib/home'

/** What opening a file reaches: the files listed, the download, the pages, the views and the apps of the phone. */
interface OpenItemDeps {
  readonly files: Readonly<Ref<readonly VaultFile[]>>
  readonly download: (path: string) => Promise<boolean>
  readonly markDownloaded: (path: string) => void
  readonly leavePage: () => Promise<boolean>
  readonly openNote: (path: string) => void
  readonly openPage: (page: HomePage) => void
  readonly openInPhoneApp: (file: VaultFile) => Promise<void>
  readonly onFocus: (path: string) => void
}

/**
 * Opens the file at `path`: a file that is not on the phone is downloaded first, and nothing opens when the
 * download fails. A file that is neither a note nor a recording opens in the app of the phone for its kind, since Plex
 * shows notes only. A note or a recording becomes the focus of the plex and opens over the views; with `isFocusOnly`
 * (a choice made on the plex itself) it only becomes the focus. Nothing opens in place of a page that `leavePage`
 * does not leave.
 */
export function createItemOpener(deps: OpenItemDeps) {
  return async (path: string, isFocusOnly = false): Promise<void> => {
    const file =
      deps.files.value.find((one) => one.path === path) ??
      createVaultFile(path, path.endsWith('.md'), false)
    if (file.isAbsent) {
      if (!(await deps.download(path))) return
      deps.markDownloaded(path)
    }
    if (!file.isNote && file.kind !== 'audio') {
      await deps.openInPhoneApp(file)
      return
    }
    if (isFocusOnly) {
      deps.onFocus(path)
      return
    }
    if (!(await deps.leavePage())) return
    deps.onFocus(path)
    if (file.kind === 'audio') {
      deps.openPage({ kind: 'recording', path, title: file.title })
      return
    }
    deps.openNote(path)
    deps.openPage({ kind: 'note', path })
  }
}
