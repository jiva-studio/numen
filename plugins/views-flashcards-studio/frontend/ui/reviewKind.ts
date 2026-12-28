/**
 * The review of the cards in the window of the desktop.cards target: a tab that opens on the
 * vault the user chose, with the decks of the vault and the session that asks their cards.
 */
import type { ConnectionHost, TabKindRegistration, VaultRelations } from '@numen/plugin-sdk'
import type { ReviewNotices, VaultCounts } from '../decks'
import type { MountView } from '../session'
import { useReview, type Review } from '../model/review'
import { t } from '../lib/t'
import ReviewTab from './ReviewTab.vue'

/** The tab kind the review is rendered in. */
export const REVIEW = 'flashcards.review'

/** The dependencies the review needs from the window it is rendered in. */
export interface ReviewKindDeps {
  readonly counts: VaultCounts
  readonly notices: ReviewNotices
  readonly connections: ConnectionHost
  readonly relations: Pick<VaultRelations, 'resolveLinks'>
  readonly mountView: MountView
  readonly closeTab: (id: string) => void
}

/**
 * The review as a tab kind that opens in the main pane on a vault, saying what it has to say in
 * notices and mounting other plugins' views with `mountView`.
 */
export function createReviewKind(deps: ReviewKindDeps): TabKindRegistration<Review> {
  return {
    kind: REVIEW,
    component: ReviewTab,
    placement: { pane: 'main', order: 0 },
    open: (vault, id) =>
      useReview({
        vault,
        counts: deps.counts,
        notices: deps.notices,
        connections: deps.connections,
        relations: deps.relations,
        mountView: deps.mountView,
        goToVaults: () => deps.closeTab(id),
        getViewport: () => ({
          screen: window.screen.width,
          page: document.documentElement.clientWidth,
        }),
      }),
    getTitle: (state) => state.vaultCount.value?.identity.name ?? t('review.title'),
    onKeyPress: (state, event) => state.onKeyDown(event),
  }
}
