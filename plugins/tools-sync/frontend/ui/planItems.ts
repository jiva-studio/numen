import { defineComponent, h, markRaw } from 'vue'
import type { MenuItem } from '@numen/ui'
import type { LegalDocument } from '@numen/plugin-sdk'
import { WORDS as words } from '../words'
import { getOfferDetail, type PlanOffer } from '../lib/subscriptionView'

const getCurrentName = (name: string) =>
  markRaw(
    defineComponent({
      name: 'CurrentPlanName',
      setup: () => () => [
        h('span', name),
        h('span', { class: 'subscription__current-tag' }, words.currentPlan),
      ],
    }),
  )

/** The items of the menu of plans: every plan with its size and price, the current one tagged and not to be chosen. */
export function getPlanItems(offers: readonly PlanOffer[], currentId: string): readonly MenuItem[] {
  return offers.map((offer) => ({
    id: offer.id,
    text: offer.name,
    detail: getOfferDetail(offer),
    ...(offer.id === currentId ? { isDisabled: true, component: getCurrentName(offer.name) } : {}),
  }))
}

/** The item that deletes the cloud data, marked as dangerous. */
export const DANGER_ITEM = markRaw(
  defineComponent({
    name: 'DeleteCloudDataItem',
    setup: () => () => h('span', { class: 'subscription__danger' }, words.deleteCloudData),
  }),
)

/** One item per legal document of the plugin, the id of an item being `legal:` and the id of the document. */
export function getLegalItems(legal: readonly LegalDocument[]): readonly MenuItem[] {
  return legal.map((one) => ({ id: `legal:${one.id}`, text: one.title, group: 'legal' }))
}
