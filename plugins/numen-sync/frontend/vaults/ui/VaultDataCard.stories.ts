import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { ref } from 'vue'
import type { VaultsClient } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import VaultDataCard from './VaultDataCard.vue'
import type { VaultDataRow } from './VaultDataCard.types'
import VaultsView from './VaultsView.vue'
import '../../styles.css'
import '../../ui/settings.css'

const NOW = new Date('2026-11-23T12:00:00Z')

const createRows = (): VaultDataRow[] => [
  {
    owner: 'app',
    id: 'history',
    title: 'History of changes',
    description: 'Earlier versions of your notes',
    isOn: true,
  },
  {
    owner: 'sample.search',
    id: 'embeddings',
    title: 'Embeddings',
    description: 'Data for search by meaning',
    isOn: true,
  },
]

const createClient = (): VaultsClient => ({
  listVaults: () =>
    Promise.resolve({
      vaults: [
        {
          id: 'work',
          name: 'Work',
          path: '/home/person/Work',
          state: 'connected',
          lastSyncedAt: '2026-11-23T11:55:00Z',
          conflictCount: 0,
          remoteId: 'aa11',
          ...NO_TRANSFER,
          problem: '',
        },
      ],
    }),
  listRemoteVaults: () => Promise.resolve({ vaults: [] }),
  getConnectPreview: () => Promise.resolve({ differCount: 0 }),
  resolveDeletions: () => Promise.resolve(),
  connectVault: () => Promise.resolve(),
  stopSyncingVault: () => Promise.resolve(),
  deleteCloudVault: () => Promise.resolve(),
  getStatus: () =>
    Promise.resolve({
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    }),
})

const PAGE = `
  <div style="display:flex;flex-direction:column;gap:1.25rem;max-inline-size:45rem;margin-inline:auto;padding:1.5rem">
    <VaultsView :client="client" :now="now" />
    <VaultDataCard :rows="rows" @toggle="onToggle" />
  </div>
`

const createPage = () => ({
  components: { VaultsView, VaultDataCard },
  setup: () => {
    const rows = ref(createRows())
    const onToggle = (changed: VaultDataRow, isOn: boolean): void => {
      rows.value = rows.value.map((row) => (row.id === changed.id ? { ...row, isOn } : row))
    }
    return { rows, onToggle, client: createClient(), now: () => NOW }
  },
  template: PAGE,
})

const meta: Meta = {
  title: 'Plugins/Numen Sync/Synced data',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

export const InTheWindow: Story = {
  parameters: { frame: { place: 'tab', tab: { title: 'Numen Sync' } } },
  render: () => createPage(),
  play: async ({ canvasElement }) => {
    const embeddings = await within(canvasElement).findByRole('switch', { name: 'Embeddings' })
    await userEvent.click(embeddings)
    await expect(embeddings).not.toBeChecked()
    await userEvent.click(embeddings)
    await expect(embeddings).toBeChecked()
  },
}
