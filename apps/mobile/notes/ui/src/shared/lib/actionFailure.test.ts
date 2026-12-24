import { describe, expect, it } from 'vitest'
import { createFailureReporter, type ActionFailure } from './actionFailure'

function reportClause(clause: string): readonly ActionFailure[] {
  const failures: ActionFailure[] = []
  createFailureReporter((failure) => failures.push(failure))('Search failed', clause)
  return failures
}

describe('createFailureReporter', () => {
  it.each(['the request timed out', 'The request timed out.'])(
    'reports the clause "%s" as a sentence without a full stop',
    (clause) => {
      expect(reportClause(clause)).toStrictEqual([
        { title: 'Search failed', reason: 'The request timed out' },
      ])
    },
  )

  it('reports nothing for a canceled call', () => {
    expect(reportClause('')).toStrictEqual([])
  })
})
