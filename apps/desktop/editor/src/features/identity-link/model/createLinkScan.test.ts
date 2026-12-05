import { describe, expect, it } from 'vitest'
import { createLinkScan } from './createLinkScan'

describe('createLinkScan', () => {
  it('reads the camera first', () => {
    expect(createLinkScan().phase.value).toBe('camera')
  })

  it('shows the paste field on request', () => {
    const scan = createLinkScan()
    scan.showPaste()
    expect(scan.phase.value).toBe('paste')
  })

  it('opens the camera again on a restart', () => {
    const scan = createLinkScan()
    scan.restart()
    expect(scan.attempt.value).toBe(1)
    expect(scan.phase.value).toBe('camera')
  })
})
