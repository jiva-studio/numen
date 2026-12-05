/** A machine with several cameras: the scanner lists them, restarts the stream on the one chosen, and remembers it. */
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { rememberCamera } from '@/shared/api/camera'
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

interface Machine {
  getUserMedia: ReturnType<
    typeof vi.fn<(constraints: MediaStreamConstraints) => Promise<MediaStream>>
  >
  stops: Map<string, ReturnType<typeof vi.fn>>
}

const installMachine = (cameras: readonly { id: string; label: string }[]): Machine => {
  const stops = new Map<string, ReturnType<typeof vi.fn>>()
  const getUserMedia = vi.fn(async (constraints: MediaStreamConstraints) => {
    const video = constraints.video
    const exact = typeof video === 'object' ? video.deviceId : undefined
    const id =
      typeof exact === 'object' && 'exact' in exact ? String(exact.exact) : (cameras[0]?.id ?? '')
    const stop = vi.fn()
    stops.set(id, stop)
    const track = { stop, getSettings: () => ({ deviceId: id }) }
    return { getTracks: () => [track], getVideoTracks: () => [track] } as unknown as MediaStream
  })
  const enumerateDevices = vi.fn(async () =>
    cameras.map(({ id, label }) => ({ kind: 'videoinput', deviceId: id, label })),
  )
  Object.defineProperty(navigator, 'mediaDevices', {
    value: { getUserMedia, enumerateDevices },
    configurable: true,
  })
  return { getUserMedia, stops }
}

const TWO = [
  { id: 'rgb', label: 'Integrated RGB Camera' },
  { id: 'brio', label: 'MX Brio' },
]

let scanner: VueWrapper | undefined

const openScanner = async () => {
  scanner = mount(QrScanner, { props: { words: WORDS }, attachTo: document.body })
  await flushPromises()
  return scanner
}

const getSelect = () => document.body.querySelector<HTMLButtonElement>('button[data-slot="select"]')
const getRows = () => Array.from(document.body.querySelectorAll<HTMLElement>('.menu__item'))

const choose = async (text: string) => {
  getSelect()?.click()
  await flushPromises()
  getRows()
    .find((row) => row.textContent?.includes(text))
    ?.click()
  await flushPromises()
}

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue(undefined)
})

afterEach(() => {
  scanner?.unmount()
  scanner = undefined
  rememberCamera('')
  Reflect.deleteProperty(navigator, 'mediaDevices')
  vi.restoreAllMocks()
})

describe('the choice of the camera in a QR scanner', () => {
  it('shows the select with the names of the cameras when the machine has two', async () => {
    installMachine(TWO)
    await openScanner()
    expect(getSelect()?.textContent).toContain('Integrated RGB Camera')
    getSelect()?.click()
    await flushPromises()
    expect(getRows().map((row) => row.textContent?.trim())).toStrictEqual([
      'Integrated RGB Camera',
      'MX Brio',
    ])
  })

  it('shows the select while the video is still starting', async () => {
    installMachine(TWO)
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockReturnValue(new Promise<void>(() => undefined))
    await openScanner()
    expect(getSelect()).not.toBeNull()
  })

  it('tells cameras of one name apart by their position', async () => {
    installMachine([
      { id: 'rgb', label: 'Integrated RGB Camera' },
      { id: 'grey', label: 'Integrated RGB Camera' },
      { id: 'brio', label: 'MX Brio' },
    ])
    await openScanner()
    getSelect()?.click()
    await flushPromises()
    expect(getRows().map((row) => row.textContent?.trim())).toStrictEqual([
      'Integrated RGB Camera',
      'Integrated RGB Camera (2)',
      'MX Brio',
    ])
  })

  it('shows no select for the one nameless entry a machine lists before a camera is allowed', async () => {
    installMachine([{ id: '', label: '' }])
    await openScanner()
    expect(getSelect()).toBeNull()
  })

  it('shows no select when the machine has one camera', async () => {
    installMachine([TWO[0] as (typeof TWO)[number]])
    await openScanner()
    expect(getSelect()).toBeNull()
  })

  it('opens the default camera first and the chosen one after the choice', async () => {
    const machine = installMachine(TWO)
    await openScanner()
    expect(machine.getUserMedia).toHaveBeenCalledTimes(1)
    expect(machine.getUserMedia.mock.calls[0]?.[0]).toStrictEqual({
      video: { facingMode: { ideal: 'environment' } },
    })
    await choose('MX Brio')
    expect(machine.getUserMedia).toHaveBeenCalledTimes(2)
    expect(machine.getUserMedia.mock.calls[1]?.[0]).toStrictEqual({
      video: { deviceId: { exact: 'brio' } },
    })
    expect(getSelect()?.textContent).toContain('MX Brio')
  })

  it('stops the stream of the first camera when another is chosen and the last one when it unmounts', async () => {
    const machine = installMachine(TWO)
    const open = await openScanner()
    await choose('MX Brio')
    expect(machine.stops.get('rgb')).toHaveBeenCalledOnce()
    expect(machine.stops.get('brio')).not.toHaveBeenCalled()
    open.unmount()
    scanner = undefined
    expect(machine.stops.get('brio')).toHaveBeenCalledOnce()
  })

  it('starts the next scanner with the camera chosen before', async () => {
    const machine = installMachine(TWO)
    const first = await openScanner()
    await choose('MX Brio')
    first.unmount()
    machine.getUserMedia.mockClear()
    await openScanner()
    expect(machine.getUserMedia.mock.calls[0]?.[0]).toStrictEqual({
      video: { deviceId: { exact: 'brio' } },
    })
  })

  it('opens the default camera when the one chosen before is gone', async () => {
    const machine = installMachine(TWO)
    rememberCamera('gone')
    machine.getUserMedia.mockImplementationOnce(() =>
      Promise.reject(new DOMException('none', 'OverconstrainedError')),
    )
    await openScanner()
    expect(machine.getUserMedia.mock.calls[1]?.[0]).toStrictEqual({
      video: { facingMode: { ideal: 'environment' } },
    })
  })

  it('says why a chosen camera does not open and keeps the select to choose another', async () => {
    const machine = installMachine(TWO)
    await openScanner()
    machine.getUserMedia.mockImplementationOnce(() =>
      Promise.reject(new DOMException('busy', 'NotReadableError')),
    )
    await choose('MX Brio')
    expect(document.body.querySelector('[role="alert"]')?.textContent).toBe(
      'The camera is used by another program.',
    )
    expect(getSelect()).not.toBeNull()
  })
})

describe('the frames of a QR scanner whose video is slow to start', () => {
  afterEach(() => {
    scanner?.unmount()
    scanner = undefined
    Reflect.deleteProperty(navigator, 'mediaDevices')
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('reads a frame on every tick and keeps every track running', async () => {
    vi.useFakeTimers()
    const machine = installMachine(TWO)
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockReturnValue(new Promise<void>(() => undefined))
    vi.spyOn(HTMLVideoElement.prototype, 'videoWidth', 'get').mockReturnValue(4)
    const getImageData = vi.fn(() => ({
      data: new Uint8ClampedArray(64 * 64 * 4),
      width: 64,
      height: 64,
    }))
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      drawImage: () => undefined,
      getImageData,
    } as unknown as CanvasRenderingContext2D)
    scanner = mount(QrScanner, { attachTo: document.body })
    await vi.advanceTimersByTimeAsync(10 * 125)
    expect(getImageData.mock.calls.length).toBeGreaterThanOrEqual(10)
    expect(machine.getUserMedia).toHaveBeenCalledOnce()
    expect(machine.stops.get('rgb')).not.toHaveBeenCalled()
  })
})
