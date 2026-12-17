import { describe, expect, it } from 'vitest'
import { usePage } from './usePage'

describe('usePage', () => {
  it('keeps the page shown while it slides away, and puts each note opened first among the recent', () => {
    const pages = usePage()
    pages.open({ kind: 'note', path: 'A.md' })
    pages.open({ kind: 'note', path: 'B.md' })
    pages.open({ kind: 'note', path: 'A.md' })
    expect(pages.recent.value).toEqual(['A.md', 'B.md'])
    expect(pages.layer.value).toBe('page')
    pages.back()
    expect(pages.layer.value).toBe('views')
    expect(pages.shown.value).toEqual({ kind: 'note', path: 'A.md' })
  })

  it('leaves the recent notes as they are for a chat or Numen Sync', () => {
    const pages = usePage()
    pages.open({ kind: 'chat', id: 'march' })
    pages.open({ kind: 'sync' })
    expect(pages.recent.value).toEqual([])
    expect(pages.page.value).toEqual({ kind: 'sync' })
  })
})
