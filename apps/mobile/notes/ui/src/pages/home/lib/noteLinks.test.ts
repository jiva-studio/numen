import { describe, expect, it } from 'vitest'
import { createVaultFile } from '@/entities/file'
import { findLinkChoices, findLinkTarget } from './noteLinks'

const FILES = ['Peas.md', 'Beds/Beans.md', 'Beds/Kale and chard.md', 'Beds/plan.pdf', 'C#.md', 'Tea: green.md'].map(
  (path) => createVaultFile(path, path.endsWith('.md'), false),
)

const findPath = (address: string, folder = '') => {
  const target = findLinkTarget(address, folder, FILES)
  return target?.kind === 'file' ? target.path : undefined
}

describe('the note a wikilink names', () => {
  it.each([
    ['its title', 'name://Beans', 'Beds/Beans.md'],
    ['its path', 'name://Beds/Beans.md', 'Beds/Beans.md'],
    ['its path without the extension', 'name://Beds/Beans', 'Beds/Beans.md'],
    ['its title and a heading', 'name://Beans#Rows', 'Beds/Beans.md'],
    ['a title with a hash in it', 'name://C#', 'C#.md'],
    ['a title with a colon in it', 'name://Tea: green', 'Tea: green.md'],
    ['its title in another case', 'name://beans', 'Beds/Beans.md'],
  ])('is found by %s', (_name, address, path) => {
    expect(findPath(address)).toBe(path)
  })

  it('is nothing when no note has the name', () => {
    expect(findLinkTarget('name://Radish', '', FILES)).toBeUndefined()
  })
})

describe('the file a Markdown link leads to', () => {
  it.each([
    ['in the same folder', 'Beans.md', 'Beds', 'Beds/Beans.md'],
    ['in the folder above', '../Peas.md', 'Beds', 'Peas.md'],
    ['in a folder below', './Beds/Beans.md', '', 'Beds/Beans.md'],
    ['from the root of the vault', '/Peas.md', 'Beds', 'Peas.md'],
    ['with encoded spaces', 'Kale%20and%20chard.md', 'Beds', 'Beds/Kale and chard.md'],
    ['in angle brackets', '<Kale and chard.md>', 'Beds', 'Beds/Kale and chard.md'],
    ['with a heading', 'Beans.md#rows', 'Beds', 'Beds/Beans.md'],
    ['that is no note', 'plan.pdf', 'Beds', 'Beds/plan.pdf'],
    ['with a colon in its name', '<Tea: green.md>', '', 'Tea: green.md'],
  ])('is found %s', (_name, address, folder, path) => {
    expect(findPath(address, folder)).toBe(path)
  })

  it.each(['Radish.md', '#rows', '50%.md'])('is nothing for %s', (address) => {
    expect(findLinkTarget(address, 'Beds', FILES)).toBeUndefined()
  })
})

describe('an address with a scheme', () => {
  it.each(['https://example.invalid/tide', 'http://example.invalid'])(
    'opens the page %s',
    (url) => {
      expect(findLinkTarget(url, '', FILES)).toEqual({ kind: 'web', url })
    },
  )

  it.each(['mailto:anna@example.invalid', 'javascript:alert(1)', 'file:///etc/hosts', 'tel:123'])(
    'leads nowhere for %s',
    (address) => {
      expect(findLinkTarget(address, '', FILES)).toBeUndefined()
    },
  )
})

describe('a wikilink that is typed', () => {
  it('is offered the notes whose title has the typed words, and no other file', () => {
    expect(findLinkChoices(FILES, 'be')).toEqual([{ title: 'Beans', type: 'note' }])
    expect(findLinkChoices(FILES, 'plan')).toEqual([])
  })
})
