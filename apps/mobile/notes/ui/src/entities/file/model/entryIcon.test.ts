/**
 * The icon a plugin draws for an entry of the vault on the phone, by the name of the icon of the shared library.
 */
import { describe, expect, it } from 'vitest'
import { createNamedIcon } from '@numen/ui'
import { getEntryIcon } from './entryIcon'

describe('getEntryIcon', () => {
  it('draws a shut folder for a folder that is not open', () => {
    expect(getEntryIcon({ isFolder: true }, false)).toBe(createNamedIcon('folder'))
  })

  it('draws an open folder for an open folder', () => {
    expect(getEntryIcon({ isFolder: true }, true)).toBe(createNamedIcon('folder-open'))
  })

  it('draws a file for a file, open or not', () => {
    expect(getEntryIcon({ isFolder: false }, true)).toBe(createNamedIcon('file'))
    expect(getEntryIcon({ isFolder: false }, false)).toBe(createNamedIcon('file'))
  })

  it('draws a file for no entry', () => {
    expect(getEntryIcon(null, true)).toBe(createNamedIcon('file'))
  })
})
