/**
 * The camera of a device read for the QR code of a link. The stories open no camera: each hands the scanner the answer
 * a camera gives.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { encode } from 'uqr'
import QrScanner from './QrScanner.vue'

const WORDS = {
  starting: 'Starting the camera',
  cameraName: 'Camera',
  rejectedCode: 'This code is not accepted.',
  camera: {
    denied: 'The camera is not allowed.',
    missing: 'No camera found.',
    busy: 'The camera is used by another program.',
    failed: 'The camera did not open.',
  },
}

const meta = {
  title: 'Components/Common/Content/QR scanner',
  component: QrScanner,
  parameters: { layout: 'centered' },
  args: { words: WORDS },
} satisfies Meta<typeof QrScanner>

export default meta
type Story = StoryObj<typeof meta>

/** The camera has not answered: the person has not chosen yet in the question of the machine. */
export const WaitingForPermission: Story = {
  args: { camera: () => new Promise<MediaStream>(() => undefined) },
}

/** The person said no: the box says so and gives no button to ask again. */
export const Denied: Story = {
  args: {
    camera: () => Promise.reject(new DOMException('no', 'NotAllowedError')),
    onUnavailable: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const alert = await within(canvasElement).findByRole('alert')
    await expect(alert).toHaveTextContent('The camera is not allowed.')
    await expect(within(canvasElement).queryByRole('button')).toBeNull()
    await expect(args.onUnavailable).toHaveBeenCalledWith('The camera is not allowed.')
  },
}

/** The machine has no camera: the box says so once the machine was asked three times. */
export const NoCamera: Story = {
  args: { camera: () => Promise.reject(new DOMException('none', 'NotFoundError')) },
  play: async ({ canvasElement }) => {
    const alert = await within(canvasElement).findByRole('alert', undefined, { timeout: 5000 })
    await expect(alert).toHaveTextContent('No camera found.')
  },
}

/** A camera that shows a picture of no code. */
export const Scanning: Story = {
  args: {
    camera: () => {
      const canvas = document.createElement('canvas')
      canvas.width = 320
      canvas.height = 240
      const drawing = canvas.getContext('2d')
      if (drawing !== null) {
        drawing.fillStyle = '#888888'
        drawing.fillRect(0, 0, canvas.width, canvas.height)
      }
      return Promise.resolve(canvas.captureStream(8))
    },
  },
}

const LINK_TEXT =
  'numen://link?v=1&c=AAAAAAAAAAAAAAAAAAAAAA&k=BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB&s=CCCCCCCCCCCCCCCCCCCCCC'
const CELL = 8
const QUIET = 4
const REFRESH_MS = 100
const FRAME_RATE = 8

const filmCode = (text: string) => (): Promise<MediaStream> => {
  const { data: modules } = encode(text, { ecc: 'M', border: 0 })
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = (modules.length + 2 * QUIET) * CELL
  const drawing = canvas.getContext('2d')
  const paint = (isEven: boolean): void => {
    if (drawing === null) return
    drawing.fillStyle = '#ffffff'
    drawing.fillRect(0, 0, canvas.width, canvas.height)
    drawing.fillStyle = '#000000'
    modules.forEach((row, y) =>
      row.forEach((isDark, x) => {
        if (isDark) drawing.fillRect((x + QUIET) * CELL, (y + QUIET) * CELL, CELL, CELL)
      }),
    )
    drawing.fillStyle = isEven ? '#fefefe' : '#ffffff'
    drawing.fillRect(0, 0, 1, 1)
  }
  paint(true)
  let isEven = false
  const stream = canvas.captureStream(FRAME_RATE)
  const refresh = setInterval(() => paint((isEven = !isEven)), REFRESH_MS)
  stream
    .getTracks()
    .forEach((track) => track.addEventListener('ended', () => clearInterval(refresh)))
  return Promise.resolve(stream)
}

/** The camera films the QR code of a link: the scanner says its text once. */
export const ReadsALink: Story = {
  tags: ['behavior'],
  args: { camera: filmCode(LINK_TEXT), onScanned: fn(), onFailed: fn() },
  play: async ({ args, canvasElement }) => {
    await userEvent.click(canvasElement)
    await waitFor(() => expect(args.onScanned).toHaveBeenCalledWith(LINK_TEXT), { timeout: 10_000 })
    await expect(args.onFailed).not.toHaveBeenCalled()
  },
}

/** The camera films a QR code that is not a link of Numen: the scanner says so and gives no text. */
export const ShowsAnInvalidCode: Story = {
  args: {
    camera: filmCode('https://example.org/menu'),
    isAccepted: (text: string) => text.startsWith('numen://link'),
    onScanned: fn(),
    onFailed: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const alert = await within(canvasElement).findByRole('alert', undefined, { timeout: 10_000 })
    await expect(alert).toHaveTextContent('This code is not accepted.')
    await expect(args.onFailed).toHaveBeenCalledWith('This code is not accepted.')
    await expect(args.onScanned).not.toHaveBeenCalled()
  },
}
