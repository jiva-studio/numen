import { describe, expect, it } from 'vitest'
import { NOTE_ERROR_CODE } from '../clients'
import { formatErrorCodeMessage } from '@numen/result'
import { getErrorWords, getKnownErrorCode } from './codes'

describe('the words of an error code', () => {
  it('are the words the wire gives the code of the schema', () => {
    expect(getErrorWords('notFound')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.NOT_FOUND))
    expect(getErrorWords('notANote')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.NOT_A_NOTE))
    expect(getErrorWords('notText')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.NOT_TEXT))
    expect(getErrorWords('tooLarge')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.TOO_LARGE))
    expect(getErrorWords('bodyUnwritable')).toBe(
      formatErrorCodeMessage(NOTE_ERROR_CODE.BODY_UNWRITABLE),
    )
    expect(getErrorWords('unreadable')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.UNREADABLE))
    expect(getErrorWords('alreadyExists')).toBe(
      formatErrorCodeMessage(NOTE_ERROR_CODE.ALREADY_EXISTS),
    )
    expect(getErrorWords('invalidName')).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.INVALID_NAME))
    expect(getErrorWords('readOnly')).toBe('This vault is read only')
  })

  it('say that the vault could not be reached where it did not answer', () => {
    expect(getErrorWords('unreachable')).toBe('vault unreachable')
  })
})

describe('a code given as text', () => {
  it('is the code the window words, where it words it', () => {
    expect(getKnownErrorCode('alreadyExists')).toBe('alreadyExists')
    expect(getKnownErrorCode('unreachable')).toBe('unreachable')
  })

  it('is unreadable where the window has no words for it', () => {
    expect(getKnownErrorCode('changed')).toBe('unreadable')
    expect(getKnownErrorCode('')).toBe('unreadable')
  })
})
