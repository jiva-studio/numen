/**
 * The scroll bar of a box that scrolls is the one the page draws, so a popup that opens over the box
 * covers it. Also the test corpus: each story is run in a browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { Popover } from '../ui/popover'

/** The thickness the stories give the scroll bar, which no platform draws its own at. */
const SIZE = 7

const NOTES = Array.from(
  { length: 40 },
  (_, index) => `Lecture ${index + 1}: the verses of the second chapter`,
)

const meta = {
  title: 'Foundations/Scroll bar',
  parameters: { layout: 'fullscreen' },
  render: () => ({
    components: { Popover },
    setup: () => ({ notes: NOTES, size: `${SIZE}px` }),
    template: `
      <div :style="{ '--numen-scrollbar-size': size }" style="display:flex;flex-direction:column;block-size:20rem;background:var(--numen-surface);color:var(--numen-ink);font-family:var(--numen-font-sans)">
        <div style="display:flex;justify-content:flex-start;block-size:2rem;background:var(--numen-titlebar);border-bottom:1px solid var(--numen-rule)">
          <Popover title="Todos" label="4 todos open">
            <template #trigger>4 todos</template>
            <ul style="inline-size:16rem;margin:0;padding:0.75rem">
              <li>Read the second chapter</li>
              <li>Write out the verses</li>
              <li>Listen to the lecture again</li>
              <li>Send the notes</li>
            </ul>
          </Popover>
        </div>
        <ul aria-label="Notes" style="flex:1;margin:0;padding:0 0.75rem;overflow:auto">
          <li v-for="note in notes" :key="note">{{ note }}</li>
        </ul>
        <pre aria-label="Verse" style="margin:0;overflow:auto">{{ notes.join(' ') }}</pre>
      </div>
    `,
  }),
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** A list longer than its pane takes a scroll bar of the page's own thickness. */
export const PaneThatScrolls: Story = {
  play: async ({ canvasElement }) => {
    const notes = within(canvasElement).getByRole('list', { name: 'Notes' })
    await waitFor(() => expect(notes.offsetWidth - notes.clientWidth).toBe(SIZE))
  },
}

/** A line wider than its box takes a scroll bar of the same thickness along the bottom. */
export const LineThatScrolls: Story = {
  play: async ({ canvasElement }) => {
    const verse = within(canvasElement).getByLabelText('Verse')
    await waitFor(() => expect(verse.offsetHeight - verse.clientHeight).toBe(SIZE))
  },
}
