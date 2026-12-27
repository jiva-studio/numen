/** The target variables of when conditions, derived from the path a place passes. Every path is invented. */
import { describe, expect, it } from 'vitest'
import { getTargetValues } from './targetValues'

const TYPES = { md: 'text/markdown', pdf: 'application/pdf', mp3: 'audio/mpeg' }

describe('the target values', () => {
  it('are those of a note, with its type, and of one of several paths', () => {
    expect(
      getTargetValues(
        { path: 'notes/Bees.md', isFolder: false, others: ['notes/Wasps.md'] },
        TYPES,
        { type: 'link' },
      ),
    ).toStrictEqual({
      'target.isRoot': false,
      'target.isFolder': false,
      'target.isMultiple': true,
      'target.isNote': true,
      'target.isFile': false,
      'target.contentType': 'text/markdown',
      'target.noteType': 'link',
      'target.properties': {},
    })
  })

  it('are all false or empty where the place passes no target', () => {
    expect(getTargetValues(undefined, TYPES)).toStrictEqual({
      'target.isRoot': false,
      'target.isFolder': false,
      'target.isMultiple': false,
      'target.isNote': false,
      'target.isFile': false,
      'target.contentType': '',
      'target.noteType': '',
      'target.properties': {},
    })
  })
})
