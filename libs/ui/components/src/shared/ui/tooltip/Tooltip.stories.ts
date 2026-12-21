import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Tooltip, useTooltip } from '.'
import { DARK, expectDark } from '@/shared/fixtures/theme'

interface Knobs {
  text: string
}

const LONG_HINT =
  'Turn on the garden plugin to plan the beds, then choose which seeds go in the shed and which go in the ground this spring.'

const meta: Meta<Knobs> = {
  title: 'Controls/Tooltip',
  parameters: { layout: 'fullscreen' },
  argTypes: { text: { control: 'text' } },
  args: { text: 'Port, Sea, Quay' },
  render: (args) => ({
    components: { Tooltip },
    setup: () => ({ args }),
    template: `<Tooltip :at="{ x: 120, y: 96 }">{{ args.text }}</Tooltip>`,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A button that raises the tooltip, standing where `place` puts it in the window. */
const renderButton = (place: string) => (args: Knobs) => ({
  components: { Tooltip },
  setup: () => ({ args, tip: useTooltip(), place }),
  template: `
      <button
        type="button"
        :style="'position: fixed; ' + place"
        :aria-describedby="tip.describedBy.value"
        @mouseenter="tip.open($event, args.text)"
        @mouseleave="tip.close"
        @focus="tip.open($event, args.text)"
        @blur="tip.close"
      >Seeds</button>
      <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value">{{ tip.text.value }}</Tooltip>
    `,
})

const getRect = (element: Element): DOMRect => element.getBoundingClientRect()

const expectInsideWindow = async (rect: DOMRect): Promise<void> => {
  await expect(rect.left).toBeGreaterThanOrEqual(0)
  await expect(rect.top).toBeGreaterThanOrEqual(0)
  await expect(rect.right).toBeLessThanOrEqual(window.innerWidth)
  await expect(rect.bottom).toBeLessThanOrEqual(window.innerHeight)
}

/** The label of one item. */
export const Label: Story = {
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('tooltip')).toHaveTextContent('Port, Sea, Quay')
  },
}

export const LabelInTheDarkTheme: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('tooltip')).toHaveTextContent('Port, Sea, Quay')
  },
}

/** A label of far too many words wraps onto lines far narrower than the window, and stays inside it. */
export const FarTooManyWords: Story = {
  args: { text: Array.from({ length: 60 }, (_, index) => `Tag ${index + 1}`).join(', ') },
  play: async ({ canvasElement }) => {
    const tooltip = within(canvasElement).getByRole('tooltip')
    await waitFor(() => expect(tooltip).toBeVisible())
    await expect(tooltip).toHaveTextContent('Tag 1, Tag 2, Tag 3')
    await expect(getRect(tooltip).width).toBeLessThan(window.innerWidth / 2)
    await expectInsideWindow(getRect(tooltip))
  },
}

/** Hovered, the tooltip starts just below the tip of the pointer, at its x. */
export const ShowsBelowThePointer: Story = {
  args: { text: LONG_HINT },
  render: renderButton('inset-block-start: 200px; inset-inline-start: 300px;'),
  play: async ({ canvasElement }) => {
    const button = within(canvasElement).getByRole('button', { name: 'Seeds' })
    const pointer = { clientX: getRect(button).left + 4, clientY: getRect(button).top + 4 }
    await userEvent.pointer({ target: button, coords: pointer })
    const tooltip = await waitFor(() => within(canvasElement).getByRole('tooltip'))
    await waitFor(() => expect(tooltip).toBeVisible())
    const rect = getRect(tooltip)
    await expect(Math.round(rect.left)).toBe(Math.round(pointer.clientX))
    await expect(rect.top).toBeGreaterThan(pointer.clientY)
  },
}

/** Hovered at the bottom right corner of the window, it goes above the pointer and stays whole. */
export const StaysInsideTheWindowAtTheCorner: Story = {
  args: { text: LONG_HINT },
  render: renderButton('inset-block-end: 4px; inset-inline-end: 4px;'),
  play: async ({ canvasElement }) => {
    const button = within(canvasElement).getByRole('button', { name: 'Seeds' })
    const pointer = { clientX: getRect(button).left + 4, clientY: getRect(button).top + 4 }
    await userEvent.pointer({ target: button, coords: pointer })
    const tooltip = await waitFor(() => within(canvasElement).getByRole('tooltip'))
    await waitFor(() => expect(tooltip).toBeVisible())
    const rect = getRect(tooltip)
    await expectInsideWindow(rect)
    await expect(rect.bottom).toBeLessThanOrEqual(pointer.clientY)
  },
}

/** Focused from the keyboard, the tooltip is placed under the button. */
export const ShowsUnderTheFocusedButton: Story = {
  args: { text: LONG_HINT },
  render: renderButton('inset-block-start: 200px; inset-inline-start: 300px;'),
  play: async ({ canvasElement }) => {
    await userEvent.tab()
    const button = within(canvasElement).getByRole('button', { name: 'Seeds' })
    await expect(button).toHaveFocus()
    const tooltip = await waitFor(() => within(canvasElement).getByRole('tooltip'))
    await waitFor(() => expect(tooltip).toBeVisible())
    await expect(getRect(tooltip).top).toBeGreaterThanOrEqual(getRect(button).bottom)
  },
}
