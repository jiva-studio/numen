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

function createAnswers() {
  let entries = [
    createEntry('', 'history', 'History of changes', 'Earlier versions of your notes'),
    createEntry('sample.search', 'embeddings', 'Semantic search', 'Data for search by meaning'),
  ]
  return {
    ListSyncedData: () => ({ entries }),
    SetSyncedData: (body: unknown) => {
      const sent = body as { id: string; isOn: boolean }
      entries = entries.map((one) => (one.id === sent.id ? { ...one, isOn: sent.isOn } : one))
      return {}
    },
  }
}

const meta: Meta = {
  title: 'Screens/Phone/Settings/Synced data',
  component: SettingsScreen,
  parameters: { layout: 'fullscreen' },
  loaders: [
    () => {
      const setup = { themes: createStoryThemes(), answers: createAnswers() }
      return Promise.resolve({ phone: createSettingsPhone(setup) })
    },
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
    const embeddings = await within(canvasElement).findByRole('switch', { name: 'Semantic search' })
    await userEvent.click(embeddings)
    await expect(embeddings).not.toBeChecked()
    await userEvent.click(embeddings)
    await expect(embeddings).toBeChecked()
  },
}
