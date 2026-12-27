/** A line of text on a settings page, outside the groups. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import PageNote from './PageNote.vue'

interface Knobs {
  tone: 'alarm' | undefined
  isIntro: boolean
  isCentered: boolean
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Pages/Page note',
  component: PageNote,
  args: { tone: undefined, isIntro: false, isCentered: false },
  render: (args) => ({
    components: { PageNote },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <PageNote :tone="args.tone" :is-intro="args.isIntro" :is-centered="args.isCentered">
          Sow the herbs after the last frost, a finger deep.
        </PageNote>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** What the page is for. */
export const Plain: Story = {
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByText(/Sow the herbs/)).toBeVisible()
  },
}

/** What the page is for, right under its title. */
export const Intro: Story = { args: { isIntro: true } }

/** What went wrong. */
export const Alarm: Story = { args: { tone: 'alarm' } }

/** Under a code to scan. */
export const Centered: Story = { args: { isCentered: true } }
