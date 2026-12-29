import type { SearchScope, SourceHits } from '@/entities/file'

/** What the core answered for one query and scope; `isDone` is false while an answer is missing or out of date. */
interface KnownHits {
  readonly hits: SourceHits
  readonly isDone: boolean
}

const getAnswerKey = (words: string, scope: SearchScope): string => JSON.stringify([scope, words])

/** Whether the hits have some that the scope can show. */
export function hasHits({ files, collections }: SourceHits, scope: SearchScope): boolean {
  if (scope === 'chats') return collections.length > 0
  return files.size > 0 || (scope === 'all' && collections.length > 0)
}

/** The answers of the searches since the field was last empty. A scope not asked yet starts with the hits of all of them. */
export function createAnswerCache() {
  const known = new Map<string, KnownHits>()
  return {
    clear: () => {
      known.clear()
    },
    expire: () => {
      for (const [key, { hits }] of known) known.set(key, { hits, isDone: false })
    },
    set: (words: string, scope: SearchScope, answer: KnownHits) => {
      known.set(getAnswerKey(words, scope), answer)
    },
    get: (words: string, scope: SearchScope) => known.get(getAnswerKey(words, scope)),
    getAll: (words: string) => known.get(getAnswerKey(words, 'all')),
  }
}
