import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Tooltip, useTooltip } from '.'
import { getPointerPosition, getVisibleFraction, isBefore } from '@/shared/fixtures/browser'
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
      <span data-middle aria-hidden="true" style="position: fixed; inset-block-start: 0; inset-inline-start: 50%;" />
      <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value">{{ tip.text.value }}</Tooltip>
    `,
})

const getShownTooltip = async (canvas: HTMLElement): Promise<HTMLElement> => {
  const tooltip = await waitFor(() => within(canvas).getByRole('tooltip'))
  await waitFor(async () => expect(await getVisibleFraction(tooltip)).toBe(1))
  return tooltip
}

const isOverlapping = (first: Element, second: Element, axis: 'horizontal' | 'vertical'): boolean =>
  !isBefore(first, second, axis) && !isBefore(second, first, axis)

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

/** A label of far too many words is shown whole. */
export const FarTooManyWords: Story = {
  args: { text: Array.from({ length: 60 }, (_, index) => `Tag ${index + 1}`).join(', ') },
  play: async ({ canvasElement }) => {
    const tooltip = await getShownTooltip(canvasElement)
    await expect(tooltip).toHaveTextContent('Tag 1, Tag 2, Tag 3')
  },
}

/** Hovered, a long label wraps short of the middle of the window and starts just below the pointer. */
export const ShowsBelowThePointer: Story = {
  args: { text: LONG_HINT },
  render: renderButton('inset-block-start: 200px; inset-inline-start: 120px;'),
  play: async ({ canvasElement }) => {
    const button = within(canvasElement).getByRole('button', { name: 'Seeds' })
    await userEvent.pointer({ target: button, coords: getPointerPosition(button) })
    const tooltip = await getShownTooltip(canvasElement)
    const middle = canvasElement.querySelector('[data-middle]') as Element
    await expect(isBefore(button, tooltip, 'vertical')).toBe(true)
    await expect(isOverlapping(button, tooltip, 'horizontal')).toBe(true)
    await expect(isBefore(tooltip, middle, 'horizontal')).toBe(true)
  },
}

/** Hovered at the bottom right corner of the window, it goes above the pointer and stays whole. */
export const StaysInsideTheWindowAtTheCorner: Story = {
  args: { text: LONG_HINT },
  render: renderButton('inset-block-end: 4px; inset-inline-end: 4px;'),
  play: async ({ canvasElement }) => {
    const button = within(canvasElement).getByRole('button', { name: 'Seeds' })
    await userEvent.pointer({ target: button, coords: getPointerPosition(button, 0.5, 0.1) })
    const tooltip = await getShownTooltip(canvasElement)
    await expect(isBefore(tooltip, button, 'vertical')).toBe(true)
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
    const tooltip = await getShownTooltip(canvasElement)
    await expect(isBefore(button, tooltip, 'vertical')).toBe(true)
  },
}
