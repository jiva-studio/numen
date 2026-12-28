import { describe, expect, it } from 'vitest'
import {
  findErrorCode,
  formatErrorCodeMessage,
  getErrorWords,
  isStaleAnswer,
} from './errors'
import { ErrorCode as ProtoErrorCode } from './notes'

describe('errors', () => {
  it('translates every note code of the schema into the plugin code', () => {
    expect(findErrorCode({ error: ProtoErrorCode.NOT_FOUND })).toBe('notFound')
    expect(findErrorCode({ error: ProtoErrorCode.NOT_A_NOTE })).toBe('notANote')
    expect(findErrorCode({ error: ProtoErrorCode.INVALID_NAME })).toBe('invalidName')
    expect(findErrorCode({ error: ProtoErrorCode.UNREADABLE })).toBe('unreadable')
  })

  it('translates the codes of a card model, a deck and a preset', () => {
    expect(findErrorCode({ error: ProtoErrorCode.NOT_A_CARD_MODEL })).toBe('notACardModel')
    expect(findErrorCode({ error: ProtoErrorCode.NOT_A_DECK })).toBe('notADeck')
    expect(findErrorCode({ error: ProtoErrorCode.DECK_TOO_LARGE })).toBe('deckTooLarge')
    expect(findErrorCode({ error: ProtoErrorCode.NOT_A_PRESET })).toBe('notAPreset')
  })

  it('returns no code for a success or a stale write', () => {
    expect(findErrorCode({})).toBeNull()
    expect(findErrorCode({ error: ProtoErrorCode.CONFLICT })).toBeNull()
    expect(isStaleAnswer({ error: ProtoErrorCode.CONFLICT })).toBe(true)
    expect(isStaleAnswer({ error: ProtoErrorCode.NOT_FOUND })).toBe(false)
  })

  it('formats each schema code in the words of its plugin code', () => {
    expect(formatErrorCodeMessage(undefined)).toBe('')
    expect(formatErrorCodeMessage(ProtoErrorCode.NOT_FOUND)).toBe(getErrorWords('notFound'))
    expect(formatErrorCodeMessage(ProtoErrorCode.NOT_A_DECK)).toBe(getErrorWords('notADeck'))
    expect(formatErrorCodeMessage(ProtoErrorCode.CONFLICT)).toBe(
      'not saved: the note changed on disk',
    )
    expect(formatErrorCodeMessage('future_code' as ProtoErrorCode)).toBe('internal error')
  })

  it('gives words for every plugin code', () => {
    expect(getErrorWords('unreachable')).toBe('vault unreachable')
    expect(getErrorWords('notAPreset')).toBe('that note is not a preset')
  })
})
