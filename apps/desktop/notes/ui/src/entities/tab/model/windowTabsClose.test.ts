import { describe, expect, it, vi } from 'vitest'
import { effectScope, onScopeDispose } from 'vue'
import { openInScope } from './tabStore'
import { createKind, createTabsOfKinds, getTabsOnScreen } from '@/testing/tabKind'

describe('a tab that closes', () => {
  it('releases what it retained', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(await window.panes.closeTab(id)).toBe(true)
    expect(thing.closedPaths).toEqual(['Note.md'])
    expect(window.tabs.getTab(id)).toBeNull()
    expect(getTabsOnScreen(window.panes.layout.value)).not.toContain(id)
  })

  it('says it went, for an identity the window does not hold', async () => {
    const window = createTabsOfKinds([createKind().declared])

    expect(await window.panes.closeTab('gone')).toBe(true)
  })

  it('keeps its position while its kind has text it cannot save', async () => {
    const pendingKind = createKind({ isKept: true })
    const window = createTabsOfKinds([pendingKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    const hold = vi.fn()

    expect(await window.panes.closeTab(id)).toBe(false)
    expect(await window.panes.closeTab(id, hold)).toBe(false)
    expect(hold).toHaveBeenCalledOnce()
    expect(window.tabs.getTab(id)?.state).toBeTruthy()
    expect(getTabsOnScreen(window.panes.layout.value)).toContain(id)
  })

  it('closes when its kind closes it through the window', async () => {
    const pendingKind = createKind({ isKept: true })
    const window = createTabsOfKinds([pendingKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    await window.panes.closeTab(id)

    window.handle.closeTab(id)

    expect(window.tabs.getTab(id)).toBeNull()
    expect(getTabsOnScreen(window.panes.layout.value)).not.toContain(id)
  })
})

describe('a tab release', () => {
  it('closes where its kind has nothing to finish', async () => {
    const simpleKind = createKind()
    delete simpleKind.one.events?.onClose
    const window = createTabsOfKinds([simpleKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(await window.panes.closeTab(id)).toBe(true)

    expect(window.tabs.getTab(id)).toBeNull()
  })
})

describe('what a tab watches', () => {
  /** A kind whose tabs watch something that records when it is release. */
  const watching = () => {
    const stoppedTabs: string[] = []
    const one = createKind({
      open: (targetPath: string) => {
        onScopeDispose(() => stoppedTabs.push(targetPath))
        return { targetPath, title: targetPath }
      },
    })
    return { stopped: stoppedTabs, one }
  }

  it('is release when the tab closes itself', async () => {
    const watch = watching()
    const window = createTabsOfKinds([watch.one.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.handle.closeTab(id)

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('is release when the tab is release', async () => {
    const watch = watching()
    const window = createTabsOfKinds([watch.one.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    await window.panes.closeTab(id)

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('is released when the window closes', async () => {
    const watch = watching()
    const window = createTabsOfKinds([watch.one.declared])
    await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.closeAll()

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('outlives the scope the tab was opened from', async () => {
    const watch = watching()
    const window = createTabsOfKinds([watch.one.declared])
    const parent = effectScope()

    await parent.run(() => window.tabs.openTabOfKind('thing', 'Note.md'))
    parent.stop()

    expect(watch.stopped).toEqual([])
  })

  it('is no trouble to close for an identity the window does not hold', () => {
    const window = createTabsOfKinds([createKind().declared])

    expect(() => window.handle.closeTab('missing')).not.toThrow()
  })

  it('rejects opening a tab in an effect scope that is already stopped', () => {
    const stopped = effectScope()
    stopped.stop()

    expect(() => openInScope(stopped, () => ({}))).toThrow('the scope of the tab is not active')
  })
})

describe('the window going', () => {
  it('says so to every tab, and waits for none of them', async () => {
    const thing = createKind({ isKept: true })
    const window = createTabsOfKinds([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    await window.tabs.openTabOfKind('thing', 'Two.md')

    window.panes.closeAll()

    expect(thing.closedPaths).toEqual(['One.md', 'Two.md'])
  })

  it('lets a kind that has its own way of going take it, and asks no more', async () => {
    const going: string[] = []
    const thing = createKind({
      onDestroy: (state: { targetPath: string }) => going.push(state.targetPath),
    })
    const window = createTabsOfKinds([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')

    window.panes.closeAll()

    expect(going).toEqual(['One.md'])
    expect(thing.closedPaths).toEqual([])
  })
})

describe('a window going, with kinds that say nothing about it', () => {
  it('closes without a word to a tab whose kind has neither way of going', async () => {
    const closingKind = createKind()
    delete closingKind.one.events?.onClose
    const window = createTabsOfKinds([closingKind.declared])
    await window.tabs.openTabOfKind('thing', 'x')

    expect(() => window.panes.closeAll()).not.toThrow()
  })
})
