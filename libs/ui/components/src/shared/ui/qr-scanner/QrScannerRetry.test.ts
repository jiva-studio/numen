/** A machine that says it has no camera is asked again before the scanner says so, since it may not be ready yet. */
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

const NOT_FOUND = new DOMException('no device', 'NotFoundError')

const installMachine = (answer: () => Promise<MediaStream>) => {
  const getUserMedia = vi.fn(answer)
  Object.defineProperty(navigator, 'mediaDevices', {
    value: Object.assign(new EventTarget(), { getUserMedia }),
    configurable: true,
  })
  return getUserMedia
}

const stream = (): MediaStream => {
  const track = { stop: vi.fn(), getSettings: () => ({}) }
  return { getTracks: () => [track], getVideoTracks: () => [track] } as unknown as MediaStream
}

let scanner: VueWrapper | undefined

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue(undefined)
})

afterEach(() => {
  scanner?.unmount()
  scanner = undefined
  Reflect.deleteProperty(navigator, 'mediaDevices')
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('a QR scanner on a machine that has no camera yet', () => {
  it('opens the camera that shows up on a later try without saying it was missing', async () => {
    let isReady = false
    installMachine(() => (isReady ? Promise.resolve(stream()) : Promise.reject(NOT_FOUND)))
    scanner = mount(QrScanner, { props: { words: WORDS } })
    await vi.advanceTimersByTimeAsync(0)
    expect(scanner.find('[role="alert"]').exists()).toBe(false)
    expect(scanner.find('[role="status"]').exists()).toBe(true)

    isReady = true
    await vi.advanceTimersByTimeAsync(1500)
    expect(scanner.find('[role="alert"]').exists()).toBe(false)
    expect(scanner.find('[role="status"]').exists()).toBe(false)
    expect(scanner.emitted('unavailable')).toBeUndefined()
  })

  it('says no camera was found once every try has failed', async () => {
    const getUserMedia = installMachine(() => Promise.reject(NOT_FOUND))
    scanner = mount(QrScanner, { props: { words: WORDS } })
    await vi.advanceTimersByTimeAsync(2900)
    expect(scanner.find('[role="alert"]').exists()).toBe(false)

    await vi.advanceTimersByTimeAsync(200)
    expect(scanner.get('[role="alert"]').text()).toBe('No camera found.')
    expect(scanner.emitted('unavailable')).toStrictEqual([['No camera found.']])
    const asked = getUserMedia.mock.calls.length

    await vi.advanceTimersByTimeAsync(10_000)
    expect(getUserMedia).toHaveBeenCalledTimes(asked)
  })

  it('does not ask again when the camera is not allowed', async () => {
    const getUserMedia = installMachine(() =>
      Promise.reject(new DOMException('no', 'NotAllowedError')),
    )
    scanner = mount(QrScanner, { props: { words: WORDS } })
    await vi.advanceTimersByTimeAsync(5000)
    expect(getUserMedia).toHaveBeenCalledTimes(1)
    expect(scanner.get('[role="alert"]').text()).toBe('The camera is not allowed.')
  })

  it('does not ask again after the scanner unmounts', async () => {
    const getUserMedia = installMachine(() => Promise.reject(NOT_FOUND))
    scanner = mount(QrScanner, { props: { words: WORDS } })
    await vi.advanceTimersByTimeAsync(0)
    const asked = getUserMedia.mock.calls.length
    scanner.unmount()
    scanner = undefined
    await vi.advanceTimersByTimeAsync(5000)
    expect(getUserMedia).toHaveBeenCalledTimes(asked)
  })
})
