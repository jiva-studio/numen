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
  it('list the files the query finds and open one', async () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'pea' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Peas'])
    await results.get('.list-row').trigger('click')
    expect(results.emitted('open')).toEqual([['Peas.md']])
  })

  it('offer to make a note named after the query under the files found', async () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'pea', newTitle: 'pea' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual([
      'Peas',
      'Create note “pea”',
    ])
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
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual([
      'Beans',
      'Create note “pea”',
    ])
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
})
