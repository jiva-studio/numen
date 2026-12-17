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

  it('opens a chat or Numen Sync over the one open before', () => {
    const pages = usePage()
    pages.open({ kind: 'chat', id: 'march' })
    pages.open({ kind: 'sync' })

    expect(pages.page.value).toEqual({ kind: 'sync' })
    expect(pages.shown.value).toEqual({ kind: 'sync' })
  })
})
