/**
 * The Notes tab: one row for each note, and the note a row opens.
 */
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NotesPage from './NotesPage.vue'

const ROWS = [
  { path: 'Recipes/Bread.md', title: 'Bread', folder: 'Recipes' },
  { path: 'Cooking.md', title: 'Cooking', folder: '' },
]

describe('NotesPage', () => {
  it('shows each note by its title, and the folder of a note that is not in the root', () => {
    const page = mount(NotesPage, { props: { rows: ROWS } })

    const rows = page.findAll('[data-testid="note-row"]')
    expect(rows.map((row) => row.attributes('data-path'))).toStrictEqual([
      'Recipes/Bread.md',
      'Cooking.md',
    ])
    expect(rows[0]?.text()).toContain('Bread')
    expect(rows[0]?.text()).toContain('Recipes')
    expect(rows[1]?.text()).toContain('Cooking')
    expect(rows[1]?.text()).not.toContain('.md')
    expect(page.find('[data-testid="notes-empty"]').exists()).toBe(false)
  })

  it('opens the note of the row the person taps', async () => {
    const page = mount(NotesPage, { props: { rows: ROWS } })

    await page.get('[data-path="Cooking.md"]').trigger('click')

    expect(page.emitted('open')).toStrictEqual([['Cooking.md']])
  })

  it('says so when the vault has no note', () => {
    const page = mount(NotesPage, { props: { rows: [] } })

    expect(page.findAll('[data-testid="note-row"]')).toHaveLength(0)
    expect(page.get('[data-testid="notes-empty"]').text()).not.toBe('')
  })
})
