/** The pictures of the flashcards window on the landing page. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { h } from 'vue'
import { Decks } from '../decks'
import { CARD, createDeckList, DECKS, renderFrame } from '../fixtures/window'
import { getDayName } from '../lib/day'
import { Session } from '../session'
import type { ReviewCard } from '../session/lib/cards'

const meta: Meta = {
  title: 'Screenshots/Desktop/Landing/Flashcards window',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The decks as the landing page draws them: seven rows, so the window ends under the last one. */
export const CardsDueOnTheLanding: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'window-cards-due', app: 'landing', width: 800, height: 600 }],
  },
  render: () => renderFrame(h(Decks, createDeckList(getDayName(new Date()), DECKS.slice(0, 7)))),
}

/** The card with the forms of the root written out, so the window ends under the answer buttons. */
const LONG_CARD: ReviewCard = {
  ...CARD,
  back:
    CARD.back +
    '\n<p><strong>Imperative:</strong> <em>gaccha</em></p>' +
    '\n<p><strong>Participle:</strong> <em>gata</em></p>' +
    '\n<p><strong>Causative:</strong> <em>gamayati</em></p>' +
    '\n<p><strong>Desiderative:</strong> <em>jigāṃsati</em></p>',
}

/** The answered card as the landing page draws it. */
export const ReviewingOnTheLanding: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'window-review', app: 'landing', width: 800, height: 600 }],
  },
  render: () =>
    renderFrame(
      h(Session, {
        card: LONG_CARD,
        isShown: true,
        left: 161,
        canTakeBack: true,
        at: 'here',
      }),
    ),
}
