import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SearchResults from './SearchResults.vue'

const FILES = [
  {
    path: 'Peas.md',
    title: 'Peas',
    folder: '',
    kind: 'text' as const,
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Beans.md',
    title: 'Beans',
    folder: '',
    kind: 'text' as const,
    isNote: true,
    isAbsent: false,
  },
]
const PROPS = { vaultName: 'Garden', files: FILES, downloading: '' }

describe('the results of a search', () => {
  it('list the files the query finds and open one', async () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'pea' } })
    expect(results.findAll('.list-row__title').map((row) => row.text())).toEqual(['Peas'])
    await results.get('.list-row').trigger('click')
    expect(results.emitted('open')).toEqual([['Peas.md']])
  })

  it('say so when nothing is found', () => {
    const results = mount(SearchResults, { props: { ...PROPS, query: 'kale' } })
    expect(results.text()).toContain('No matches')
  })
})
