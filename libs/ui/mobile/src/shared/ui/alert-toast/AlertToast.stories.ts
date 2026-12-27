/** What went wrong, told in a toast near the top of a phone screen. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fireEvent, fn, waitFor, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import AlertToast from './AlertToast.vue'

interface Knobs {
  title: string
  text: string
  onDismiss: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Alert toast',
  component: AlertToast,
  args: { title: 'Seeds not sown', text: 'The bed is dry', onDismiss: fn() },
  render: (args) => ({
    components: { AlertToast },
    setup: () => ({ args }),
    template: `
      <button type="button" style="inline-size: 100%; block-size: 100dvh; background: var(--numen-surface)">
        A page
      </button>
      <AlertToast :title="args.title" :text="args.text" @dismiss="args.onDismiss" />
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const getToast = (canvasElement: HTMLElement) =>
  within(canvasElement.ownerDocument.body).getByRole('alert')

/** A swipe up dismisses the toast. */
export const AToast: Story = {
  play: async ({ args, canvasElement }) => {
    const title = within(getToast(canvasElement)).getByText(args.title)

    await fireEvent.pointerDown(title, { clientX: 200, clientY: 80 })
    await fireEvent.pointerMove(title, { clientX: 200, clientY: 60 })
    await fireEvent.pointerUp(title, { clientX: 200, clientY: 40 })

    await waitFor(() => expect(args.onDismiss).toHaveBeenCalledOnce())
  },
}

/** A title and a text far too long, in Cyrillic and in Arabic, are cut, and the toast keeps its size. */
export const AwkwardText: Story = {
  args: { title: `${RUSSIAN} ${UNBREAKABLE}`, text: `${ARABIC} ${LONG}` },
}

/** A title with no text keeps the size of the toast. */
export const NoText: Story = { args: { text: '' } }
