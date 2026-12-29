import { computed } from 'vue'
import type { SheetAction, SheetChoice } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import { getVaultSections } from '../lib/sections'
import type { useVaultListing } from './useVaultListing'

/** The vaults of the listing as the items of the sheet, the id of the open one, and the choice behind an item. */
export function useVaultChoices(
  listing: ReturnType<typeof useVaultListing>,
  getOpenId: () => string,
) {
  const choices = computed(() =>
    getVaultSections(
      listing.vaults.value,
      listing.synced.value.away,
      getOpenId(),
      t('vaults.title'),
    ).flatMap((section) => section.choices),
  )
  return {
    items: computed<readonly SheetAction[]>(() =>
      choices.value.map((one) => ({
        id: one.id,
        text: one.name,
        detail: one.meta,
        isAway: one.isAway,
      })),
    ),
    current: computed(() => choices.value.find((one) => one.isCurrent)?.id ?? ''),
    getChoice: (id: string): SheetChoice | undefined => choices.value.find((one) => one.id === id),
  }
}
