import { describe, expect, it } from 'vitest'
import { Layers } from '@lucide/vue'
import type { AnyTabKind } from '../lib/kinds'
import { createTestTabs } from '@/testing/tabs'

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
