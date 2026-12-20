/**
 * The dialog of a device that has the account and links a new one: it shows its QR code at once,
 * says what it waits for, shows the new device to approve, and ends in a clear state.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import type { LinkInfo } from '@/entities/identity'
import type { LinkCalls } from '../../lib/types'
import { HostHarness } from '../../testing/DialogHarness'
import { createCalls, createInfo, createRefusal, WindowFrame } from '../../testing/linkStory'

interface Knobs {
  calls: LinkCalls
  stallMs: number
  onClose: () => void
}

const meta: Meta<Knobs> = {
  title: 'Window/Identity/Link dialog',
  component: HostHarness,
  parameters: { layout: 'fullscreen' },
  args: { calls: createCalls(createInfo()), stallMs: 15_000, onClose: fn() },
  render: (args) => ({
    components: { HostHarness, WindowFrame },
    setup: () => ({ args }),
    template: `
      <WindowFrame>
        <HostHarness
          :calls="args.calls"
          :stall-ms="args.stallMs"
          @close="args.onClose"
        />
      </WindowFrame>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const peer = (overrides: Parameters<typeof createInfo>[0] = {}) =>
  createInfo({
    phase: 'confirmPeer',
    mode: 'show',
    peerName: 'Phone',
    peerFingerprint: '1111 2222 3333 4444 5555 6666 7777 8888',
    ...overrides,
  })

/** The QR code, the steps, the Copy link button and what is waited for. */
export const ShowingQr: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByRole('dialog', { name: 'Link a device' })).toBeVisible()
    await expect(canvas.getByRole('img', { name: 'QR code' })).toBeVisible()
    await expect(
      canvas.getByText('On the other device, choose Use existing and scan this code.'),
    ).toBeVisible()
    await expect(canvas.getByRole('listitem', { current: 'step' })).toHaveTextContent(
      'choose Use existing',
    )
    await expect(canvas.getByRole('button', { name: 'Copy link' })).toBeVisible()
  },
}

/** The server has not made the channel yet: the box of the QR code holds a spinner and Copy link waits. */
export const Preparing: Story = {
  args: { calls: createCalls(createInfo({ phase: 'waitingForChannel', qrText: '' })) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByRole('button', { name: 'Copy link' })).toBeDisabled()
  },
}

/** The server does not answer: the cause, and Try again starts the link again. */
export const Timeout: Story = {
  args: {
    stallMs: 1000,
    calls: createCalls(createInfo({ phase: 'waitingForChannel', qrText: '' })),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(
      await canvas.findByText(/Numen Account server is unavailable/, undefined, { timeout: 8000 }),
    ).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(args.calls.start).toHaveBeenCalledTimes(2))
  },
}

/** The start was refused: the reason and Try again. */
export const Refused: Story = {
  args: { calls: createRefusal('Another link is running.') },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByRole('alert')).toHaveTextContent('Another link is running.')
  },
}

/** The new device is asked about with its name, its fingerprint to approve. */
export const NewDeviceAsked: Story = {
  args: { calls: createCalls(peer()) },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByText('Phone')).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Link device' }))
    await expect(args.calls.decide).toHaveBeenCalledWith(true)
  },
}

/** Declining the new device. */
export const Declined: Story = {
  args: { calls: createCalls(peer()) },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await userEvent.click(await canvas.findByRole('button', { name: "Don't link" }))
    await expect(args.calls.decide).toHaveBeenCalledWith(false)
  },
}

/** The device is linked. */
export const Linked: Story = {
  args: { calls: createCalls(createInfo({ phase: 'linked' })) },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await userEvent.click(await canvas.findByRole('button', { name: 'Done' }))
    await expect(args.onClose).toHaveBeenCalled()
  },
}

/** The identity changed while linking, so the link is closed. */
export const Failed: Story = {
  args: { calls: createCalls(createInfo({ phase: 'failed', reason: 'staleChain' })) },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(await canvas.findByRole('alert')).toHaveTextContent(
      'The identity changed while linking.',
    )
  },
}

