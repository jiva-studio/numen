/** The picture of a deck in the manual and on the landing page. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { DECK_STATE } from '../../fixtures/deckTab'
import DeckTab from './DeckTab.vue'

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Deck',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The cards of a deck, under the sections they stand in. */
export const Deck: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'deck', app: 'docs' },
      { name: 'window-deck', app: 'landing' },
    ],
  },
  render: () => ({
    components: { DeckTab },
    setup: () => ({ state: DECK_STATE }),
    template: '<div style="height: 100vh"><DeckTab :state="state" /></div>',
  }),
}
