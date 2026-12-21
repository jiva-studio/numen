/**
 * The window a plugin's tab is drawn in on the phone. A note the plugin opens goes to the note sheet, the note opened
 * last or the one the tab moved to is the one in focus, and no tab is linked to another, since the phone draws one
 * plugin tab. The note the vault opens with, read again while no note is in focus, becomes the focus: the first note of
 * a vault that had none.
 */
import { computed, ref, type Ref } from 'vue'
import type { WorkspaceHost } from '@numen/plugin-host'
import { getCurrentDate } from '@numen/ui'
import { getNoteRef } from '@/entities/note'
import { getEntryIcon } from '@/entities/file'

interface PhoneWorkspaceDeps {
  readonly lastPath: Ref<string | null>
  readonly readOpeningPath: () => Promise<string>
  readonly open: (path: string) => void
  readonly select: (path: string) => void
  readonly showError: (text: string) => void
}

const getToday = (): string => {
  const date = getCurrentDate()
  return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, '0'))
    .join('-')
}

export function createPhoneWorkspace(deps: PhoneWorkspaceDeps): WorkspaceHost {
  const draggedPaths = ref<readonly string[]>([])
  return {
    window: {
      isReady: computed(() => true),
      openingPath: computed(() => getNoteRef(deps.lastPath.value).path),
      readOpeningPath: async () => {
        const path = await deps.readOpeningPath()
        if (path && !deps.lastPath.value) deps.lastPath.value = path
        return path
      },
      getToday,
    },
    dragged: {
      paths: draggedPaths,
      setPaths: (paths) => {
        draggedPaths.value = paths
      },
    },
    files: {
      open: (path) => deps.open(path),
      openAt: (path) => deps.open(path),
      syncPath: (_tabId, path) => {
        deps.select(path)
        return false
      },
    },
    messages: {
      showError: (text) => deps.showError(text),
      getWriter: () => deps.showError,
    },
    icons: {
      getCommand: () => null,
      getEntry: getEntryIcon,
    },
    getNoteInFocus: () => getNoteRef(deps.lastPath.value),
  }
}
