import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VaultFile } from '@/entities/file'
import NotePage from './NotePage.vue'

const FILES: readonly VaultFile[] = [
  { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text', isNote: true, isAbsent: false },
  {
    path: 'Beds/Beans.md',
    title: 'Beans',
    folder: 'Beds',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Beds/Kale.md',
    title: 'Kale',
    folder: 'Beds',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
]

const mountNote = (isEditing = false) =>
  mount(NotePage, {
    props: {
      file: FILES[0]!,
      vaultName: 'Garden',
      files: FILES,
      prose: '# Peas\n## Rows\n- Next to [[Beans]] and [[Beds/Kale]]',
      isEditing,
    },
  })

describe('a note page', () => {
  it('reads the prose, with the vault as the folder of a note at its root', () => {
    const page = mountNote()
    expect(page.get('.note-page__folder').text()).toBe('Garden')
    expect(page.get('h1').text()).toBe('Peas')
    expect(page.get('h2').text()).toBe('Rows')
    expect(page.get('.note-page__item').text()).toBe('Next to Beans and Beds/Kale')
  })

  it('opens the note a link names by its title or its path', async () => {
    const page = mountNote()
    const [beans, kale] = page.findAll('.note-page__link')
    await beans!.trigger('click')
    await kale!.trigger('click')
    expect(page.emitted('open')).toEqual([['Beds/Beans.md'], ['Beds/Kale.md']])
  })

  it('edits the Markdown in a field', async () => {
    const page = mountNote(true)
    expect(page.find('article').exists()).toBe(false)
    await page.get('textarea').setValue('# Peas and beans')
    expect(page.emitted('update:prose')).toEqual([['# Peas and beans']])
  })
})
