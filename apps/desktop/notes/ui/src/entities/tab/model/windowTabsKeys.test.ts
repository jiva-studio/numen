import { describe, expect, it } from 'vitest'
import { openTab } from '@numen/workbench'
import type { AnyTabKind } from '../lib/kinds'
import { createKind, createTabsOfKinds } from '@/testing/tabKind'

describe('a key struck on the window', () => {
  const createKeyEvent = (key: string) => new KeyboardEvent('keydown', { key })

  it('is left alone where the kind in front reads no key at all', async () => {
    const one = createKind().one
    const bare: AnyTabKind = {
      kind: one.kind,
      open: one.open,
      pane: one.pane,
      ...(one.getTitle ? { getTitle: one.getTitle } : {}),
    }
    const window = createTabsOfKinds([() => bare])
    await window.tabs.openTabOfKind('thing', 'One.md')

    expect(window.panes.onKeyPress(createKeyEvent('ArrowRight'))).toBe(false)
  })

  it('is left alone while the pane in front holds no tab', () => {
    const window = createTabsOfKinds([createKind({ onKeyPress: () => true }).declared])

    expect(window.panes.onKeyPress(createKeyEvent('ArrowRight'))).toBe(false)
  })
})

describe('a key struck on the window, offered in turn', () => {
  /**
   * Tabs of a kind that records which of them were offered the key and accept it
   * only where configured.
   */
  const createKeyRecorderTab = (takes: string) => {
    const proposed: string[] = []
    const one = createKind({
      onKeyPress: (state: { targetPath: string }) => {
        proposed.push(state.targetPath)
        return state.targetPath === takes
      },
    })
    return { actions: proposed, one }
  }
  const strike = new KeyboardEvent('keydown', { key: 'a' })

  it('routes to the pane in front, then to the rest from the one the person was last in', async () => {
    const sampleTab = createKeyRecorderTab('none')
    const window = createTabsOfKinds([sampleTab.one.declared])
    const first = await window.tabs.openTabOfKind('thing', 'A')
    await window.handle.openTabAdjacent('thing', 'B')
    await window.handle.openTabAdjacent('thing', 'C')
    window.panes.show(first)

    expect(window.panes.onKeyPress(strike)).toBe(false)

    expect(sampleTab.actions).toEqual(['A', 'C', 'B'])
  })

  it('is taken by the first tab that reads it, and by no later one', async () => {
    const recorder = createKeyRecorderTab('C')
    const window = createTabsOfKinds([recorder.one.declared])
    const first = await window.tabs.openTabOfKind('thing', 'A')
    await window.handle.openTabAdjacent('thing', 'B')
    await window.handle.openTabAdjacent('thing', 'C')
    window.panes.show(first)

    expect(window.panes.onKeyPress(strike)).toBe(true)

    expect(recorder.actions).toEqual(['A', 'C'])
  })

  it('is not offered to a tab hidden behind another in its pane', async () => {
    const recorder = createKeyRecorderTab('none')
    const window = createTabsOfKinds([recorder.one.declared])
    await window.tabs.openTabOfKind('thing', 'Hidden')
    await window.tabs.openTabOfKind('thing', 'Shown')

    window.panes.onKeyPress(strike)

    expect(recorder.actions).toEqual(['Shown'])
  })

  it('is no trouble for a layout drawing a tab the window does not hold', () => {
    const window = createTabsOfKinds([createKind().declared])
    window.panes.layout.value = openTab(window.panes.layout.value, 'ghost')

    expect(window.panes.onKeyPress(strike)).toBe(false)
  })

  it('is offered to the tabs on screen while the pane in front is unknown to the layout', async () => {
    const recorder = createKeyRecorderTab('A')
    const window = createTabsOfKinds([recorder.one.declared])
    await window.tabs.openTabOfKind('thing', 'A')
    window.panes.layout.value = { ...window.panes.layout.value, focus: 'ghost' }

    expect(window.panes.onKeyPress(strike)).toBe(true)
    expect(recorder.actions).toEqual(['A'])
  })
})
