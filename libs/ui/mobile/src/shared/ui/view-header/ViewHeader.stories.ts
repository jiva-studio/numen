/** The header of a view: its title, the buttons of the view, and a round button for a new item. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { SlidersHorizontal } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import ViewHeader from './ViewHeader.vue'

interface Knobs {
  title: string
  newLabel: string
  hasOptions: boolean
  onNew?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Pages/View header',
  component: ViewHeader,
  args: { title: 'Seeds', newLabel: 'New seed', hasOptions: false },
  render: (args) => ({
    components: { ViewHeader, SlidersHorizontal },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1.25rem; max-inline-size: 26rem">
        <ViewHeader :title="args.title" :new-label="args.newLabel" @new="args.onNew?.()">
          <button v-if="args.hasOptions" type="button" aria-label="Seed options">
            <SlidersHorizontal :size="19" aria-hidden="true" />
          </button>
        </ViewHeader>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The title and the button for a new item. */
export const AViewHeader: Story = {}

/** A button of the view before the round one. */
export const WithOptions: Story = { args: { hasOptions: true } }

/** A title far too long, in Cyrillic and with a word that has nothing to break at. */
export const AwkwardText: Story = {
  args: { title: `${RUSSIAN} ${LONG} ${UNBREAKABLE}`, hasOptions: true },
}

/** The press of the round button is passed on. */
export const MakesANewItem: Story = {
  tags: ['behavior'],
  args: { onNew: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'New seed' }))
    await expect(args.onNew).toHaveBeenCalledTimes(1)
  },
}
