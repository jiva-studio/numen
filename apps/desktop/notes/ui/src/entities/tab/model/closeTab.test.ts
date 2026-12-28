import { describe, expect, it, vi } from 'vitest'
import { getPanes } from '@numen/workbench'
import { createTestTabs } from '@/testing/tabs'
import type { AnyTabKind } from '../lib/kinds'

const onScreen = (windowTabs: ReturnType<typeof createTestTabs>) =>
  getPanes(windowTabs.panes.layout.value.root).flatMap((pane) => pane.tabs)

const kind = (onClose: () => Promise<boolean>): AnyTabKind => ({
  kind: 'form',
  open: (path: string) => ({ title: path }),
  pane: {},
  getTitle: (state: { title: string }) => state.title,
  events: { onClose },
})

describe('closing a tab', () => {
  it('removes the tab once its kind answers that its text is saved', async () => {
    const windowTabs = createTestTabs()
    let finishSave = (_isSaved: boolean): void => undefined
    const saving = new Promise<boolean>((resolve) => (finishSave = resolve))
    windowTabs.kinds.registerKinds([kind(() => saving)])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')
    const hold = vi.fn()

    const closing = windowTabs.panes.closeTab(id, hold)

    expect(hold).toHaveBeenCalledOnce()
    expect(onScreen(windowTabs)).toStrictEqual([id])
    finishSave(true)
    expect(await closing).toBe(true)
    expect(onScreen(windowTabs)).toStrictEqual([])
  })

  it('keeps the tab at every close while its kind answers that its text is not saved', async () => {
    const windowTabs = createTestTabs()
    windowTabs.kinds.registerKinds([kind(() => Promise.resolve(false))])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')

    expect(await windowTabs.panes.closeTab(id)).toBe(false)
    expect(await windowTabs.panes.closeTab(id)).toBe(false)

    expect(onScreen(windowTabs)).toStrictEqual([id])
    expect(windowTabs.tabs.getTab(id)).not.toBeNull()
  })

  it('answers both of two closes during one save', async () => {
    const windowTabs = createTestTabs()
    let finishSave = (_isSaved: boolean): void => undefined
    const saving = new Promise<boolean>((resolve) => (finishSave = resolve))
    windowTabs.kinds.registerKinds([kind(() => saving)])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')

    const closings = [windowTabs.panes.closeTab(id), windowTabs.panes.closeTab(id)]
    finishSave(true)

    expect(await Promise.all(closings)).toStrictEqual([true, true])
    expect(onScreen(windowTabs)).toStrictEqual([])
  })

  it('leaves a tab opened again under the same id during the save', async () => {
    const windowTabs = createTestTabs()
    let finishSave = (_isSaved: boolean): void => undefined
    const saving = new Promise<boolean>((resolve) => (finishSave = resolve))
    windowTabs.kinds.registerKinds([kind(() => saving)])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')
    const closing = windowTabs.panes.closeTab(id)
    windowTabs.handle.closeTab(id)
    await windowTabs.tabs.openTabOfKind('form', 'Tides', id)

    finishSave(true)

    expect(await closing).toBe(false)
    expect(windowTabs.tabs.getTab(id)).not.toBeNull()
  })
})

describe('closing the tab of a file moved to the trash', () => {
  it('closes a tab whose text cannot be saved, without a save', async () => {
    const windowTabs = createTestTabs()
    const onClose = vi.fn(() => Promise.resolve(false))
    const onDiscard = vi.fn()
    windowTabs.kinds.registerKinds([{ ...kind(onClose), events: { onClose, onDiscard } }])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')

    windowTabs.panes.discardTab(id)

    expect(onDiscard).toHaveBeenCalledExactlyOnceWith({ title: 'Tides' }, id)
    expect(onClose).not.toHaveBeenCalled()
    expect(onScreen(windowTabs)).toStrictEqual([])
  })

  it('closes a tab of a kind that declares no discard', async () => {
    const windowTabs = createTestTabs()
    windowTabs.kinds.registerKinds([kind(() => Promise.resolve(false))])
    const id = await windowTabs.tabs.openTabOfKind('form', 'Tides')

    windowTabs.panes.discardTab(id)
    windowTabs.panes.discardTab('gone')

    expect(onScreen(windowTabs)).toStrictEqual([])
  })
})
