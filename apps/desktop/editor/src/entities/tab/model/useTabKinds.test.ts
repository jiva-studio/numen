import { describe, expect, it } from 'vitest'
import { Layers } from '@lucide/vue'
import type { AnyTabKind } from '../lib/kinds'
import { createTestTabs } from '@/testing/tabs'

const pagedKind = (open: AnyTabKind['open']): AnyTabKind => ({
  kind: 'paged',
  pluginId: 'viewer.plugin',
  open,
  pane: {},
  address: { getState: (state: { page: number }) => ({ page: state.page }) },
})

const openPage = (targetPath: string, _id: string, saved?: unknown) => ({
  targetPath,
  page: (saved as { page?: number } | undefined)?.page ?? 1,
})

describe('a tab kind whose saved tab fails to open as it registers', () => {
  it('stays unregistered, and its plugin registers it again on the next start', () => {
    const window = createTestTabs()
    window.restored.restoreTabs(
      [
        {
          id: 'paged:Lectures/Gita.pdf',
          kind: 'paged',
          path: 'Lectures/Gita.pdf',
          saved: { page: 4 },
        },
      ],
      '',
    )

    const failing = pagedKind(() => {
      throw new Error('cannot read Lectures/Gita.pdf')
    })
    expect(() => window.kinds.registerKind(failing)).toThrowError('cannot read Lectures/Gita.pdf')
    expect(window.kinds.hasKind('paged')).toBe(false)

    window.kinds.registerKind(pagedKind(openPage))
    expect(window.kinds.hasKind('paged')).toBe(true)
    expect(window.handle.getTabState('paged', 'paged:Lectures/Gita.pdf')).toMatchObject({ page: 4 })
  })
})

const createKind = (kind: string, display?: AnyTabKind['display']): AnyTabKind => ({
  kind,
  open: (targetPath: string) => ({ targetPath, title: targetPath }),
  pane: {},
  getTitle: () => kind,
  ...(display ? { display } : {}),
})

describe('the icon of a tab kind', () => {
  it('is the icon the kind draws its tabs with', () => {
    const window = createTestTabs()
    window.kinds.registerKind(createKind('sample', { icon: Layers }))

    expect(window.kinds.findKindIcon('sample')).toBe(Layers)
  })

  it('is nothing for a kind with no icon and for a kind that is not registered', () => {
    const window = createTestTabs()
    window.kinds.registerKind(createKind('plain'))

    expect(window.kinds.findKindIcon('plain')).toBeUndefined()
    expect(window.kinds.findKindIcon('absent')).toBeUndefined()
  })

  it('is nothing once the kind is unregistered', () => {
    const window = createTestTabs()
    const unregister = window.kinds.registerKind(createKind('sample', { icon: Layers }))

    unregister()

    expect(window.kinds.findKindIcon('sample')).toBeUndefined()
  })
})
