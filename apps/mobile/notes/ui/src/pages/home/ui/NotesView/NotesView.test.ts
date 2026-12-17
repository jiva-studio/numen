import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VaultFile } from '@/entities/file'
import NotesView from './NotesView.vue'

const FILES: readonly VaultFile[] = [
  { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text', isAbsent: false },
  { path: 'Beans.md', title: 'Beans', folder: 'Beds', kind: 'text', isAbsent: false },
  { path: 'catalog.pdf', title: 'catalog.pdf', folder: 'Plans', kind: 'document', isAbsent: true },
  { path: 'bed.jpg', title: 'bed.jpg', folder: 'Beds', kind: 'image', isAbsent: false },
]

const mountView = (props: Partial<{ recent: string[]; query: string; downloading: string }> = {}) =>
  mount(NotesView, {
    props: { vaultName: 'Garden', files: FILES, recent: [], query: '', downloading: '', ...props },
  })

const getTitles = (view: ReturnType<typeof mountView>) =>
  view.findAll('.list-row__title').map((row) => row.text())

describe('the notes of a vault', () => {
  it('lists the recent files, then every file by title, each with its quiet line', () => {
    const view = mountView({ recent: ['Peas.md'] })
    expect(view.get('h1').text()).toBe('Garden')
    expect(getTitles(view)).toEqual(['Peas', 'Beans', 'bed.jpg', 'catalog.pdf', 'Peas'])
    expect(view.text()).toContain('Plans · PDF · not downloaded')
    expect(view.find('[data-path="catalog.pdf"] [aria-label="Not downloaded"]').exists()).toBe(true)
  })

  it('says a file is downloading while it comes to the phone', () => {
    const view = mountView({ downloading: 'catalog.pdf' })
    expect(view.get('[data-path="catalog.pdf"]').text()).toContain('Plans · PDF · downloading')
  })

  it('keeps the files a query finds and hides the recent ones', () => {
    const view = mountView({ recent: ['Peas.md'], query: 'bea' })
    expect(getTitles(view)).toEqual(['Beans'])
  })

  it('says so when a query finds nothing', () => {
    expect(mountView({ query: 'kale' }).text()).toContain('No matches')
  })

  it('says so when the vault has no files', () => {
    const view = mount(NotesView, {
      props: { vaultName: 'Garden', files: [], recent: [], query: '', downloading: '' },
    })
    expect(view.text()).toContain('No files yet')
  })

  it('passes the path of a row pressed on, and Numen Sync opened', async () => {
    const view = mountView()
    await view.get('.list-row').trigger('click')
    await view.get('button[aria-label="Numen Sync"]').trigger('click')
    expect(view.emitted('open')).toEqual([['Beans.md']])
    expect(view.emitted('open-sync')).toHaveLength(1)
  })

  it('offers to remove the download of a file other than a note that is on the phone', async () => {
    const view = mountView()
    const dropping = view.findAll('[data-testid="drop-download"]')
    expect(dropping.map((button) => button.attributes('data-path'))).toEqual(['bed.jpg'])
    expect(dropping[0]?.attributes('aria-label')).toBe('Remove download, bed.jpg')

    await dropping[0]?.trigger('click')

    expect(view.emitted('drop')).toEqual([['bed.jpg']])
    expect(view.emitted('open')).toBeUndefined()
  })
})
