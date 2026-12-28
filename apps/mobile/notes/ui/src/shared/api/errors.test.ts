import { describe, expect, it } from 'vitest'
import { Code, ConnectError } from '@connectrpc/connect'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { ReportedError } from '@numen/result'
import { formatCallClause, formatCodeClause } from './errors'

describe('formatCallClause', () => {
  it.each([
    [
      'a call that timed out',
      new ConnectError('deadline', Code.DeadlineExceeded),
      'the request timed out',
    ],
    ['a core that does not answer', new TypeError('Failed to fetch'), 'Numen is not responding'],
    [
      'an error with a message for the person',
      new ReportedError('the vault is closed'),
      'the vault is closed',
    ],
    [
      'a call the core rejects with a reason of its own',
      new ConnectError('the index is closed', Code.FailedPrecondition),
      'not possible right now',
    ],
  ])('names the reason of %s', (_case, error, clause) => {
    expect(formatCallClause(error)).toBe(clause)
  })

  it('does not show the internal text of the core', () => {
    const error = new ConnectError('open /data/index.db: permission denied', Code.Internal)

    expect(formatCallClause(error)).toBe('Numen had an internal error')
  })

  it('is empty for a canceled call', () => {
    expect(formatCallClause(new ConnectError('aborted', Code.Canceled))).toBe('')
  })
})

describe('formatCodeClause', () => {
  it('says that a note was changed outside Numen', () => {
    expect(formatCodeClause(NOTE_ERROR_CODE.CONFLICT)).toBe('it was changed outside Numen')
  })

  it('is empty for a canceled action', () => {
    expect(formatCodeClause(NOTE_ERROR_CODE.CANCELED)).toBe('')
  })
})
