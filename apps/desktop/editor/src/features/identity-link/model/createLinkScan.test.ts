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

  it('shows the paste field when the check takes longer than two seconds', async () => {
    const scan = openScan(() => new Promise<boolean>(() => undefined))
    await vi.advanceTimersByTimeAsync(2000)
    expect(scan.phase.value).toBe('paste')
  })

  it('leaves no timer and keeps its phase when the form closes during the check', async () => {
    const scan = openScan(() => new Promise<boolean>(() => undefined))
    scan.dispose()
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
