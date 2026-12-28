/**
 * Linked tabs of different kinds in one window: each follows the paths its kind accepts.
 *
 * The kinds are made for the test, as the plugins declare theirs: a files tree that accepts every
 * path, a note that accepts notes, and a PDF reader that accepts PDFs and does not navigate.
 */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { nextTick, reactive, shallowRef } from 'vue'
import { getPanes } from '@numen/workbench'
import { createTestTabs } from '@/testing/tabs'
import type { AnyTabKind } from '../lib/kinds'
import type { TabLinkGroup } from '../lib/links'
import { createTabSync } from './useTabSync'
import { watchLinkedTabPaths } from './watchLinkedTabPaths'

const isPdf = (path: string): boolean => path.endsWith('.pdf')
const isNote = (path: string): boolean => path.endsWith('.md')

const files: AnyTabKind = {
  kind: 'files',
  open: () => reactive({ revealed: '' }),
  pane: {},
  getTitle: () => 'Files',
  address: {
    canShow: () => true,
    navigate: (state: { revealed: string }, path: string) => {
      state.revealed = path
    },
  },
}

const note: AnyTabKind = {
  kind: 'note',
  open: (path: string) => reactive({ path }),
  pane: {},
  getTitle: (state: { path: string }) => state.path,
  address: {
    canShow: isNote,
    getIdentity: (path: string) => path,
    navigate: (state: { path: string }, path: string) => {
      state.path = path
    },
    getOpenTab: (state: { path: string }) => ({ path: state.path }),
  },
}

const createReader = (isSaved: boolean) => {
  const closed: string[] = []
  const reader: AnyTabKind = {
    kind: 'reader:pdf',
    open: (path: string) => ({ path }),
    pane: {},
    getTitle: (state: { path: string }) => state.path,
    events: {
      onClose: (state: { path: string }) => {
        closed.push(state.path)
        return Promise.resolve(isSaved)
      },
    },
    address: {
      canShow: isPdf,
      getIdentity: (path: string) => path,
      getOpenTab: (state: { path: string }) => ({ path: state.path }),
    },
  }
  return { reader, closed }
}

const createWindow = (isSaved = true) => {
  const { reader, closed } = createReader(isSaved)
  const windowTabs = createTestTabs()
  windowTabs.kinds.registerKinds([files, note, reader])
  const groups = shallowRef<ReadonlyMap<string, TabLinkGroup>>(new Map())
  const tabLinks = {
    get groups() {
      return groups.value
    },
    getGroupOf: (tab: string) =>
      [...groups.value.values()].find((one) => one.tabs.includes(tab)) ?? null,
    tabs: [],
  }
  const sendSync = vi.fn((_sync: unknown) => Promise.resolve())
  const onError = vi.fn()
  const tabSync = createTabSync({
    windowTabs,
    tabLinks,
    sendSync,
    onError,
    getReaderExtensions: () => [],
  })
  const link = (...tabs: string[]) => {
    groups.value = new Map([
      ['group-1', { id: 'group-1', colorIndex: 0, tabs, path: '', title: '' }],
    ])
  }
  const getShownPath = (id: string): string => {
    const tab = windowTabs.tabs.getTab(id)
    return tab?.kind.address?.getOpenTab?.(tab.state).path ?? ''
  }
  return { windowTabs, tabLinks, tabSync, sendSync, onError, link, getShownPath, closed }
}

describe('a reader linked to the files tab', () => {
  it('follows a PDF chosen in the files tab and ignores a note', async () => {
    const window = createWindow()
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    const book = await window.windowTabs.tabs.openTabOfKind('reader:pdf', 'Library/Tide Tables.pdf')
    window.link(tree, book)

    expect(window.tabSync.syncPathFromTab(tree, 'Library/Field Guide.pdf', 'Field Guide')).toBe(
      true,
    )
    await flushPromises()
    expect(window.getShownPath(book)).toBe('Library/Field Guide.pdf')

    expect(window.tabSync.syncPathFromTab(tree, 'Notes/Harbor.md', 'Harbor')).toBe(false)
    expect(window.getShownPath(book)).toBe('Library/Field Guide.pdf')
    expect(window.sendSync).toHaveBeenCalledOnce()
  })

  it('keeps its tab id, its place and its link when it moves to another file', async () => {
    const window = createWindow()
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    const book = await window.windowTabs.tabs.openTabOfKind('reader:pdf', 'Library/Tide Tables.pdf')
    await window.windowTabs.tabs.openTabOfKind('note', 'Notes/Harbor.md')
    window.link(tree, book)
    const layout = getPanes(window.windowTabs.panes.layout.value.root).map((pane) => pane.tabs)

    window.tabSync.syncPathFromTab(tree, 'Library/Field Guide.pdf', 'Field Guide')
    await flushPromises()

    expect(window.windowTabs.tabs.getTab(book)?.kind.kind).toBe('reader:pdf')
    expect(window.getShownPath(book)).toBe('Library/Field Guide.pdf')
    expect(
      getPanes(window.windowTabs.panes.layout.value.root).map((pane) => pane.tabs),
    ).toStrictEqual(layout)
    expect(window.tabLinks.getGroupOf(book)?.tabs).toStrictEqual([tree, book])
    expect(window.closed).toStrictEqual(['Library/Tide Tables.pdf'])
  })

  it('stays on its file, with no message, when its text cannot be saved', async () => {
    const window = createWindow(false)
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    const book = await window.windowTabs.tabs.openTabOfKind('reader:pdf', 'Library/Tide Tables.pdf')
    window.link(tree, book)
    const state = window.windowTabs.tabs.getTab(book)?.state

    window.tabSync.syncPathFromTab(tree, 'Library/Field Guide.pdf', 'Field Guide')
    await flushPromises()

    expect(window.windowTabs.tabs.getTab(book)?.state).toBe(state)
    expect(window.getShownPath(book)).toBe('Library/Tide Tables.pdf')
    expect(window.onError).not.toHaveBeenCalled()
  })
})

