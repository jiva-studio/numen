/**
 * What the summary next to a vault states: how many cards it has due, or why
 * there is no number.
 */
import type { VaultCardsDue } from '../vault/types'
import { getErrorText, t } from '../../../lib/t'

/**
 * A count, which is nothing while it is on its way, or a sentence where no
 * count will come: the vault is being read, or could not be.
 */
export type VaultSummary =
  | { readonly kind: 'due'; readonly due: number | null }
  | { readonly kind: 'detail'; readonly text: string }

/** The summary of a vault, and a count on its way while the vault has not been named by one. */
export function getVaultSummary(vault: VaultCardsDue | null): VaultSummary {
  if (vault?.isIndexing) return { kind: 'detail', text: t('review.indexing') }
  if (vault?.unread) return { kind: 'detail', text: getErrorText({ message: vault.unread }) }
  if (!vault?.isCounted) return { kind: 'due', due: null }
  return { kind: 'due', due: vault.totals.due + vault.totals.new }
}
