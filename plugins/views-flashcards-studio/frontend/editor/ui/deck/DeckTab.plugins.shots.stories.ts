/** The picture of a deck in a tab of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Layers } from '@lucide/vue'
import { DECK_STATE } from '../../fixtures/deckTab'
import DeckTab from './DeckTab.vue'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/Flashcards Studio deck',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The deck open in a tab of the window, its cards under the sections they stand in. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Sanskrit roots', icon: Layers },
      otherTabs: [{ title: 'Sanskrit nouns', icon: Layers }],
      selected: 'Decks/Sanskrit roots.md',
    },
    screenshot: [{ name: 'deck' }],
  },
  render: () => ({
    components: { DeckTab },
    setup: () => ({ state: DECK_STATE }),
    template: '<div style="height: 100%"><DeckTab :state="state" /></div>',
  }),
}
