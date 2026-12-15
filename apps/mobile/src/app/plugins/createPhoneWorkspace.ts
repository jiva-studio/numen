/**
 * The window a plugin's tab is drawn in on the phone. A note the plugin opens goes to the note sheet, the note opened
 * last is the one in focus, and no tab is linked to another, since the phone draws one plugin tab.
 */
import { computed, ref, type Ref } from 'vue'
import type { VaultEntry, WorkspaceHost } from '@numen/plugin-sdk'
import { createNamedIcon, getCurrentDate } from '@numen/ui'

interface PhoneWorkspaceDeps {
  readonly lastPath: Readonly<Ref<string | null>>
  readonly readOpeningPath: () => Promise<string | null>
  readonly open: (path: string) => void
  readonly showError: (text: string) => void
}

const getEntryIconName = (entry: VaultEntry | null, isOpen: boolean): string => {
  if (entry?.isFolder) return isOpen ? 'folder-open' : 'folder'
  return 'file'
}

const getTitle = (path: string): string => (path.split('/').pop() ?? '').replace(/\.md$/, '')

const formatDay = (date: Date): string =>
  [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, '0'))
    .join('-')

export function createPhoneWorkspace(deps: PhoneWorkspaceDeps): WorkspaceHost {
  const openingPath = computed(() => deps.lastPath.value ?? '')
  const draggedPaths = ref<readonly string[]>([])
  return {
    window: {
      isReady: computed(() => true),
      openingPath,
      readOpeningPath: async () => (await deps.readOpeningPath()) ?? '',
      getToday: () => formatDay(getCurrentDate()),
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
      syncPath: () => false,
    },
    messages: {
      showError: (text) => deps.showError(text),
      getWriter: () => (text) => {
        if (text) deps.showError(text)
      },
    },
    icons: {
      getCommand: () => null,
      getEntry: (entry, isOpen) => createNamedIcon(getEntryIconName(entry, isOpen)),
    },
    getNoteInFocus: () => ({ path: openingPath.value, title: getTitle(openingPath.value) }),
  }
}
