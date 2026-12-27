/** The picture of the title bar of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent } from 'storybook/test'
import type { VaultSummary } from '@numen/plugin-sdk'
import { ALL, getPage, getTitle, STATS, TASKS, UPDATE, type Knobs } from '../testing/bar'
import TitleBar from './TitleBar.vue'

const meta: Meta<Knobs> = {
  title: 'Screenshots/Desktop/Plugins/Title bar',
  component: TitleBar,
  args: { appName: 'numen', isMaximized: false, onSwitchVault: fn(), onRunCommand: fn() },
}

export default meta
type Story = StoryObj<Knobs>

const PHYSICS: VaultSummary = { id: 'physics', name: 'Physics' }

/** The bar of the window over the vault of physics notes, its list of vaults open. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-bar', notePath: 'Physics/Carnot cycle.md' },
    screenshot: [{ name: 'title-bar' }],
  },
  args: {
    vaults: {
      vaults: [
        PHYSICS,
        { id: 'sanskrit', name: 'Sanskrit' },
        { id: 'reading', name: 'Reading notes' },
      ],
      current: PHYSICS,
    },
    platform: 'linux',
    buttons: 'mac',
    commands: ALL,
    status: [TASKS, STATS, UPDATE],
  },
  render: (args) => ({
    components: { TitleBar },
    setup: () => ({ args }),
    template: '<TitleBar v-bind="args" />',
  }),
  play: async ({ canvasElement }) => {
    await userEvent.click(getTitle(canvasElement))
    await expect(await getPage(canvasElement).findAllByRole('option')).toHaveLength(3)
  },
}
