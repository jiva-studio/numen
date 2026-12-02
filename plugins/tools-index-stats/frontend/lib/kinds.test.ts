import { describe, expect, it } from 'vitest'
import { getKind, groupByKind } from './kinds'

describe('the kind of a source', () => {
  it('is told by its file extension', () => {
    const kinds = { md: 'notes', markdown: 'notes', txt: 'notes', pdf: 'pdf', epub: 'epub' }
    for (const [extension, kind] of Object.entries(kinds)) expect(getKind(extension)).toBe(kind)
    for (const extension of ['mp3', 'mp4', 'm4a', 'webm']) expect(getKind(extension)).toBe('media')
    for (const extension of ['docx', '']) expect(getKind(extension)).toBe('other')
  })

  it('adds the extensions up by kind in the fixed order and leaves out a kind with no source', () => {
    expect(
      groupByKind([
        { extension: 'docx', sourceCount: 1, chunkCount: 2 },
        { extension: 'mp3', sourceCount: 2, chunkCount: 40 },
        { extension: 'md', sourceCount: 5, chunkCount: 9 },
        { extension: 'markdown', sourceCount: 1, chunkCount: 1 },
        { extension: 'pdf', sourceCount: 0, chunkCount: 0 },
        { extension: 'epub', sourceCount: 1, chunkCount: 5 },
        { extension: '', sourceCount: 1, chunkCount: 0 },
      ]),
    ).toStrictEqual([
      { kind: 'notes', sources: 6, chunks: 10 },
      { kind: 'epub', sources: 1, chunks: 5 },
      { kind: 'media', sources: 2, chunks: 40 },
      { kind: 'other', sources: 2, chunks: 2 },
    ])
    expect(groupByKind([])).toStrictEqual([])
  })
})
