/** A fingerprint at the widths it is shown in. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import Fingerprint from './Fingerprint.vue'

const VALUE = 'F9D2 40ED 59AF 4B0D 55BB 09D1 D750 C8AD'

const meta = {
  title: 'Components/Common/Content/Fingerprint',
  component: Fingerprint,
  args: { value: VALUE },
  parameters: { layout: 'centered' },
} satisfies Meta<typeof Fingerprint>

export default meta
type Story = StoryObj<typeof meta>

const inWidth = (width: string) => ({
  components: { Fingerprint },
  setup: () => ({ value: VALUE, width }),
  template: `<div :style="{ inlineSize: width, padding: '1rem' }"><Fingerprint :value="value" /></div>`,
})

/** Room for all of it: it reads in full. */
export const Wide: Story = {
  render: () => inWidth('24rem'),
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByLabelText(VALUE)).toBeVisible()
  },
}

/** Less room: the middle is an ellipsis and the last two groups remain. */
export const Narrow: Story = { render: () => inWidth('11rem') }

/** Hardly any room: the tail alone remains. */
export const Tight: Story = { render: () => inWidth('6rem') }

/** A short fingerprint shows the first and the last group, and a copy of it carries the whole value. */
export const Short: Story = {
  args: { isShort: true },
  play: async ({ canvasElement }) => {
    const fingerprint = within(canvasElement).getByLabelText(VALUE)
    await expect(fingerprint).toBeVisible()
    const selection = window.getSelection()!
    selection.selectAllChildren(fingerprint)
    let copied = ''
    const onCopy = () => (copied = selection.toString())
    document.addEventListener('copy', onCopy)
    await userEvent.copy()
    document.removeEventListener('copy', onCopy)
    await expect(copied).toBe(VALUE)
    selection.removeAllRanges()
  },
}

/** Keyboard focus on a short fingerprint opens its full value in a tooltip and blur closes it. */
export const OpensTooltipOnFocus: Story = {
  args: { isShort: true },
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const fingerprint = within(canvasElement).getByLabelText(VALUE)
    await userEvent.tab()
    await expect(fingerprint).toHaveFocus()
    const tooltip = await within(document.body).findByRole('tooltip')
    await expect(tooltip).toHaveTextContent(VALUE)
    await userEvent.tab()
    await waitFor(async () => await expect(within(document.body).queryByRole('tooltip')).toBeNull())
  },
}
