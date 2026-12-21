import { describe, expect, it } from 'vitest'
import { getHealthSummary, type HealthLine } from './line'

const ROUND: HealthLine = {
  id: 'org.example.sync/round-failed',
  text: 'Could not sync the vault «Orchard»',
  severity: 'warning',
}
const SIGN_IN: HealthLine = {
  id: 'org.example.sync/sign-in-failed',
  text: 'Could not sign in',
  severity: 'error',
}

describe('the health lines told as one', () => {
  it('puts an error before the warnings that came first', () => {
    expect(getHealthSummary([ROUND, SIGN_IN])).toStrictEqual({
      title: 'Could not sign in',
      detail: 'Could not sync the vault «Orchard»',
      severity: 'error',
    })
  })

  it('merges a text two plugins report into one', () => {
    const again = { ...ROUND, id: 'org.example.other/round-failed' }
    expect(getHealthSummary([ROUND, again])).toStrictEqual({
      title: ROUND.text,
      detail: '',
      severity: 'warning',
    })
  })

  it('returns null when every plugin works', () => {
    expect(getHealthSummary([])).toBeNull()
  })
})
