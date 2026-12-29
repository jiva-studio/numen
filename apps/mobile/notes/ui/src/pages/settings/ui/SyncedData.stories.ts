import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { SettingsScreen } from '@/pages/settings'
import { createSettingsPages } from '@/testing/settings/pages'
import { createSettingsPhone } from '@/testing/settings/phone'
import { createStoryThemes } from '@/testing/settings/storyThemes'

const createEntry = (owner: string, id: string, title: string, description: string) => ({
  owner,
  id,
  titles: { en: title },
  descriptions: { en: description },
  isOn: true,
})

const answers = {
  ListSyncedData: {
    entries: [
      createEntry('', 'history', 'History of changes', 'Earlier versions of your notes'),
      createEntry('sample.search', 'embeddings', 'Embeddings', 'Data for search by meaning'),
    ],
  },
}

const meta: Meta = {
  title: 'Screens/Phone/Settings/Synced data',
  component: SettingsScreen,
  parameters: { layout: 'fullscreen' },
  loaders: [
    () => Promise.resolve({ phone: createSettingsPhone({ themes: createStoryThemes(), answers }) }),
  ],
  render: (_, { loaded }) => ({
    components: { SettingsScreen },
    setup: () => {
      const phone = loaded['phone'] as ReturnType<typeof createSettingsPhone>
      return {
        apis: phone.apis,
        stack: createSettingsPages(['sync']),
      }
    },
    template: `
      <div style="block-size: 100dvh">
        <SettingsScreen :apis="apis" :stack="stack" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

export const Sync: Story = {
  play: async ({ canvasElement }) => {
    const embeddings = await within(canvasElement).findByRole('switch', { name: 'Embeddings' })
    await userEvent.click(embeddings)
    await expect(embeddings).not.toBeChecked()
    await userEvent.click(embeddings)
    await expect(embeddings).toBeChecked()
  },
}
