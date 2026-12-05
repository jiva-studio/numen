/**
 * The folder shown on a vault whose name another vault has, tested without a screen.
 */
import { describe, expect, it } from 'vitest'
import { getFolderNotes } from './folders'

const vault = (id: string, name: string, path: string) => ({ id, name, path })

/** The folder shown for a vault of the path, beside another vault of the same name. */
const getFolder = (path: string): string | undefined =>
  getFolderNotes([vault('a', 'notes', path), vault('b', 'notes', '/other/notes')]).get('a')

describe('the folder shown for a vault', () => {
  it('is the last folder of the path above the vault', () => {
    expect(getFolder('/home/rowan/Documents/notes')).toBe('Documents')
  })

  it('is read through a trailing separator', () => {
    expect(getFolder('/home/rowan/Vaults/notes/')).toBe('Vaults')
  })

  it('is read in a Windows path', () => {
    expect(getFolder('C:\\Users\\rowan\\Vaults\\notes')).toBe('Vaults')
    expect(getFolder('C:\\notes')).toBe('C:')
  })

  it('is the root for a vault directly under it', () => {
    expect(getFolder('/notes')).toBe('/')
  })

  it('is nothing for a path with no folder above it', () => {
    expect(getFolder('notes')).toBe('')
    expect(getFolder('')).toBe('')
  })
})

describe('the vaults that are shown with their folder', () => {
  it('are the vaults that share a name, and no other', () => {
    const notes = getFolderNotes([
      vault('a', 'notes', '/home/rowan/Vaults/notes'),
      vault('b', 'Physics', '/home/rowan/Vaults/Physics'),
      vault('c', 'notes', '/home/rowan/Documents/notes'),
    ])

    expect([...notes]).toStrictEqual([
      ['a', 'Vaults'],
      ['c', 'Documents'],
    ])
  })

  it('are none where every name is its own', () => {
    expect(getFolderNotes([vault('a', 'notes', '/x/a'), vault('b', 'heat', '/x/b')]).size).toBe(0)
  })

  it('are told apart by the letters of the name exactly', () => {
    expect(getFolderNotes([vault('a', 'Notes', '/x/a'), vault('b', 'notes', '/y/b')]).size).toBe(0)
  })
})
