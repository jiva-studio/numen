/** The pictures of the flashcards window in the manual: the decks due today and one card answered. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { h } from 'vue'
import { Decks } from '../decks'
import { CARD, createDeckList, renderFrame } from '../fixtures/window'
import { getDayName } from '../lib/day'
import { Session } from '../session'

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Flashcards window',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** What the vault has due today: the goals, the days answered, and the decks. */
export const CardsDue: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'decks', app: 'docs', width: 760, height: 540 }],
  },
  render: () => renderFrame(h(Decks, createDeckList(getDayName(new Date())))),
}

/** One card, answered: the four ways of saying it, and where each leaves it. */
export const Reviewing: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'session', app: 'docs', width: 760, height: 540 }],
  },
  render: () =>
    renderFrame(
      h(Session, {
        card: CARD,
        isShown: true,
        left: 161,
        canTakeBack: true,
        at: 'here',
      }),
    ),
}
