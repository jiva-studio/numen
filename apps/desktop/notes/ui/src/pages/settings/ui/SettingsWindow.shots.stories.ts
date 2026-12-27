/** The picture of the settings in the manual: the tab in the workspace of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { WorkspaceLayout, createPane } from '@numen/workbench'
import type { Tab, Workspace } from '@numen/workbench'
import { Settings as SettingsIcon } from '@lucide/vue'
import { ref, type Component } from 'vue'

import SettingsTab from './SettingsTab.vue'
import { SETTINGS } from '@/entities/tab'
import { createSettingsState } from '@/testing/settings/installation'
import { createShippedInstallation } from '@/testing/settings/shippedInstallation'

/** Every tab this file draws, under the identity the window opens it at. */
const TABS: readonly Tab[] = [{ id: SETTINGS, title: 'Settings' }]

const getTabIcon = () => SettingsIcon

const window = (tab: string, tabPane: Component, state: unknown) => ({
  components: { WorkspaceLayout },
  setup() {
    const layout = ref<Workspace>({
      root: createPane(
        'main',
        TABS.map((one) => one.id),
        tab,
      ),
      axis: 'horizontal',
      focus: 'main',
    })
    return { layout, TABS, tab, tabPane, state, getTabIcon }
  },
  template: `
    <div style="height: 100vh">
      <WorkspaceLayout v-model="layout" :tabs="TABS" handle-label="Resize panes">
        <!-- Lucide draws on a 24 grid, and the stroke is given in those units. -->
        <template #icon="{ id }">
          <component
            :is="getTabIcon(id)"
            v-if="getTabIcon(id)"
            style="inline-size: 100%; block-size: 100%; stroke-width: 1.75; opacity: 0.75"
          />
        </template>

        <template #tab="{ id }">
          <component :is="tabPane" v-if="id === tab" :state="state" />
          <div v-else />
        </template>
      </WorkspaceLayout>
    </div>
  `,
})

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Settings',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const drawSettings = () =>
  window(
    SETTINGS,
    SettingsTab,
    createSettingsState(createShippedInstallation(), { initialPluginId: ref(null) }),
  )

/** The settings of the window and of every plugin installed, each reached from its row. */
export const Settings: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'settings', app: 'docs' }],
  },
  render: () => drawSettings(),
}
