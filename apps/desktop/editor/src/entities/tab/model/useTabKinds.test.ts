import { describe, expect, it } from 'vitest'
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
