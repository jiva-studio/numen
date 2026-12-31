import { describe, expect, it } from 'vitest'
import { reactive } from 'vue'
import type { SearchScope, TextSearchHits, VaultFile } from '@/entities/file'
import { useSearchRows } from './useSearchRows'

const note: VaultFile = {
  path: 'Seeds.md',
  title: 'Seeds',
  folder: '',
  kind: 'text',
  isNote: true,
  isAbsent: false,
}
const file: VaultFile = {
  path: 'Seeds.pdf',
  title: 'Seeds.pdf',
  folder: '',
  kind: 'document',
  isNote: false,
  isAbsent: false,
}

function createSearch() {
  const props = reactive({
    query: 'seed',
    files: [note, file],
    groups: { scope: 'all' as SearchScope, chats: [] as string[] },
    textHits: new Map() as TextSearchHits,
    isSearchPending: false,
  })
  return { props, ...useSearchRows(props) }
}

describe('the search results on the phone', () => {
  it('offers the scopes with hits and keeps the available choices during a search', () => {
    const { props, scopes, sections } = createSearch()
    props.groups.chats = ['one']
    expect(scopes.value).toStrictEqual(['all', 'notes', 'files', 'chats'])
    expect(sections.value.map((section) => section.title)).toStrictEqual([
      'home.notes',
      'home.files',
    ])
    props.groups.scope = 'notes'
    props.groups.chats = []
    expect(scopes.value).toStrictEqual(['all', 'notes', 'files', 'chats'])
    expect(sections.value.map((section) => section.title)).toStrictEqual(['home.notes'])
    props.groups.scope = 'all'
    props.isSearchPending = true
    props.query = 'soil'
    expect(scopes.value).toStrictEqual(['all', 'notes', 'files', 'chats'])
    props.isSearchPending = false
    expect(scopes.value).toStrictEqual(['all'])
    expect(sections.value).toStrictEqual([])
    props.query = '  '
    expect(scopes.value).toStrictEqual([])
    expect(sections.value.map((section) => section.title)).toStrictEqual(['home.allNotes'])
  })

  it('offers a single matching kind and filters out the other kind', () => {
    const { props, scopes, found } = createSearch()
    props.query = 'pdf'
    expect(scopes.value).toStrictEqual(['all', 'files'])
    props.query = 'seed'
    props.files = [note]
    expect(scopes.value).toStrictEqual(['all', 'notes'])
    props.groups.scope = 'files'
    expect(found.value).toStrictEqual([])
    props.groups.scope = 'chats'
    expect(found.value).toStrictEqual([])
  })

  it('keeps the visible order while the text search is pending', () => {
    const { props, found } = createSearch()
    const paths = () => found.value.map((row) => row.file.path)
    expect(paths()).toStrictEqual([note.path, file.path])
    props.query = 'soil'
    props.isSearchPending = true
    props.textHits = new Map([[file.path, [{ text: 'soil', isMatch: true }]]])
    expect(paths()).toStrictEqual([note.path, file.path])
    props.isSearchPending = false
    expect(paths()).toStrictEqual([file.path])
    props.query = ' '
    expect(paths()).toStrictEqual([note.path, file.path])
    props.query = 'seed'
    expect(paths()).toStrictEqual([file.path, note.path])
  })
})
