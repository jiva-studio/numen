import { describe, expect, it } from 'vitest'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import { mapNoteResult, mapWriteResult } from './noteWords'

const file = { path: 'Note.md', size: 12n, mtime: 34n }

describe('mapNoteResult', () => {
  it('carries the body and the file it came out of', () => {
    expect(mapNoteResult({ body: 'text', fileStat: file })).toEqual(
      asValue({ body: 'text', at: '12:0: 34 Note.md' }),
    )
  })

  it('leaves out the file an answer does not name', () => {
    expect(mapNoteResult({ body: 'text' })).toStrictEqual(asValue({ body: 'text' }))
    expect(mapNoteResult({})).toStrictEqual(asValue({ body: '' }))
  })

  it('fails with the error the answer names', () => {
    expect(mapNoteResult({ error: NOTE_ERROR_CODE.TOO_LARGE, body: 'text' })).toEqual(
      asFailure('tooLarge'),
    )
  })
})

describe('mapWriteResult', () => {
  it('calls a file that moved past the caller changed', () => {
    expect(mapWriteResult({ error: NOTE_ERROR_CODE.CONFLICT })).toEqual(asFailure('changed'))
  })

  it('maps any other answer as a note result', () => {
    expect(mapWriteResult({ fileStat: file })).toStrictEqual(
      asValue({ body: '', at: '12:0: 34 Note.md' }),
    )
  })
})
