import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createLinkScan } from './createLinkScan'

const openScan = (findCamera: () => Promise<boolean>) => {
  const scan = createLinkScan(findCamera)
  scan.open()
  return scan
}

describe('createLinkScan', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('shows the camera when one is found', async () => {
    const scan = openScan(() => Promise.resolve(true))
    await vi.advanceTimersByTimeAsync(0)
    expect(scan.phase.value).toBe('camera')
  })

  it('says that the machine has no camera instead of showing the paste field', async () => {
    const scan = openScan(() => Promise.resolve(false))
    await vi.advanceTimersByTimeAsync(0)
    expect(scan.phase.value).toBe('missing')
  })

  it('says that the machine has no camera when the check fails', async () => {
    const scan = openScan(() => Promise.reject(new Error('no devices')))
    await vi.advanceTimersByTimeAsync(0)
    expect(scan.phase.value).toBe('missing')
  })

  it('keeps checking while the system has not answered', async () => {
    const scan = openScan(() => new Promise<boolean>(() => undefined))
    await vi.advanceTimersByTimeAsync(10_000)
    expect(scan.phase.value).toBe('checking')
  })

  it('keeps the paste field the person asked for when the check answers later', async () => {
    let answer: (isFound: boolean) => void = () => undefined
    const scan = openScan(() => new Promise<boolean>((resolve) => (answer = resolve)))
    scan.showPaste()
    answer(true)
    await vi.advanceTimersByTimeAsync(0)
    expect(scan.phase.value).toBe('paste')
  })

  it('leaves no timer and keeps its phase when the form closes during the check', async () => {
    let answer: (isFound: boolean) => void = () => undefined
    const scan = openScan(() => new Promise<boolean>((resolve) => (answer = resolve)))
    scan.dispose()
    answer(true)
    await vi.advanceTimersByTimeAsync(0)
    expect(vi.getTimerCount()).toBe(0)
    expect(scan.phase.value).toBe('checking')
  })

  it('shows the paste field on request when a camera is found', async () => {
    const scan = openScan(() => Promise.resolve(true))
    await vi.advanceTimersByTimeAsync(0)
    scan.showPaste()
    expect(scan.phase.value).toBe('paste')
  })
})
