import { computed, defineComponent, h, shallowRef, watch } from 'vue'
import { formatErrorMessage, type PluginUi } from '@numen/plugin-sdk'
import { getLanguage } from '@numen/ui'
import {
  VaultDataCard,
  type DataClient,
  type StatusStore,
  type SyncedData,
  type VaultDataRow,
} from '../vaults'
import './settings.css'

const getText = (texts: Readonly<Record<string, string>>): string =>
  texts[getLanguage()] ?? texts['en'] ?? ''

export function createDataView(
  host: { readonly ui: Pick<PluginUi, 'notices'> },
  client: DataClient,
  store: Pick<StatusStore, 'change'>,
) {
  return defineComponent({
    name: 'DataView',
    inheritAttrs: false,
    setup: () => {
      const entries = shallowRef<readonly SyncedData[]>([])
      let latest = 0
      let pending = 0
      let writes = Promise.resolve()
      const show = (failure: unknown): void =>
        host.ui.notices.show(formatErrorMessage(failure), 'error')
      const load = async (): Promise<void> => {
        const asked = ++latest
        const answer = await client.listSyncedData()
        if (asked === latest && pending === 0) entries.value = answer.entries
      }
      watch(
        () => {
          const change = store.change.value
          return `${change?.status.hasIdentity}/${change?.status.isSyncChosen}/${change?.vaults.length}`
        },
        () => load().catch(show),
        { immediate: true },
      )
      const rows = computed<readonly VaultDataRow[]>(() =>
        entries.value.map((one) => ({
          owner: one.owner,
          id: one.id,
          title: getText(one.titles),
          description: getText(one.descriptions),
          isOn: one.isOn,
        })),
      )
      const toggle = (row: VaultDataRow, isOn: boolean): void => {
        latest++
        entries.value = entries.value.map((one) =>
          one.owner === row.owner && one.id === row.id ? { ...one, isOn } : one,
        )
        pending++
        writes = writes
          .then(() => client.setSyncedData({ owner: row.owner, id: row.id, isOn }))
          .catch(show)
          .then(() => {
            pending--
            if (pending === 0) load().catch(show)
          })
      }
      return () => h(VaultDataCard, { rows: rows.value, onToggle: toggle })
    },
  })
}
