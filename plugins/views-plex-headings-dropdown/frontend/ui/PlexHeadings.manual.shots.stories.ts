/** The picture of the headings under a node of the plex, for the manual. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { HOVER_WAIT } from '../model/useHeadings'
import {
  getRows,
  getView,
  LIMIT,
  renderHeadings,
  SECTIONS,
  type Knobs,
} from '../testing/headingsStory'

const meta = {
  title: 'Screenshots/Desktop/Manual/Plex headings',
  args: { headings: SECTIONS, onOpen: fn() },
  parameters: { layout: 'fullscreen' },
  render: renderHeadings,
} satisfies Meta<Knobs>

export default meta
type Story = StoryObj<typeof meta>

/** The pointer resting on the node brings the first six of its headings out under the box, over the window, and leaving puts them away. */
export const Nesting: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'parts', app: 'docs', over: '.node' }],
  },
  play: async ({ canvasElement }) => {
    const view = getView(canvasElement)
    await expect(getRows()).toHaveLength(0)

    await userEvent.hover(view)
    await waitFor(async () => await expect(getRows()).toHaveLength(LIMIT), {
      timeout: HOVER_WAIT * 6,
    })
    await expect(within(document.body).getByText('The arrow of time')).toBeInTheDocument()
    await expect(within(document.body).queryByText('The demon, and its bookkeeping')).toBeNull()

    await userEvent.unhover(view)
    await waitFor(async () => await expect(getRows()).toHaveLength(0))
  },
}
