/**
 * The dialog of a new device that joins an account: it opens the camera for the QR code of the
 * other device, says so in the frame of the camera when the machine has none, shows a field for a pasted link on request, and walks
 * through the waiting and the end.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import type { ScannerCamera } from '@numen/ui'
import type { LinkCalls } from '../../lib/types'
import { JoinHarness } from '../../testing/DialogHarness'
import {
  createCalls,
  createInfo,
  createRefusal,
  createCodeCamera,
  QR_TEXT,
  WindowFrame,
} from '../../testing/linkStory'

interface Knobs {
  calls: LinkCalls
  camera: ScannerCamera | undefined
  stallMs: number
  onClose: () => void
}

const meta: Meta<Knobs> = {
  title: 'Screens/Desktop/Identity/Join dialog',
  component: JoinHarness,
  parameters: { layout: 'fullscreen' },
  args: {
    calls: createCalls(createInfo({ role: 'joiner', phase: 'waitingForAccept', mode: 'scan' })),
    camera: () => Promise.reject(new DOMException('none', 'NotFoundError')),
    stallMs: 15_000,
    onClose: fn(),
  },
  render: (args) => ({
    components: { JoinHarness, WindowFrame },
    setup: () => ({ args }),
    template: `
      <WindowFrame>
        <JoinHarness
          :calls="args.calls"
          :stall-ms="args.stallMs"
          v-bind="args.camera ? { camera: args.camera } : {}"
          @close="args.onClose"
        />
      </WindowFrame>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const joiner = (overrides: Parameters<typeof createInfo>[0] = {}) =>
  createInfo({ role: 'joiner', mode: 'scan', accountFingerprint: '', ...overrides })

const submitText = async (canvas: ReturnType<typeof within>, text: string) => {
  await userEvent.click(await canvas.findByRole('button', { name: 'Paste link' }))
  await userEvent.click(await canvas.findByRole('textbox', { name: 'Link from the other device' }))
  await userEvent.paste(text)
  await userEvent.click(canvas.getByRole('button', { name: 'Use link' }))
}

/** The camera is being asked for: a spinner in the frame says so. */
export const StartingCamera: Story = {
  args: { camera: () => new Promise<MediaStream>(() => undefined) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    const dialog = canvas.getByRole('dialog', { name: 'Use existing' })
    await expect(dialog).toBeVisible()
    await expect(canvas.getByRole('status', { name: 'Starting the camera' })).toBeVisible()
  },
}

/** The camera shows its picture in a frame and the QR code of the other device is read; the core has not answered yet, so the scanner stays. */
export const CameraReady: Story = {
  args: {
    camera: createCodeCamera(QR_TEXT),
    stallMs: 600_000,
    calls: {
      ...createCalls(joiner()),
      start: fn(() => new Promise<never>(() => undefined)),
    },
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByText('Scan the code shown on your other device.')).toBeVisible()
    await expect(canvas.queryByRole('textbox')).toBeNull()
    await expect(canvas.getByRole('button', { name: 'Paste link' })).toBeVisible()
    await waitFor(() => expect(args.calls.start).toHaveBeenCalledWith('joiner', 'scan', QR_TEXT), {
      timeout: 10_000,
    })
  },
}

/** No camera on the machine: the frame of the camera says so after a few tries and the dialog shows the field only when the person chooses to paste. */
export const NoCamera: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(
      await canvas.findByText('No camera found.', undefined, { timeout: 5000 }),
    ).toBeVisible()
    await expect(canvas.queryByRole('textbox')).toBeNull()
    await userEvent.click(canvas.getByRole('button', { name: 'Paste link' }))
    await expect(
      await canvas.findByText('Paste the link shown on your other device.'),
    ).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Use link' })).toBeDisabled()
  },
}

/** The person did not allow the camera: the frame of the camera says so and no field shows. */
export const CameraDenied: Story = {
  args: {
    camera: () => Promise.reject(new DOMException('no', 'NotAllowedError')),
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByText('The camera is not allowed.')).toBeVisible()
    await expect(canvas.queryByRole('textbox')).toBeNull()
  },
}

/** The link text is pasted and used. */
export const Filled: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(args.calls.start).toHaveBeenCalledWith('joiner', 'scan', QR_TEXT)
  },
}

/** The core refuses the text: the reason stays under the field. */
export const Refused: Story = {
  args: { calls: createRefusal('This text is not the link of a QR code.') },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, 'nonsense')
    await expect(await canvas.findByRole('alert')).toHaveTextContent('not the link of a QR code')
  },
}

/** The link text is accepted and the other device has to answer. */
export const WaitingForTheOtherDevice: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(await canvas.findByText('Waiting for the other device')).toBeVisible()
    await expect(canvas.getByText('Studio laptop')).toBeVisible()
  },
}

/** The account is offered and joined. */
export const AskedToJoin: Story = {
  args: {
    calls: createCalls(joiner({ phase: 'confirmAccount', accountFingerprint: '3F2A 91C0' })),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(await canvas.findByText('Use identity 3F2A 91C0 on this device?')).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Use identity' }))
    await expect(args.calls.confirmJoin).toHaveBeenCalledWith(true)
  },
}

/** The device has the account. */
export const Linked: Story = {
  args: { calls: createCalls(joiner({ phase: 'linked' })) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(await canvas.findByText('The device is linked')).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Done' })).toBeVisible()
  },
}

/** The other device declined. */
export const Failed: Story = {
  args: { calls: createCalls(joiner({ phase: 'failed', reason: 'declined' })) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(await canvas.findByRole('alert')).toHaveTextContent('The new device was declined.')
    await expect(canvas.getByRole('button', { name: 'Try again' })).toBeVisible()
  },
}

/** The link is sent and the server has not made the channel yet. */
export const Preparing: Story = {
  args: { calls: createCalls(joiner({ phase: 'waitingForChannel', qrText: '' })) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(await canvas.findByText('Preparing the link')).toBeVisible()
  },
}

/** The server does not answer: the link is given up with the cause and Try again. */
export const Timeout: Story = {
  args: { stallMs: 1000, calls: createCalls(joiner({ phase: 'waitingForChannel', qrText: '' })) },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await submitText(canvas, QR_TEXT)
    await expect(
      await canvas.findByText(/Numen Account server is unavailable/, undefined, { timeout: 8000 }),
    ).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(args.calls.start).toHaveBeenCalledTimes(2))
  },
}
