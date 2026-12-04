/**
 * The decks of a vault and the cards due in each: the screen a review opens on, with the decks,
 * their presets and the days reviewed, the count of the cards due in every vault, and the summary
 * rendered beside each vault on the window's list.
 */
import { computed, defineComponent, h, type PropType } from 'vue'
import { VAULT_SUMMARY, type VaultSummaryContext, type ViewRegistration } from '@numen/plugin-sdk'
import type { VaultCounts } from './model/counts'
import VaultSummary from './ui/vaults/VaultSummary.vue'

export { default as Decks } from './ui/Decks.vue'
export { createVaultCounts, type VaultCounts } from './model/counts'
export { createNotices, type ReviewNotices } from './model/notices'
export { useReviewDays } from './model/reviewDays'
export { useVaultPresets } from './model/presets'
export { canStart } from './lib/progress'
export type { Preset, Settings } from './lib/types'
export type { BudgetKeys, DeckCardsDue, VaultCardsDue } from './lib/vault/types'
export type { Tally } from './lib/heatmap/tally'

/** The cards due in each vault, as the view a window mounts beside it on its list. */
export function createVaultSummaryView(counts: VaultCounts): ViewRegistration {
  return {
    capability: VAULT_SUMMARY,
    component: defineComponent({
      name: 'VaultSummaryView',
      props: { context: { type: Object as PropType<VaultSummaryContext>, required: true } },
      setup(props) {
        counts.start()
        const vault = computed(
          () =>
            counts.vaults.value.find((one) => one.identity.vault === props.context.vault) ?? null,
        )
        return () => h(VaultSummary, { vault: vault.value })
      },
    }),
  }
}
