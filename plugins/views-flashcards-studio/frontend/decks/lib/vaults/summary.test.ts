/**
 * The summary translates a vault into what is drawn beside it. What a vault is
 * stays the review's; the window draws what the summary returns.
 */
import { describe, expect, it } from 'vitest'
import type { VaultCardsDue } from '../vault/types'
import { getVaultSummary } from './summary'
import { t } from '../../../lib/t'

const vault = (overrides: Partial<VaultCardsDue> = {}): VaultCardsDue => ({
  identity: { vault: '01A', name: 'Roots', path: '/vaults/Roots' },
  isCounted: true,
  totals: { reviewCards: 0, due: 2, new: 3 },
  decks: [],
  presets: [],
  unread: '',
  isIndexing: false,
  ...overrides,
})

describe('how many cards a vault has waiting', () => {
  it('is what is due and what is new, together', () => {
    expect(getVaultSummary(vault())).toStrictEqual({ kind: 'due', due: 5 })
  })

  it('is nought for a vault counted at nothing', () => {
    expect(getVaultSummary(vault({ totals: { reviewCards: 0, due: 0, new: 0 } }))).toStrictEqual({
      kind: 'due',
      due: 0,
    })
  })

  it('is on its way for a vault not counted yet', () => {
    expect(getVaultSummary(vault({ isCounted: false }))).toStrictEqual({
      kind: 'due',
      due: null,
    })
  })

  it('is on its way for a vault the count has not named yet', () => {
    expect(getVaultSummary(null)).toStrictEqual({ kind: 'due', due: null })
  })
})

describe('a vault with no number to show', () => {
  it('says it is being read, in the summary own words', () => {
    expect(getVaultSummary(vault({ isCounted: false, isIndexing: true }))).toStrictEqual({
      kind: 'detail',
      text: t('review.indexing'),
    })
  })

  it('says why it could not be counted, by the key of the backend', () => {
    const summary = getVaultSummary(vault({ isCounted: false, unread: 'review.notCounted' }))

    expect(summary).toStrictEqual({ kind: 'detail', text: 'The cards could not be counted' })
  })
})
