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

export interface SearchSection {
  readonly title: 'home.allNotes' | 'home.notes' | 'home.files'
  readonly rows: readonly SearchRow[]
}

function groupRows({ query, rows }: SearchResult): readonly SearchSection[] {
  if (!query) return rows.length ? [{ title: 'home.allNotes', rows }] : []
  const notes = rows.filter(({ file }) => file.isNote)
  const files = rows.filter(({ file }) => !file.isNote)
  const sections: SearchSection[] = []
  if (notes.length) sections.push({ title: 'home.notes', rows: notes })
  if (files.length) sections.push({ title: 'home.files', rows: files })
  return sections
}

const SCOPES: readonly SearchScope[] = ['all', 'notes', 'files', 'chats']

export function useSearchRows(props: SearchRows, titleLimit?: number) {
  const scope = computed(() => props.groups?.scope ?? 'all')
  const files = computed(() => {
    if (scope.value === 'chats') return []
    if (scope.value === 'all') return props.files
    return props.files.filter((file) => file.isNote === (scope.value === 'notes'))
  })
  const paths = computed(() => new Set(files.value.map((file) => file.path)))
  const result = computed<SearchResult>((previous) => {
    const query = props.query.trim()
    return {
      query,
      rows: updateRows(
        { ...props, files: files.value },
        titleLimit,
        previous?.query ? previous.rows : [],
        paths.value,
      ),
    }
  })
  const scopes = computed<SearchScope[]>((previous) => {
    if (!props.groups || !props.query.trim()) return []
    if (props.groups.scope !== 'all' && previous?.includes(props.groups.scope)) return previous
    return findScopes(props, props.groups.chats.length > 0, previous ?? [])
  })
  const found = computed(() => result.value.rows)
  const sections = computed(() => groupRows(result.value))
  return { found, sections, scope, scopes }
}

function findScopes(
  props: SearchRows,
  hasChats: boolean,
  previous: readonly SearchScope[],
): SearchScope[] {
  const matches = findItems(props.files, props.query, props.textHits)
  // A scope found before stays offered until the search under way has ended without it.
  const available = new Set<SearchScope>(['all', ...(props.isSearchPending ? previous : [])])
  if (matches.some((file) => file.isNote)) available.add('notes')
  if (matches.some((file) => !file.isNote)) available.add('files')
  if (hasChats) available.add('chats')
  return SCOPES.filter((scope) => available.has(scope))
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
