import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VaultFile } from '@/entities/file'
import SearchResults from './SearchResults.vue'

const FILES: readonly VaultFile[] = [
  { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text', isNote: true, isAbsent: false },
  { path: 'Beans.md', title: 'Beans', folder: '', kind: 'text', isNote: true, isAbsent: false },
]
const PROPS = { files: FILES, textHits: new Map(), downloading: '', newTitle: '' }

describe('the results of a search', () => {
  it('groups the card by source and keeps the order within each group', async () => {
    const files = [...FILES, { ...FILES[0]!, path: 'Guide.pdf', title: 'Guide', isNote: false }]
    const chats = [
      {
        target: { kind: 'chat' as const, chatId: 'march' },
        title: 'Planting',
        when: '',
        excerpt: [],
      },
    ]
    const groups = { scope: 'all' as const, chats, scrollTop: 0 }
    const results = mount(SearchResults, {
      props: {
        ...PROPS,
        query: 'pea',
        files,
        groups,
        textHits: new Map([
          ['Guide.pdf', [{ text: 'Peas in March', isMatch: false }]],
          ['Beans.md', [{ text: 'Peas and beans', isMatch: false }]],
          ['Peas.md', [{ text: 'Green peas', isMatch: false }]],
        ]),
      },
    })
    const rows = () => results.findAll('h2, .list-row__title').map((row) => row.text())
    expect(rows()).toEqual(['Notes', 'Beans', 'Peas', 'Files', 'Guide', 'Chats', 'Planting'])
    await results.setProps({ groups: { ...groups, scope: 'notes' } })
    expect(rows()).toEqual(['Notes', 'Beans', 'Peas'])
    await results.setProps({ groups: { ...groups, scope: 'chats', chats: [] } })
    expect(rows()).toEqual([])
  })

  it('limits title matches within the selected source', async () => {
    const notes = Array.from({ length: 6 }, (_, index) => ({
      ...FILES[0]!,
      title: `Peas ${index}`,
      path: `Peas ${index}.md`,
    }))
    const guide = { ...FILES[0]!, title: 'Peas guide', path: 'Peas.pdf', isNote: false }
    const groups = { scope: 'all' as const, scrollTop: 0, chats: [] }
    const results = mount(SearchResults, {
      props: { ...PROPS, files: [...notes, guide], query: 'pea', groups },
    })
    expect(results.text()).not.toContain('Peas guide')
    expect(results.findAll('[role="radio"]').map((row) => row.text())).toContain('Files')
    await results.setProps({ groups: { ...groups, scope: 'files' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Peas guide'])
  })

  it('keeps the other sources selectable while a scoped query replaces the mixed results', async () => {
    const groups = { scope: 'all' as const, scrollTop: 0, chats: [] }
    const files = [...FILES, { ...FILES[0]!, title: 'Peas guide', path: 'Peas.pdf', isNote: false }]
    const results = mount(SearchResults, { props: { ...PROPS, files, query: 'pea', groups } })
    await results.setProps({
      isSearchPending: true,
      groups: { ...groups, scope: 'notes' },
    })
    await results.setProps({
      isSearchPending: false,
      textHits: new Map([['Beans.md', [{ text: 'Peas in spring.', isMatch: false }]]]),
    })
    expect(results.get('[role="radio"][aria-checked="true"]').text()).toBe('Notes')
    expect(results.findAll('[role="radio"]').map((row) => row.text())).toEqual([
      'All',
      'Notes',
      'Files',
    ])
    expect(results.text()).toContain('Beans')
    expect(results.text()).not.toContain('Peas guide')
  })

  it('list the files the query finds and open one', async () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'pea' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Peas'])
    await results.get('.list-row').trigger('click')
    expect(results.emitted('open')).toEqual([['Peas.md']])
  })

  it('omits the download icon of a file that is not on the phone', () => {
    const files = [{ ...FILES[0]!, isAbsent: true }]
    const results = mount(SearchResults, { props: { ...PROPS, files, query: 'pea' } })
    expect(results.findAll('.list-row')).toHaveLength(1)
    expect(results.find('[aria-label="Not downloaded"]').exists()).toBe(false)
  })

  it('offer to make a note named after the query under the files found', async () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'pea', newTitle: 'pea' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Peas'])
    expect(results.get('[data-testid="create-note"]').text()).toBe('Create note “pea”')
    expect(results.findAll('.list-row__kind')).toHaveLength(1)

    await results.get('[data-testid="create-note"]').trigger('click')

    expect(results.emitted('create')).toHaveLength(1)
    expect(results.emitted('open')).toBeUndefined()
  })

  it('opens the card when the first excerpt is ready and marks its matching word', async () => {
    const results = mount(SearchResults, {
      props: { ...PROPS, query: 'pea', newTitle: 'pea', isSearchPending: true },
    })
    expect(results.find('.search-results').exists()).toBe(false)

    await results.setProps({
      textHits: new Map([
        [
          'Beans.md',
          [
            { text: 'Plant ', isMatch: false },
            { text: 'peas', isMatch: true },
            { text: ' in March.', isMatch: false },
          ],
        ],
      ]),
    })
    expect(results.get('.list-row strong').text()).toBe('peas')
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Beans'])
    expect(results.get('[data-testid="create-note"]').text()).toBe('Create note “pea”')
  })

  it('keeps the card and its excerpts between queries and reconciles ready rows', async () => {
    const results = mount(SearchResults, {
      props: {
        ...PROPS,
        query: 'pea',
        newTitle: 'pea',
        textHits: new Map([['Peas.md', [{ text: 'Peas in spring.', isMatch: false }]]]),
      },
    })
    const card = results.get('.search-results').element
    const original = results.get('.search-match').element

    await results.setProps({
      query: 'beans',
      newTitle: 'beans',
      isSearchPending: true,
      textHits: new Map(),
    })
    expect(results.get('.search-results').element).toBe(card)
    expect(results.get('.search-match').element).toBe(original)
    expect(results.text()).toContain('Peas in spring.')

    await results.setProps({
      textHits: new Map([['Beans.md', [{ text: 'Beans in summer.', isMatch: false }]]]),
    })
    expect(results.findAll('.search-match .list-row__title').map((row) => row.text())).toEqual([
      'Peas',
      'Beans',
    ])

    await results.setProps({ isSearchPending: false })
    expect(results.get('.search-results').element).toBe(card)
    expect(results.findAll('.search-match .list-row__title').map((row) => row.text())).toEqual([
      'Beans',
    ])
  })

  it('offer only the new note when nothing is found', () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'kale', newTitle: 'kale' } })
    expect(results.text()).not.toContain('No matches')
    expect(results.find('[data-testid="create-note"]').exists()).toBe(true)
  })

  it('say so when nothing is found and no note is offered', () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'kale' } })
    expect(results.text()).toContain('No matches')
    expect(results.find('[data-testid="create-note"]').exists()).toBe(false)
  })

  it('puts the new note after the chats found', () => {
    const chat = {
      target: { kind: 'chat' as const, chatId: 'march' },
      title: 'What to plant in March',
      when: '',
      excerpt: [],
    }
    const groups = { scope: 'all' as const, chats: [chat], scrollTop: 0 }
    const results = mount(SearchResults, {
      props: { ...PROPS, query: 'pea', newTitle: 'pea', groups },
    })

    const buttons = results.findAll('button').map((button) => button.text())
    expect(buttons.at(-2)).toContain('What to plant in March')
    expect(buttons.at(-1)).toBe('Create note “pea”')
  })
})
