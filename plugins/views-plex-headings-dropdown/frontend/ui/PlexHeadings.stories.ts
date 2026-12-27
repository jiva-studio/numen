/**
 * The headings of a note as the plex draws them under a node: the view of the slot over the whole node, run as
 * the plugin registers it, in a surface that is a stand-in for the plex. Also the test corpus: each story is run in
 * a browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import type { NoteHeading } from '@numen/plugin-sdk'
import { HOVER_WAIT } from '../model/useHeadings'
import {
  getRows,
  getView,
  LIMIT,
  PATH,
  renderHeadings,
  SECTIONS,
  type Knobs,
} from '../testing/headingsStory'

const MANY: readonly NoteHeading[] = Array.from({ length: 30 }, (_, index) => ({
  text: `Section ${index + 1}`,
  level: 1,
  line: index * 3,
}))

const meta = {
  title: 'Plugins/Plex Headings Dropdown/Headings',
  args: { headings: SECTIONS, onOpen: fn() },
  parameters: { layout: 'fullscreen' },
  render: renderHeadings,
} satisfies Meta<Knobs>

export default meta
type Story = StoryObj<typeof meta>

/** Choosing a heading opens its note at its line. */
export const ChoosesAHeading: Story = {
  play: async ({ args, canvasElement }) => {
    await userEvent.hover(getView(canvasElement))
    await waitFor(async () => await expect(getRows()).toHaveLength(LIMIT), {
      timeout: HOVER_WAIT * 6,
    })

    await userEvent.click(within(document.body).getByText('Missing information'))

    await expect(args.onOpen).toHaveBeenCalledWith(PATH, 76)
  },
}

/** More headings than fit: six stand, a mark shows there are more, and the wheel scrolls a heading at a time. */
export const ScrollsWithTheWheel: Story = {
  args: { headings: MANY },
  play: async ({ canvasElement }) => {
    await userEvent.hover(getView(canvasElement))
    await waitFor(async () => await expect(getRows()).toHaveLength(LIMIT), {
      timeout: HOVER_WAIT * 6,
    })
    await expect(document.querySelectorAll('.headings__more')).toHaveLength(1)

    const list = document.querySelector('.headings__list')!
    list.dispatchEvent(
      new WheelEvent('wheel', { deltaY: 1, deltaMode: 1, bubbles: true, cancelable: true }),
    )

    await waitFor(async () => await expect(getRows()[0]!.textContent?.trim()).toBe('Section 2'))
    await expect(document.querySelectorAll('.headings__more')).toHaveLength(2)
  },
}

/** Words longer than the list can hold end in an ellipsis, and the row is shown. */
export const LongHeading: Story = {
  args: {
    headings: [
      {
        text: 'A heading that runs on well past anything the box it hangs from could hold, and past the window too',
        level: 1,
        line: 3,
      },
    ],
  },
  play: async ({ canvasElement }) => {
    await userEvent.hover(getView(canvasElement))
    await waitFor(async () => await expect(getRows()).toHaveLength(1), {
      timeout: HOVER_WAIT * 6,
    })

    await waitFor(async () => await expect(getRows()[0]).toBeVisible())
  },
}