describe('a note linked to the files tab', () => {
  it('ignores a PDF, which the files tab then opens in a tab of its own', async () => {
    const window = createWindow()
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    const harbor = await window.windowTabs.tabs.openTabOfKind('note', 'Notes/Harbor.md')
    window.link(tree, harbor)

    expect(window.tabSync.syncPathFromTab(tree, 'Library/Field Guide.pdf', 'Field Guide')).toBe(
      false,
    )
    expect(window.getShownPath(harbor)).toBe('Notes/Harbor.md')
    expect(window.sendSync).not.toHaveBeenCalled()
  })
})

describe('a linked tab that moves by itself', () => {
  it('leads the tabs linked to it that accept the path it shows', async () => {
    const window = createWindow()
    const harbor = await window.windowTabs.tabs.openTabOfKind('note', 'Notes/Harbor.md')
    const book = await window.windowTabs.tabs.openTabOfKind('reader:pdf', 'Library/Tide Tables.pdf')
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    window.link(harbor, book, tree)
    watchLinkedTabPaths(window)

    const shown = window.windowTabs.tabs.getTab(harbor)?.state as { path: string }
    shown.path = 'Notes/Lighthouse.md'
    await nextTick()

    expect(window.sendSync).toHaveBeenCalledExactlyOnceWith({
      sourceTabId: harbor,
      path: 'Notes/Lighthouse.md',
      title: 'Notes/Lighthouse.md',
    })
    expect((window.windowTabs.tabs.getTab(tree)?.state as { revealed: string }).revealed).toBe(
      'Notes/Lighthouse.md',
    )
    expect(window.getShownPath(book)).toBe('Library/Tide Tables.pdf')
  })

  it('does not lead again when it was moved by the tab linked to it', async () => {
    const window = createWindow()
    const harbor = await window.windowTabs.tabs.openTabOfKind('note', 'Notes/Harbor.md')
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    window.link(harbor, tree)
    watchLinkedTabPaths(window)

    window.tabSync.syncPathFromTab(tree, 'Notes/Lighthouse.md', 'Lighthouse')
    await nextTick()

    expect(window.getShownPath(harbor)).toBe('Notes/Lighthouse.md')
    expect(window.sendSync).toHaveBeenCalledExactlyOnceWith({
      sourceTabId: tree,
      path: 'Notes/Lighthouse.md',
      title: 'Lighthouse',
    })
  })
})

describe('a reader in another window linked to the files tab', () => {
  /** A window with a files tab, and an audio reader of another window whose plugin is not running here. */
  const createWindowOfFiles = () => {
    const windowTabs = createTestTabs()
    windowTabs.kinds.registerKinds([files])
    const tabLinks = {
      groups: new Map<string, TabLinkGroup>(),
      getGroupOf: (tab: string) =>
        [...tabLinks.groups.values()].find((one) => one.tabs.includes(tab)) ?? null,
      tabs: [
        {
          id: 'far-reader',
          kind: 'reader:reader-audio',
          title: 'Dawn Chorus.mp3',
          windowId: 'other',
        },
      ],
    }
    const sendSync = vi.fn((_sync: unknown) => Promise.resolve())
    const getReaderExtensions = (kind: string): readonly string[] =>
      kind === 'reader:reader-audio' ? ['mp3', '.ogg'] : []
    const tabSync = createTabSync({
      windowTabs,
      tabLinks,
      sendSync,
      onError: vi.fn(),
      getReaderExtensions,
    })
    return { windowTabs, tabLinks, tabSync, sendSync }
  }

  it('follows a file its reader opens though its plugin has not started in this window', async () => {
    const window = createWindowOfFiles()
    const tree = await window.windowTabs.tabs.openTabOfKind('files')
    window.tabLinks.groups.set('group-1', {
      id: 'group-1',
      colorIndex: 0,
      tabs: [tree, 'far-reader'],
      path: '',
      title: '',
    })

    expect(window.tabSync.syncPathFromTab(tree, 'Birds/Dawn Chorus.OGG', 'Dawn Chorus')).toBe(true)
    expect(window.sendSync).toHaveBeenCalledExactlyOnceWith({
      sourceTabId: tree,
      path: 'Birds/Dawn Chorus.OGG',
      title: 'Dawn Chorus',
    })

    expect(window.tabSync.syncPathFromTab(tree, 'Notes/Harbor.md', 'Harbor')).toBe(false)
    expect(window.sendSync).toHaveBeenCalledOnce()
  })
})
