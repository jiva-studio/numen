import { defineComponent, h, markRaw } from 'vue'
import type { MenuItem } from '@numen/ui'
import type { LegalDocument } from '@numen/plugin-sdk'
import { WORDS as words } from '../../words'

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
