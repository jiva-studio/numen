import type { Ref } from 'vue'
import { createVaultFile, type VaultFile } from '@/entities/file'
import type { HomePage } from '../lib/home'

/** What opening a file reaches: the files listed, the download, the pages and the views. */
interface OpenItemDeps {
  readonly files: Readonly<Ref<readonly VaultFile[]>>
  readonly download: (path: string) => Promise<boolean>
  readonly markDownloaded: (path: string) => void
  readonly openNote: (path: string) => void
  readonly openPage: (page: HomePage) => void
  readonly closePage: () => void
  readonly view: Ref<string>
  readonly onFocus: (path: string) => void
}

/**
 * Opens the file at `path`: a file that is not on the phone is downloaded first, and nothing opens when the
 * download fails. The file becomes the focus of the plex. Notes and recordings open over the views. With `isFocusOnly` (a choice made on the plex itself) the file only becomes the focus.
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
    deps.onFocus(path)
    if (isFocusOnly) return
    if (file.kind === 'audio') {
      deps.openPage({ kind: 'recording', path, title: file.title })
      return
    }
    if (!file.isNote) {
      deps.closePage()
      deps.view.value = 'plex'
      return
    }
    deps.openNote(path)
    deps.openPage({ kind: 'note', path })
  }
}
