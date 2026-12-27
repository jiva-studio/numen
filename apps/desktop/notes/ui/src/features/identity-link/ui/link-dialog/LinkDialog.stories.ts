/**
 * The dialog of a device that has the account and links a new one: it shows its QR code at once,
 * says what it waits for, shows the new device to approve, and ends in a clear state.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { fn } from 'storybook/test'
import type { LinkCalls } from '../../lib/types'
import { HostHarness } from '../../testing/DialogHarness'
import { createCalls, createInfo, createRefusal, WindowFrame } from '../../testing/linkStory'

interface Knobs {
  calls: LinkCalls
  stallMs: number
  onClose: () => void
}

const meta: Meta<Knobs> = {
  title: 'Screens/Desktop/Identity/Link dialog',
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
export const ShowingQr: Story = {}

/** The server has not made the channel yet: the box of the QR code holds a spinner and Copy link waits. */
export const Preparing: Story = {
  args: { calls: createCalls(createInfo({ phase: 'waitingForChannel', qrText: '' })) },
}

/** The server does not answer: the cause, and Try again starts the link again. */
export const Timeout: Story = {
  args: {
    stallMs: 1000,
    calls: createCalls(createInfo({ phase: 'waitingForChannel', qrText: '' })),
  },
}

/** The start was refused: the reason and Try again. */
export const Refused: Story = {
  args: { calls: createRefusal('Another link is running.') },
}

/** The new device is asked about with its name, its fingerprint to approve. */
export const NewDeviceAsked: Story = {
  args: { calls: createCalls(peer()) },
}

/** The device is linked. */
export const Linked: Story = {
  args: { calls: createCalls(createInfo({ phase: 'linked' })) },
}

/** The identity changed while linking, so the link is closed. */
export const Failed: Story = {
  args: { calls: createCalls(createInfo({ phase: 'failed', reason: 'staleChain' })) },
}
