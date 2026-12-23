import { describe, expect, it } from 'vitest'
import { usePage } from './usePage'

describe('usePage', () => {
  it('keeps the page shown while it slides away', () => {
    const pages = usePage()
    pages.open({ kind: 'note', path: 'A.md' })
    expect(pages.layer.value).toBe('page')

    pages.back()

    expect(pages.layer.value).toBe('views')
    expect(pages.page.value).toBeNull()
    expect(pages.shown.value).toEqual({ kind: 'note', path: 'A.md' })
  })

  it('names a renamed recording by its new file', () => {
    const pages = usePage()
    pages.open({ kind: 'recording', path: 'Talks/Tide.m4a', title: 'Tide.m4a' })

    pages.followRenames({ paths: [], renamed: [{ from: 'Talks/Tide.m4a', to: 'Talks/Moon.m4a' }] })

    const renamed = { kind: 'recording', path: 'Talks/Moon.m4a', title: 'Moon.m4a' }
    expect(pages.page.value).toEqual(renamed)
    expect(pages.shown.value).toEqual(renamed)
  })

  it('opens a chat or Numen Sync over the one open before', () => {
    const pages = usePage()
    pages.open({ kind: 'chat', id: 'march' })
    pages.open({ kind: 'sync' })

    expect(pages.page.value).toEqual({ kind: 'sync' })
    expect(pages.shown.value).toEqual({ kind: 'sync' })
  })
})
