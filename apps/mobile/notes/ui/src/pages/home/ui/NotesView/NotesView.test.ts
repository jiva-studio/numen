import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import type { SlotView } from '@numen/plugin-host'
import type { SearchExcerpt, TextSearchHits, VaultFile } from '@/entities/file'
import { UNKNOWN_DOWNLOAD, type FirstDownload } from '@/entities/synced-vault'
import NotesView from './NotesView.vue'

const FILES: readonly VaultFile[] = [
  { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text', isNote: true, isAbsent: false },
  { path: 'Beans.md', title: 'Beans', folder: 'Beds', kind: 'text', isNote: true, isAbsent: false },
  {
    path: 'catalog.pdf',
    title: 'catalog.pdf',
    folder: 'Plans',
    kind: 'document',
    isNote: false,
    isAbsent: true,
  },
  {
    path: 'bed.jpg',
    title: 'bed.jpg',
    folder: 'Beds',
    kind: 'image',
    isNote: false,
    isAbsent: false,
  },
]

const KALE: VaultFile = {
  path: 'Kale.md',
  title: 'Kale',
  folder: 'Beds',
  kind: 'text',
  isNote: true,
  isAbsent: false,
  modifiedUnixMs: new Date(2025, 2, 4, 12).getTime(),
}

const HISTORY_ACTION: SlotView = {
  kind: 'view',
  key: 'test.history/more',
  pluginId: 'test.history',
  view: 'more',
  component: defineComponent(() => () => h('button', { 'data-testid': 'more' }, 'More')),
}

const EMPTY = {
  recent: [],
  fresh: '',
  query: '',
  textHits: new Map(),
  downloading: '',
  newTitle: '',
}

const excerpt = (text: string): SearchExcerpt => [{ text, isMatch: false }]

const mountView = (
  props: Partial<{
    recent: string[]
    recentActions: readonly SlotView[]
    fresh: string
    query: string
    textHits: TextSearchHits
    isSearchPending: boolean
    firstDownload: FirstDownload
    files: readonly VaultFile[]
    downloading: string
    newTitle: string
  }> = {},
) => mount(NotesView, { props: { ...EMPTY, files: FILES, ...props } })

const getTitles = (view: ReturnType<typeof mountView>) =>
  view.findAll('.list-row__title').map((row) => row.text())

describe('the notes of a vault', () => {
  it('lists the recent files, then every file by title, each with its folder', () => {
    const view = mountView({ files: [...FILES, KALE], recent: ['Peas.md'] })
    expect(getTitles(view)).toEqual(['Peas', 'Beans', 'bed.jpg', 'catalog.pdf', 'Kale', 'Peas'])
    expect(view.findAll('.list-row__kind')).toHaveLength(6)
    expect(view.get('[data-path="catalog.pdf"] .list-row__end').text()).toBe('Plans')
  })

  it('shows the folder and the date of the last change at the end of a row', () => {
    const view = mountView({ files: [KALE] })
    expect(view.get('.list-row__end').text()).toMatch(/^Beds · .*2025$/)
  })

  it('asks for a new note when Create note in the header is pressed', async () => {
    const view = mountView()
    await view.get('button[aria-label="Create note"]').trigger('click')
    expect(view.emitted('new-note')).toHaveLength(1)
  })

  it('shows only the folder of a file whose last change is not known', () => {
    const view = mountView({ files: [FILES[1]!] })
    expect(view.get('.list-row__end').text()).toBe('Beds')
  })

  it('shows the actions of the recent files once, in the list of all files while none is recent', async () => {
    const view = mountView({ recent: ['Peas.md'], recentActions: [HISTORY_ACTION] })
    expect(view.findAll('[data-testid="more"]')).toHaveLength(1)
    expect(view.find('[data-testid="note-list"] [data-testid="more"]').exists()).toBe(false)

    await view.setProps({ recent: [] })
    expect(view.findAll('[data-testid="more"]')).toHaveLength(1)
    expect(view.find('[data-testid="note-list"] [data-testid="more"]').exists()).toBe(true)

    await view.setProps({ query: 'pea' })
    expect(view.find('[data-testid="more"]').exists()).toBe(false)
  })

  it('marks a file as downloading during its download', () => {
    const view = mountView({ downloading: 'catalog.pdf' })
    expect(view.get('[data-path="catalog.pdf"]').text()).toContain('downloading')
  })

  it('keeps the files a query finds and hides the recent ones', () => {
    const view = mountView({ recent: ['Peas.md'], query: 'bea' })
    expect(getTitles(view)).toEqual(['Beans'])
    expect(view.findAll('.list-row__kind')).toHaveLength(1)
    expect(view.get('.list-row__meta').text()).toBe('Beds')
    expect(view.find('h1').exists()).toBe(false)
    expect(view.findAll('h2').map((heading) => heading.text())).toEqual(['Notes'])
  })

  it('labels only the matching groups on the notes page', async () => {
    const groups = {
      scope: 'all' as const,
      scrollTop: 0,
      chats: [
        {
          target: { kind: 'chat' as const, chatId: 'march' },
          title: 'Peas in March',
          when: '',
          excerpt: [],
        },
      ],
    }
    const view = mount(NotesView, {
      props: {
        ...EMPTY,
        files: FILES,
        query: 'pea',
        textHits: new Map([['catalog.pdf', excerpt('Plant peas in early spring.')]]),
        groups,
      },
    })
    const headings = () => view.findAll('h2').map((heading) => heading.text())
    expect(headings()).toEqual(['Notes', 'Files', 'Chats'])
    expect(getTitles(view)).toEqual(['Peas', 'catalog.pdf', 'Peas in March'])
    await view.setProps({ groups: { ...groups, scope: 'files' } })
    expect(headings()).toEqual(['Files'])
    expect(getTitles(view)).toEqual(['catalog.pdf'])
    await view.setProps({ groups: { ...groups, scope: 'chats' } })
    expect(headings()).toEqual(['Chats'])
    expect(getTitles(view)).toEqual(['Peas in March'])
  })

  it('shows excerpts with the ranked files whose text matches the query', () => {
    const view = mountView({
      query: 'pea',
      textHits: new Map([
        ['catalog.pdf', excerpt('Plant peas in early spring.')],
        ['Peas.md', excerpt('Soak the peas overnight.')],
      ]),
    })
    expect(getTitles(view)).toEqual(['Peas', 'catalog.pdf'])
    expect(view.get('[data-path="catalog.pdf"]').text()).toContain('Plant peas in early spring.')
    expect(view.get('[data-path="Peas.md"]').text()).toContain('Soak the peas overnight.')
  })

  it('shows each ready result before other searches finish', async () => {
    const view = mountView({ query: 'pea', isSearchPending: true })
    expect(getTitles(view)).toEqual([])
    expect(view.find('[data-testid="notes-no-match"]').exists()).toBe(false)

    await view.setProps({
      textHits: new Map([['catalog.pdf', excerpt('Plant peas in early spring.')]]),
    })
    const row = view.get('[data-path="catalog.pdf"]').element
    expect(getTitles(view)).toEqual(['catalog.pdf'])

    await view.setProps({
      isSearchPending: false,
      textHits: new Map([
        ['Peas.md', excerpt('Soak the peas overnight.')],
        ['catalog.pdf', excerpt('Plant peas in early spring.')],
      ]),
    })
    expect(getTitles(view)).toEqual(['Peas', 'catalog.pdf'])
    expect(view.get('[data-path="catalog.pdf"]').element).toBe(row)
    expect(view.get('[data-path="Peas.md"] .list-row__meta').text()).toBe(
      'Soak the peas overnight.',
    )
  })

  it('says so when a query finds nothing and no note is offered', () => {
    expect(mountView({ query: 'kale' }).text()).toContain('No matches')
  })

  it('offers to make a note named after the query, and passes it on', async () => {
    const view = mountView({ query: 'kale', newTitle: 'kale' })
    expect(view.text()).not.toContain('No matches')

    await view.get('.notes-view [data-testid="create-note"]').trigger('click')

    expect(view.emitted('create')).toHaveLength(1)
  })

  it('says a vault with no files has no notes, and asks for a new note on Create note', async () => {
    const view = mountView({ files: [] })
    const empty = view.get('[data-testid="notes-empty"]')
    expect(empty.text()).toContain('No notes in this vault')
    expect(empty.text()).toContain('Create a note to see it here.')

    await empty.get('button').trigger('click')

    expect(view.emitted('new-note')).toHaveLength(1)
  })

  it('says nothing of an empty vault while its first download is unknown', () => {
    const view = mountView({ files: [], firstDownload: UNKNOWN_DOWNLOAD })
    expect(view.find('[data-testid="notes-empty"]').exists()).toBe(false)
  })

  it('passes the path of a row pressed on', async () => {
    const view = mountView()
    await view.get('.list-row').trigger('click')
    expect(view.emitted('open')).toEqual([['Beans.md']])
  })

  it('omits the download icons of a file', () => {
    const view = mountView()

    expect(view.findAll('.list-row')).not.toHaveLength(0)
    expect(view.find('[aria-label="Not downloaded"], [data-testid="drop-download"]').exists()).toBe(
      false,
    )
  })
})
