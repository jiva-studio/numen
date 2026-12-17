import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { HomeVault } from '../../lib/home'
import NotePage from './NotePage.vue'

const VAULT: HomeVault = {
  id: 'garden',
  name: 'Garden',
  initial: 'G',
  hue: 4,
  items: [
    { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text' },
    { path: 'Beds/Beans.md', title: 'Beans', folder: 'Beds', kind: 'text' },
  ],
}

const mountNote = (isEditing = false) =>
  mount(NotePage, {
    props: {
      item: VAULT.items[0]!,
      vault: VAULT,
      body: '# Peas\n## Rows\n- Next to [[Beans]]',
      isEditing,
      draft: '# Peas',
    },
  })

describe('a note page', () => {
  it('reads the prose, with the vault as the folder of a note at its root', () => {
    const page = mountNote()
    expect(page.get('.note-page__folder').text()).toBe('Garden')
    expect(page.get('h1').text()).toBe('Peas')
    expect(page.get('h2').text()).toBe('Rows')
    expect(page.get('.note-page__item').text()).toBe('Next to Beans')
  })

  it('opens the note a link names', async () => {
    const page = mountNote()
    await page.get('.note-page__link').trigger('click')
    expect(page.emitted('open')).toEqual([['Beds/Beans.md']])
  })

  it('edits the Markdown in a field', async () => {
    const page = mountNote(true)
    await page.get('textarea').setValue('# Peas and beans')
    expect(page.emitted('update:draft')).toEqual([['# Peas and beans']])
  })
})
