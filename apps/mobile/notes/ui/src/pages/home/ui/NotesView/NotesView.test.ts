import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { HomeVault } from '../../lib/home'
import NotesView from './NotesView.vue'

const VAULT: HomeVault = {
  id: 'garden',
  name: 'Garden',
  initial: 'G',
  hue: 4,
  items: [
    { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text' },
    { path: 'Beans.md', title: 'Beans', folder: 'Beds', kind: 'text' },
    {
      path: 'catalog.pdf',
      title: 'catalog.pdf',
      folder: 'Plans',
      kind: 'document',
      isAbsent: true,
    },
  ],
}

const getTitles = (view: ReturnType<typeof mount>) =>
  view.findAll('.list-row__title').map((row) => row.text())

describe('the notes of a vault', () => {
  it('lists the recent files, then every file by title, each with its quiet line', () => {
    const view = mount(NotesView, { props: { vault: VAULT, recent: ['Peas.md'], query: '' } })
    expect(view.get('h1').text()).toBe('Garden')
    expect(getTitles(view)).toEqual(['Peas', 'Beans', 'catalog.pdf', 'Peas'])
    expect(view.text()).toContain('Plans · PDF · not downloaded')
  })

  it('keeps the files a query finds and hides the recent ones', () => {
    const view = mount(NotesView, { props: { vault: VAULT, recent: ['Peas.md'], query: 'bea' } })
    expect(getTitles(view)).toEqual(['Beans'])
  })

  it('says so when a query finds nothing', () => {
    const view = mount(NotesView, { props: { vault: VAULT, recent: [], query: 'kale' } })
    expect(view.text()).toContain('Nothing matches')
  })

  it('passes the path of a row pressed on', async () => {
    const view = mount(NotesView, { props: { vault: VAULT, recent: [], query: '' } })
    await view.get('.list-row').trigger('click')
    expect(view.emitted('open')).toEqual([['Beans.md']])
  })
})
