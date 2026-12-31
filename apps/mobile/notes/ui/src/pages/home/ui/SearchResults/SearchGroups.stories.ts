import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { ref } from 'vue'
import { getLanguage, setLanguage } from '@numen/ui'
import { getVisibleFraction } from '@numen/ui/testing'
import { t } from '@/shared/lib/t'
import SearchGroups from './SearchGroups.vue'

const meta: Meta = {
  title: 'Screens/Phone/Home/Search sources',
  component: SearchGroups,
  render: () => ({
    components: { SearchGroups },
    setup: () => ({ scope: ref('all') }),
    template: `
      <div style="box-sizing: border-box; inline-size: 23.4375rem; padding-inline: 1.25rem">
        <SearchGroups :scopes="['all', 'notes', 'files', 'chats']" :scope="scope" @scope="scope = $event" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

function createSearchStory(language: string): Story {
  return {
    beforeEach: () => {
      const previous = getLanguage()
      setLanguage(language)
      return () => setLanguage(previous)
    },
    play: async ({ canvasElement }) => {
      const canvas = within(canvasElement)
      const sources = canvas.getByRole('radiogroup', { name: t('home.searchSources') })
      for (const key of ['home.allSources', 'home.notes', 'home.files', 'chat.chats'] as const) {
        const name = t(key)
        const choice = within(sources).getByRole('radio', { name })
        const label = within(choice).getByText(name)
        await expect(await getVisibleFraction(choice)).toBe(1)
        await expect(label.scrollWidth, name).toBeLessThanOrEqual(label.clientWidth)
      }
      const notes = canvas.getByRole('radio', { name: t('home.notes') })
      await userEvent.click(notes)
      await expect(notes).toBeChecked()
    },
  }
}

export const English = createSearchStory('en')
export const Russian = createSearchStory('ru')
