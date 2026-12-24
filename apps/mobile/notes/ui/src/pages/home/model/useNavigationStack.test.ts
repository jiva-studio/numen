import { describe, expect, it } from 'vitest'
import { useNavigationStack } from './useNavigationStack'

describe('useNavigationStack', () => {
  it('keeps the page shown while it slides away', () => {
    const pages = useNavigationStack()
    pages.stack.push({ kind: 'note', path: 'A.md' })
    expect(pages.layer.value).toBe('page')

    pages.stack.back()

    expect(pages.layer.value).toBe('views')
    expect(pages.stack.top.value).toBeNull()
    expect(pages.shown.value).toEqual({ kind: 'note', path: 'A.md' })
  })

  it('names a renamed recording by its new file', () => {
    const pages = useNavigationStack()
    pages.stack.push({ kind: 'recording', path: 'Talks/Tide.m4a', title: 'Tide.m4a' })

    pages.followRenames({ paths: [], renamed: [{ from: 'Talks/Tide.m4a', to: 'Talks/Moon.m4a' }] })

    const renamed = { kind: 'recording', path: 'Talks/Moon.m4a', title: 'Moon.m4a' }
    expect(pages.stack.top.value).toEqual(renamed)
    expect(pages.shown.value).toEqual(renamed)
  })

  it('opens a chat or Numen Sync over the one open before', () => {
    const pages = useNavigationStack()
    pages.stack.push({ kind: 'chat', id: 'march' })
    pages.stack.push({ kind: 'sync', page: 'root' })

    expect(pages.stack.top.value).toEqual({ kind: 'sync', page: 'root' })
    expect(pages.shown.value).toEqual({ kind: 'sync', page: 'root' })
  })
})
