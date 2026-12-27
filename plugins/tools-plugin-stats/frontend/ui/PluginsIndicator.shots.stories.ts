/** The picture of the running plugins in the title bar of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { NOW, PLUGINS } from '../fixtures/processes'
import type { PluginProcess } from '../types'
import PluginsIndicator from './PluginsIndicator.vue'
import '../styles.css'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Running plugins',
  component: PluginsIndicator,
  parameters: { layout: 'fullscreen' },
  args: { processes: PLUGINS, phase: 'ready', now: NOW, locale: 'en-US' },
} satisfies Meta<typeof PluginsIndicator>

export default meta
type Story = StoryObj<typeof meta>

const NAMES = ['Embeddings', 'Claude Code', 'Index stats', 'Transcription', 'Notes']

/** The plugins of the window, by the names they are installed under. */
const INSTALLED: readonly PluginProcess[] = PLUGINS.map((one, index) => ({
  ...one,
  pluginName: NAMES[index]!,
  healthText: one.healthText && 'The model does not load',
}))

/** The item in the title bar of the window, with the running plugins listed under it. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Physics/Fluctuation theorem.md' },
    screenshot: [{ name: 'plugins' }],
  },
  args: { processes: INSTALLED },
  render: (args) => ({
    components: { PluginsIndicator },
    setup: () => ({ args }),
    template: '<PluginsIndicator v-bind="args" />',
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: '5 plugins running' }))
    await expect(await canvas.findByRole('dialog', { name: 'Running plugins' })).toBeVisible()
  },
}
