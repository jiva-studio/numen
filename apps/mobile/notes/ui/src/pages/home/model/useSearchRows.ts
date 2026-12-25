import { computed } from 'vue'
import type { SearchExcerpt, SearchScope, TextSearchHits, VaultFile } from '@/entities/file'
import { findItems } from '../lib/home'

interface SearchRows {
  readonly files: readonly VaultFile[]
  readonly query: string
  readonly textHits: TextSearchHits
  readonly isSearchPending?: boolean
  readonly groups?: { readonly scope: SearchScope; readonly chats: readonly unknown[] }
}

interface SearchResult {
  readonly query: string
  readonly rows: readonly SearchRow[]
}

interface SearchRow {
  readonly file: VaultFile
  readonly excerpt?: SearchExcerpt | undefined
}

export function useSearchRows(props: SearchRows, titleLimit?: number) {
  const paths = computed(() => new Set(props.files.map((file) => file.path)))
  const result = computed<SearchResult>((previous) => {
    const query = props.query.trim()
    return {
      query,
      rows: updateRows(props, titleLimit, previous?.query ? previous.rows : [], paths.value),
    }
  })
  const scopes = computed<SearchScope[]>((previous) => {
    if (!props.groups || !props.query.trim()) return []
    if (props.groups.scope !== 'all' && previous?.includes(props.groups.scope)) return previous
    const available: SearchScope[] = ['all']
    if (result.value.rows.some(({ file }) => file.isNote)) available.push('notes')
    if (result.value.rows.some(({ file }) => !file.isNote)) available.push('files')
    if (props.groups.chats.length) available.push('chats')
    return available
  })
  const scope = computed(() => {
    const selected = props.groups?.scope
    return selected && scopes.value.includes(selected) ? selected : 'all'
  })
  const found = computed(() => {
    if (scope.value === 'chats') return []
    if (scope.value === 'all') return result.value.rows
    return result.value.rows.filter(({ file }) => file.isNote === (scope.value === 'notes'))
  })
  return { found, scope, scopes }
}

function updateRows(
  props: SearchRows,
  titleLimit: number | undefined,
  previous: readonly SearchRow[],
  paths: ReadonlySet<string>,
): readonly SearchRow[] {
  const rows = findItems(props.files, props.query, props.textHits, titleLimit).map((file) => ({
    file,
    excerpt: props.textHits.get(file.path),
  }))
  if (!props.query.trim()) return rows
  if (!props.isSearchPending) return keepOrder(previous, rows, new Set())
  return keepOrder(
    previous,
    rows.filter((row) => row.excerpt?.length),
    paths,
  )
}

function keepOrder(
  previous: readonly SearchRow[],
  rows: readonly SearchRow[],
  retained: ReadonlySet<string>,
): readonly SearchRow[] {
  const remaining = new Map(rows.map((row) => [row.file.path, row]))
  const stable: SearchRow[] = []
  for (const row of previous) {
    const { path } = row.file
    const next = remaining.get(path)
    if (next) stable.push(next)
    else if (retained.has(path)) stable.push(row)
    remaining.delete(path)
  }
  return [...stable, ...remaining.values()]
}
