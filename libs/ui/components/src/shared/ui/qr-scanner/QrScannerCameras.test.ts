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

interface Listing {
  id: string
  label: string
}

interface Machine {
  list: (next: readonly Listing[]) => void
  changeDevices: () => void
  getUserMedia: ReturnType<
    typeof vi.fn<(constraints: MediaStreamConstraints) => Promise<MediaStream>>
  >
  stops: Map<string, ReturnType<typeof vi.fn>>
}

const installMachine = (first: readonly Listing[]): Machine => {
  let cameras = first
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
  const devices = Object.assign(new EventTarget(), { getUserMedia, enumerateDevices })
  Object.defineProperty(navigator, 'mediaDevices', { value: devices, configurable: true })
  return {
    getUserMedia,
    stops,
    list: (next) => (cameras = next),
    changeDevices: () => devices.dispatchEvent(new Event('devicechange')),
  }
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

  it('numbers cameras of one name by their position', async () => {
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

  it('shows the select when the remembered camera cannot be opened and switches to another', async () => {
    const machine = installMachine(TWO)
    rememberCamera('brio')
    machine.getUserMedia.mockImplementationOnce(() =>
      Promise.reject(new DOMException('busy', 'NotReadableError')),
    )
    await openScanner()
    expect(document.body.querySelector('[role="alert"]')?.textContent).toBe(
      'The camera is used by another program.',
    )
    expect(getSelect()?.textContent).toContain('MX Brio')
    await choose('Integrated RGB Camera')
    expect(machine.getUserMedia.mock.calls[1]?.[0]).toStrictEqual({
      video: { deviceId: { exact: 'rgb' } },
    })
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
    expect(getSelect()?.textContent).toContain('Integrated RGB Camera')
  })

  it('shows the select when the default camera cannot be opened', async () => {
    const machine = installMachine(TWO)
    machine.getUserMedia.mockImplementationOnce(() =>
      Promise.reject(new DOMException('busy', 'NotReadableError')),
    )
    await openScanner()
    expect(getSelect()?.textContent).toContain('Camera')
    await choose('MX Brio')
    expect(machine.getUserMedia.mock.calls[1]?.[0]).toStrictEqual({
      video: { deviceId: { exact: 'brio' } },
    })
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
  })

  it('does not show the raw identifier of a missing remembered camera when the fallback also fails', async () => {
    const machine = installMachine(TWO)
    rememberCamera('gone')
    machine.getUserMedia
      .mockImplementationOnce(() =>
        Promise.reject(new DOMException('none', 'OverconstrainedError')),
      )
      .mockImplementationOnce(() => Promise.reject(new DOMException('busy', 'NotReadableError')))
    await openScanner()
    expect(getSelect()?.textContent).not.toContain('gone')
    expect(getSelect()?.textContent).toContain('Camera')
  })

  it('shows no select when the camera is not allowed', async () => {
    const machine = installMachine(TWO)
    machine.getUserMedia.mockImplementationOnce(() =>
      Promise.reject(new DOMException('no', 'NotAllowedError')),
    )
    await openScanner()
    expect(document.body.querySelector('[role="alert"]')?.textContent).toBe(
      'The camera is not allowed.',
    )
    expect(getSelect()).toBeNull()
  })
})

describe('the list of cameras of a machine that lists them late or twice', () => {
  const settle = (ms = 0) => vi.advanceTimersByTimeAsync(ms)
  const open = async () => {
    scanner = mount(QrScanner, { props: { words: WORDS }, attachTo: document.body })
    await settle()
  }

  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    scanner?.unmount()
    scanner = undefined
    Reflect.deleteProperty(navigator, 'mediaDevices')
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('reads the list again when the first read lists nothing', async () => {
    const machine = installMachine([])
    await open()
    expect(getSelect()).toBeNull()
    machine.list(TWO)
    await settle(400)
    expect(getSelect()).not.toBeNull()
  })

  it('keeps the cameras it knows when a later read lists nothing', async () => {
    const machine = installMachine(TWO)
    await open()
    machine.list([])
    machine.changeDevices()
    await settle(5000)
    getSelect()?.click()
    await settle()
    expect(getRows()).toHaveLength(2)
  })

  it('reads the list again when the machine says its devices changed', async () => {
    const machine = installMachine([TWO[0] as Listing])
    await open()
    expect(getSelect()).toBeNull()
    machine.list(TWO)
    machine.changeDevices()
    await settle(1000)
    expect(getSelect()).not.toBeNull()
  })

  it('keeps the select with both cameras and the chosen one after a pick when the machine then lists one', async () => {
    const machine = installMachine(TWO)
    await open()
    getSelect()?.click()
    await settle()
    machine.list([TWO[1] as Listing])
    getRows()
      .find((row) => row.textContent?.includes('MX Brio'))
      ?.click()
    await settle(3000)
    expect(getSelect()?.textContent).toContain('MX Brio')
    getSelect()?.click()
    await settle()
    expect(getRows().map((row) => row.textContent?.trim())).toStrictEqual([
      'Integrated RGB Camera',
      'MX Brio',
    ])
  })

  it('drops a camera only when the machine says its devices changed and two reads do not list it', async () => {
    const machine = installMachine(TWO)
    await open()
    machine.list([TWO[0] as Listing])
    machine.changeDevices()
    await settle(2000)
    expect(getSelect()).toBeNull()
  })

  it('keeps a camera that only one of the two reads after a change of devices missed', async () => {
    const machine = installMachine(TWO)
    await open()
    machine.list([TWO[0] as Listing])
    machine.changeDevices()
    await settle(100)
    machine.list(TWO)
    await settle(2000)
    expect(getSelect()).not.toBeNull()
  })

  it('reads the list once more a second after the video started', async () => {
    const machine = installMachine([TWO[0] as Listing])
    await open()
    machine.list(TWO)
    await settle(1000)
    expect(getSelect()).not.toBeNull()
  })

  it('counts a camera the machine lists twice once', async () => {
    installMachine([...TWO, ...TWO])
    await open()
    getSelect()?.click()
    await settle()
    expect(getRows().map((row) => row.textContent?.trim())).toStrictEqual([
      'Integrated RGB Camera',
      'MX Brio',
    ])
  })

  it('shows the camera of the stream as the one chosen', async () => {
    installMachine(TWO)
    await open()
    expect(getSelect()?.textContent).toContain('Integrated RGB Camera')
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
    scanner = mount(QrScanner, { props: { words: WORDS }, attachTo: document.body })
    await vi.advanceTimersByTimeAsync(10 * 125)
    expect(getImageData.mock.calls.length).toBeGreaterThanOrEqual(10)
    expect(machine.getUserMedia).toHaveBeenCalledOnce()
    expect(machine.stops.get('rgb')).not.toHaveBeenCalled()
  })
})
