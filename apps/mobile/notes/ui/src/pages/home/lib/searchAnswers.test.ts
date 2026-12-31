import { describe, expect, it } from 'vitest'
import type { SourceHits } from '@/entities/file'
import { createAnswerCache, hasHits } from './searchAnswers'

const empty: SourceHits = { files: new Map(), collections: [] }
const notes: SourceHits = { files: new Map([['Seeds.md', []]]), collections: [] }
const chats: SourceHits = {
  files: new Map(),
  collections: [
    {
      pluginId: 'history',
      collection: 'chats',
      groupId: 'one',
      sourceId: 'one',
      title: 'Seeds',
      at: '',
      excerpt: [],
    },
  ],
}

describe('search answers', () => {
  it('counts only the hits visible in the current scope', () => {
    expect(hasHits(chats, 'all')).toBe(true)
    expect(hasHits(chats, 'chats')).toBe(true)
    expect(hasHits(chats, 'files')).toBe(false)
    expect(hasHits(chats, 'notes')).toBe(false)
    expect(hasHits(notes, 'chats')).toBe(false)
    expect(hasHits(notes, 'all')).toBe(true)
    expect(hasHits(notes, 'notes')).toBe(true)
    expect(hasHits(empty, 'all')).toBe(false)
    expect(hasHits(empty, 'chats')).toBe(false)
  })

  it('expires every scope and keeps the hits until the field is cleared', () => {
    const cache = createAnswerCache()
    cache.set('seed', 'all', { hits: notes, isDone: true })
    cache.set('seed', 'chats', { hits: chats, isDone: true })
    cache.set('soil', 'all', { hits: empty, isDone: true })
    expect(cache.getAll('seed')).toStrictEqual({ hits: notes, isDone: true })
    expect(cache.get('seed', 'notes')).toBeUndefined()
    cache.expire()
    expect(cache.getAll('seed')).toStrictEqual({ hits: notes, isDone: false })
    expect(cache.get('seed', 'chats')).toStrictEqual({ hits: chats, isDone: false })
    expect(cache.getAll('soil')).toStrictEqual({ hits: empty, isDone: false })
    cache.clear()
    expect(cache.getAll('seed')).toBeUndefined()
    expect(cache.get('seed', 'chats')).toBeUndefined()
    expect(cache.getAll('soil')).toBeUndefined()
  })
})
