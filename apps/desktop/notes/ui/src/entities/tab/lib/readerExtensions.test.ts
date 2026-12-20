import { describe, expect, it } from 'vitest'
import { findReaderExtensions } from './readerExtensions'

const PLUGINS = [
  { readers: [{ id: 'reader-pdf', extensions: ['pdf'] }] },
  {},
  {
    readers: [
      { id: 'reader-audio', extensions: ['mp3', 'ogg'] },
      { id: 'reader-epub', extensions: ['epub'] },
    ],
  },
]

describe('the extensions of the reader of a tab kind', () => {
  it('are the ones the plugin of the reader lists', () => {
    expect(findReaderExtensions(PLUGINS, 'reader:reader-audio')).toStrictEqual(['mp3', 'ogg'])
    expect(findReaderExtensions(PLUGINS, 'reader:reader-pdf')).toStrictEqual(['pdf'])
  })

  it('are none for a kind that no listed reader has', () => {
    expect(findReaderExtensions(PLUGINS, 'note')).toStrictEqual([])
    expect(findReaderExtensions(PLUGINS, 'reader-audio')).toStrictEqual([])
  })
})
