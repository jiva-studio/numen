import { describe, expect, it } from 'vitest'
import { describeError } from './failure'
import { ErrorCode } from './importer'
import { t } from '../lib/t'

describe('describeError', () => {
  it('reads not_found as a note without a web address', () => {
    expect(describeError({ code: ErrorCode.notFound, message: 'not a link' })).toBe(
      t('error.notALink'),
    )
  })

  it('reads failed_precondition as no vault', () => {
    expect(describeError({ code: ErrorCode.failedPrecondition, message: 'no vault' })).toBe(
      t('error.noVault'),
    )
  })

  it('reads any other code as a failure', () => {
    expect(describeError({ code: 'internal', message: 'disk' })).toBe(t('error.unreadable'))
  })
})
