/**
 * The Settings tab of a plugin page: the views that name no tab stand as cards of their own above
 * the card of the rows.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { defineComponent, ref } from 'vue'
import { IslandCard } from '@numen/ui'
import PluginSettings from './PluginSettings.vue'
import type { PluginInfo } from '@/entities/settings'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'

const createView = (title: string) =>
  defineComponent({
    components: { IslandCard },
    template: `<IslandCard title="${title}"><p style="margin:0">${title} of this plugin</p></IslandCard>`,
  })

const PLAIN: Partial<PluginInfo> = {
  settings: [
    { key: 'server', type: 'string', title: 'Server', description: '', default: 'sync.example' },
    { key: 'interval', type: 'number', title: 'Interval', description: '', default: 5 },
  ],
}

const draw = (overrides: Partial<PluginInfo>) => {
  const plugin = createPluginInfo('sample.sync', 'Sample sync', overrides)
  const installation = createInstallation({
    plugins: ref([plugin]),
    getSettingsViews: () => new Map([['vaults', { component: createView('Synced vaults') }]]),
  })
  return {
    components: { PluginSettings },
    setup: () => ({ installation, plugin }),
    template: `
      <div class="numen" style="display:flex;flex-direction:column;gap:1.25rem;inline-size:720px;margin:1.5rem auto">
        <PluginSettings :settings="installation.settings" :host="installation.plugin" :plugin="plugin" :marked="[]" :focused="null" />
      </div>
    `,
  }
}

const meta: Meta = {
  title: 'Screens/Desktop/Settings/Plugin settings',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** A view with no tab stands as a card above the card of the rows. */
export const WithView: Story = {
  render: () => draw({ ...PLAIN, settingsViews: [{ id: 'vaults', title: 'Synced vaults' }] }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByText('Synced vaults')).toBeVisible()
    await expect(canvas.getByText('Server')).toBeVisible()
  },
}

const LISTS: Partial<PluginInfo> = {
  settings: [
    { key: 'enabled', type: 'boolean', title: 'Search tasks', description: '', default: true },
    {
      key: 'ignoredFolders',
      type: 'list',
      title: 'Ignored folders',
      description: 'Folders whose notes are not searched for tasks',
      details: 'Notes inside these folders, and inside the folders below them, are skipped.',
      default: [],
    },
    {
      key: 'ignoredTags',
      type: 'list',
      title: 'Ignored tags',
      description: 'Tags whose notes are not searched for tasks',
      default: [],
    },
  ],
}

/** A list setting stands as a card of its own after the card of the rows, with Add in its header. */
export const WithLists: Story = {
  render: () => {
    const plugin = createPluginInfo('sample.tasks', 'Sample tasks', LISTS)
    const installation = createInstallation({
      plugins: ref([plugin]),
      getSetting: (path) =>
        path[1] === 'ignoredFolders' ? ['templates', 'archive/old', 'drafts'] : undefined,
    })
    return {
      components: { PluginSettings },
      setup: () => ({ installation, plugin }),
      template: `
        <div class="numen" style="display:flex;flex-direction:column;gap:1.25rem;inline-size:720px;margin:1.5rem auto">
          <PluginSettings :settings="installation.settings" :host="installation.plugin" :plugin="plugin" :marked="[]" :focused="null" />
        </div>
      `,
    }
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('heading', { name: 'Ignored folders' })).toBeVisible()
    await expect(canvas.getByRole('list', { name: 'Ignored folders' })).toBeVisible()
    await expect(canvas.getByRole('heading', { name: 'Ignored tags' })).toBeVisible()
    await expect(canvas.getAllByRole('button', { name: 'Add' })).toHaveLength(2)
    await expect(canvas.getByText('No items')).toBeVisible()
  },
}
