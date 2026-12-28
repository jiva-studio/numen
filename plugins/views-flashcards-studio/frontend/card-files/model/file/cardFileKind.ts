/** The kind of tab a deck or a card model opens in, a tab to a file. */
import type { Component } from 'vue'
import type { BufferState, TabKindRegistration } from '@numen/plugin-sdk'
import type { Recomputed, TabFileActions } from '../../../lib/tabs'

interface CardFileTab {
  readonly id: string
  readonly data: {
    readonly buffer: Recomputed<BufferState>
    readonly title: Recomputed<string>
  }
  readonly file: TabFileActions
}

interface CardFileKindOptions<Tab extends CardFileTab> {
  readonly kind: string
  readonly icon: Component
  readonly component: Component
  readonly openTab: (path: string, id: string) => Tab
  readonly onShow?: () => void
  readonly createFile: NonNullable<TabKindRegistration<Tab>['createFile']>
}

const MARKS: Partial<Record<BufferState['status'], string>> = {
  gone: 'gone',
  unsaved: 'unsaved',
  saving: 'unsaved',
}

const getPath = (tab: CardFileTab): string => tab.data.buffer.value.path

export function createCardFileKind<Tab extends CardFileTab>(options: CardFileKindOptions<Tab>) {
  const { kind: name, icon, component, openTab, onShow, createFile } = options
  const openTabs = new Map<string, Tab>()

  // A tab that is opened again takes the place of the old one before that one closes.
  const forget = (tab: Tab): void => {
    if (openTabs.get(tab.id) === tab) openTabs.delete(tab.id)
  }

  const kind: TabKindRegistration<Tab> = {
    kind: name,
    component,
    icon,
    open: (path, id) => {
      const tab = openTab(path, id)
      openTabs.set(id, tab)
      return tab
    },
    // A file already open under the path is the tab of that path, wherever the file has since moved.
    getIdentity: (path) => {
      const open = [...openTabs.values()].find((tab) => getPath(tab) === path)
      return open === undefined ? path : open.id.slice(name.length + 1)
    },
    getTitle: (tab) => tab.data.title.value,
    getMark: (tab) => MARKS[tab.data.buffer.value.status],
    onShow: () => onShow?.(),
    getTarget: (tab) => ({ path: getPath(tab), title: tab.data.title.value }),
    getOpenTab: (tab) => ({ path: getPath(tab) }),
    onClose: async (tab) => {
      const isClosed = await tab.file.close()
      if (isClosed) forget(tab)
      return isClosed
    },
    onDiscard: (tab) => {
      tab.file.discard()
      forget(tab)
    },
    // The window releases the open files of a plugin itself.
    onDestroy: () => undefined,
    isAsking: ({ data }) => data.buffer.value.status === 'gone' && data.buffer.value.hasUnsavedText,
    flushPending: (tab) => tab.file.flush(),
    createFile,
  }

  return { kind, getOpenTabs: (): readonly Tab[] => [...openTabs.values()] }
}