/** The core of a link the story moves from phase to phase, answering the approval the way the core does. */
const createStagedCalls = () => {
  let current = createInfo()
  const answer = () => Promise.resolve({ ok: true as const, value: current })
  const calls: LinkCalls = {
    start: fn(answer),
    get: fn(answer),
    decide: fn((isApproved: boolean) => {
      current = isApproved
        ? peer({ phase: 'linked' })
        : peer({ phase: 'failed', reason: 'declined' })
      return Promise.resolve({ ok: true as const, value: undefined })
    }),
    confirmJoin: fn(() => Promise.resolve({ ok: true as const, value: undefined })),
    cancel: fn(() => Promise.resolve({ ok: true as const, value: undefined })),
  }
  return { calls, move: (info: LinkInfo) => (current = info) }
}

const staged = createStagedCalls()

/** The lines each step label takes, and whether the label is wider than its place. */
const readSteps = (dialog: HTMLElement) =>
  Array.from(dialog.querySelectorAll<HTMLElement>('ol li span:nth-child(2)')).map((label) => {
    const range = label.ownerDocument.createRange()
    range.selectNodeContents(label)
    return { lines: range.getClientRects().length, isCut: label.scrollWidth > label.clientWidth }
  })

/**
 * The dialog keeps one box from the first frame to the end: preparing, the server that does not answer, the QR
 * code, the new device to approve, the declined link, the linked device. Each step label stays on one line.
 */
export const KeepsOneSizeThroughEveryStage: Story = {
  args: { stallMs: 1500, calls: staged.calls },
  beforeEach: () => {
    staged.move(createInfo({ phase: 'waitingForChannel', qrText: '' }))
  },
  play: async ({ canvasElement, step }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    const dialog = await canvas.findByRole('dialog', { name: 'Link a device' })
    const boxes: Record<string, DOMRect> = {}
    const measure = (stage: string) => {
      boxes[stage] = dialog.getBoundingClientRect()
    }
    const press = (name: string) => userEvent.click(canvas.getByRole('button', { name }))

    await step('preparing', async () => {
      await expect(canvas.getByRole('button', { name: 'Copy link' })).toBeDisabled()
      measure('preparing')
      await expect(readSteps(dialog)).toStrictEqual([
        { lines: 1, isCut: false },
        { lines: 1, isCut: false },
      ])
    })
    await step('the link did not start', async () => {
      await canvas.findByText('The link did not start', undefined, { timeout: 8000 })
      measure('stalled')
    })
    await step('QR code', async () => {
      staged.move(createInfo())
      await press('Try again')
      await canvas.findByRole('img', { name: 'QR code' })
      measure('qr')
    })
    await step('approve', async () => {
      staged.move(peer())
      await canvas.findByText('Phone', undefined, { timeout: 4000 })
      measure('approve')
      await expect(readSteps(dialog)).toStrictEqual([
        { lines: 1, isCut: false },
        { lines: 1, isCut: false },
      ])
    })
    await step('failed', async () => {
      await press("Don't link")
      await canvas.findByText('The new device was declined.', undefined, { timeout: 4000 })
      measure('failed')
    })
    await step('linked', async () => {
      staged.move(peer())
      await press('Try again')
      await canvas.findByText('Phone', undefined, { timeout: 4000 })
      await press('Link device')
      await canvas.findByText('Phone linked', undefined, { timeout: 4000 })
      measure('linked')
    })

    const first = boxes['preparing']
    for (const [stage, box] of Object.entries(boxes)) {
      await expect({
        stage,
        width: box.width,
        height: box.height,
        x: box.x,
        y: box.y,
      }).toStrictEqual({
        stage,
        width: first?.width,
        height: first?.height,
        x: first?.x,
        y: first?.y,
      })
    }
    await expect(Object.keys(boxes)).toHaveLength(6)
  },
}
