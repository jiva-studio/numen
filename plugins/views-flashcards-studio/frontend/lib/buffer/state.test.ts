/**
 * The state of an open deck or card model file: the error code of a failed read or write, and
 * the mark of its tab.
 */
import { describe, expect, it } from 'vitest'
import { convertErrorCode, getMarkOf } from './state'

describe('convertErrorCode', () => {
  it('converts a deck error code to the code of the tab', () => {
    expect(convertErrorCode('deckTooLarge')).toBe('tooLarge')
    expect(convertErrorCode('notADeck')).toBe('notANote')
    expect(convertErrorCode('notFound')).toBe('unreadable')
  })

  it('keeps a code the tab knows', () => {
    expect(convertErrorCode('bodyUnwritable')).toBe('bodyUnwritable')
    expect(convertErrorCode('unreachable')).toBe('unreachable')
    expect(convertErrorCode('changed')).toBe('changed')
  })

  it('returns unreadable for a code the tab does not know', () => {
    expect(convertErrorCode('permissionDenied')).toBe('unreadable')
  })
})

describe('getMarkOf', () => {
  it('marks a saving file as unsaved', () => {
    expect(getMarkOf('saving')).toBe('unsaved')
  })

  it('marks a removed file', () => {
    expect(getMarkOf('gone')).toBe('gone')
  })

  it('does not mark a clean file', () => {
    expect(getMarkOf('clean')).toBeUndefined()
  })
})
