/**
 * The folder shown beside a vault whose name another vault has, tested without a screen.
 */
import { describe, expect, it } from 'vitest'
import { getFolderNotes, getParentFolder } from './folders'
import type { VaultRow } from '../model/welcome'

const vault = (id: string, name: string, path: string): VaultRow => ({ id, name, path })

describe('the folder a vault lies in', () => {
  it('is the last folder of the path above the vault', () => {
    expect(getParentFolder('/home/rowan/Documents/notes')).toBe('Documents')
  })

  it('is read through a trailing separator', () => {
    expect(getParentFolder('/home/rowan/Vaults/notes/')).toBe('Vaults')
  })

  it('is read in a Windows path', () => {
    expect(getParentFolder('C:\\Users\\rowan\\Vaults\\notes')).toBe('Vaults')
    expect(getParentFolder('C:\\notes')).toBe('C:')
  })

  it('is the root for a vault directly under it', () => {
    expect(getParentFolder('/notes')).toBe('/')
  })

  it('is nothing for a path with no folder above it', () => {
    expect(getParentFolder('notes')).toBe('')
    expect(getParentFolder('')).toBe('')
  })
})

describe('the folders shown to tell vaults apart', () => {
  it('are given to the vaults that share a name and to no other', () => {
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

  it('are given to none where every name is its own', () => {
    expect(getFolderNotes([vault('a', 'notes', '/x/a'), vault('b', 'heat', '/x/b')]).size).toBe(0)
  })

  it('tell names apart by their letters exactly', () => {
    expect(getFolderNotes([vault('a', 'Notes', '/x/a'), vault('b', 'notes', '/y/b')]).size).toBe(0)
  })
})
