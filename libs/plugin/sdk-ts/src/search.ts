import en from '@numen/protocol/texts/locales/en.json'
import type { Failure, Result } from '@numen/result'
import type { TextRange } from './types'

type SearchProblemTexts = Readonly<Record<string, string>>

// SEARCH_PROBLEM_TEXTS is the locale files of the problems and the warnings of a query of the search language: the core
// names a sentence of them by its key.
export const SEARCH_PROBLEM_TEXTS: {
  readonly en: SearchProblemTexts
  readonly [language: string]: SearchProblemTexts
} = {
  en,
  ...import.meta.glob<SearchProblemTexts>('../../../shared/protocol/texts/locales/*.json', {
    eager: true,
    import: 'default',
  }),
}

// ExtensionStats is the sources of one file extension and how many chunks that can carry a vector
// belong to them. The extension is in lower case, without the dot, and empty for a source with none.
export interface ExtensionStats {
  readonly extension: string
  readonly sourceCount: number
  readonly chunkCount: number
}

// IndexStats is what the search index of the vault shown in the window holds and the space it takes:
// the recipe, name and dimension count of the model in use, how many chunks can carry a vector and
// how many do, the sources of the vault and their split by file extension (the most sources first),
// and the size in bytes of the index database and of the tables that hold vectors.
export interface IndexStats {
  readonly recipe: string
  readonly model: string
  readonly dimensions: number
  readonly chunkCount: number
  readonly vectorCount: number
  readonly sourceCount: number
  readonly extensions: readonly ExtensionStats[]
  readonly databaseBytes: number
  readonly vectorBytes: number
}

// IndexStatsErrorCode is why the statistics were not read: no model is installed, the window shows no
// vault, or the plugin lacks the permission index:read.
export type IndexStatsErrorCode = 'noModel' | 'noVault' | 'permissionDenied'

interface SearchQuery {
  readonly query: string
  readonly kinds: readonly string[]
  readonly limit: number
  readonly collectionFilter?: {
    readonly pluginId: string
    readonly collection: string
    readonly onlyGroupId?: string
  }
}

interface TextSearchQuery extends SearchQuery {
  readonly mode: 'words' | 'meaning' | 'hybrid'
}

export interface SearchHit {
  readonly target: {
    readonly pluginId: string
    readonly collection: string
    readonly groupId: string
    readonly sourceId: string
  }
  readonly title: string
  readonly text: string
  readonly matchRanges: readonly TextRange[]
}

// SearchHost is the search index of the vault shown in the window, as a plugin reads it. A plugin with
// the permission index:read can search every collection the plugins publish to the index.
export interface SearchHost {
  searchNames(query: SearchQuery): Promise<Result<readonly SearchHit[], Failure>>
  searchText(query: TextSearchQuery): Promise<Result<readonly SearchHit[], Failure>>
  // Reads what the index holds. The host reads the counts at most once a second and the sizes at most
  // once every half minute, so a view may ask every few seconds.
  getIndexStats(): Promise<Result<IndexStats, Failure<IndexStatsErrorCode>>>
}
