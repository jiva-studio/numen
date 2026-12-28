import { defineComponent, h, markRaw } from 'vue'
import type { MenuItem } from '@numen/ui'
import type { LegalDocument } from '@numen/plugin-sdk'
import { t } from '../../lib/t'

/** The item that deletes the cloud data, marked as dangerous. */
export const DANGER_ITEM = markRaw(
  defineComponent({
    name: 'DeleteCloudDataItem',
    setup: () => () => h('span', { class: 'subscription__danger' }, t('cloudData.delete')),
  }),
)

const LEGAL_TEXTS = new Map<string, Parameters<typeof t>[0]>([
  ['terms', 'legal.terms'],
  ['privacy', 'legal.privacy'],
  ['refunds', 'legal.refunds'],
  ['support', 'legal.support'],
])

const getLegalText = ({ id, title }: LegalDocument): string => {
  const key = LEGAL_TEXTS.get(id)
  return key === undefined ? title : t(key)
}

/** One item per legal document of the plugin, the id of an item being `legal:` and the id of the document. */
export function getLegalItems(legal: readonly LegalDocument[]): readonly MenuItem[] {
  return legal.map((one) => ({ id: `legal:${one.id}`, text: getLegalText(one), group: 'legal' }))
}
