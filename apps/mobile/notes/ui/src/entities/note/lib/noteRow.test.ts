/**
 * A note of the vault as the list of the phone shows it: its title without `.md` and the folder it is filed in.
 */
import { describe, expect, it } from 'vitest'
import { createNoteRow, getNoteRef } from './noteRow'

describe('createNoteRow', () => {
  it('shows a note in a folder by its name without .md, in its folder', () => {
    expect(createNoteRow('Garden/Seeds 2027.md')).toStrictEqual({
      path: 'Garden/Seeds 2027.md',
      title: 'Seeds 2027',
      folder: 'Garden',
    })
  })

  it('shows a note in a nested folder in the folder before its last slash', () => {
    expect(createNoteRow('Garden/Beds/Tomatoes.md')).toStrictEqual({
      path: 'Garden/Beds/Tomatoes.md',
      title: 'Tomatoes',
      folder: 'Garden/Beds',
    })
  })

  it('shows a note at the top of the vault in no folder', () => {
    expect(createNoteRow('Tomatoes.md')).toStrictEqual({ path: 'Tomatoes.md', title: 'Tomatoes', folder: '' })
  })

  it('keeps the whole name of a file that is not a note', () => {
    expect(createNoteRow('Garden/plan.md.txt')).toStrictEqual({
      path: 'Garden/plan.md.txt',
      title: 'plan.md.txt',
      folder: 'Garden',
    })
  })
})

describe('getNoteRef', () => {
  it('names a note by its path and title', () => {
    expect(getNoteRef('Garden/Seeds 2027.md')).toStrictEqual({ path: 'Garden/Seeds 2027.md', title: 'Seeds 2027' })
  })

  it('names no note by empty strings', () => {
    expect(getNoteRef(null)).toStrictEqual({ path: '', title: '' })
  })
})
