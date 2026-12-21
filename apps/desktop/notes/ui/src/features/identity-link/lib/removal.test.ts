import { describe, expect, it } from 'vitest'
import type { DeviceInfo } from '@/entities/identity'
import { WORDS as words } from '../words'
import { getRemovalText, isRemoving } from './removal'

const DEVICE: DeviceInfo = {
  name: 'Laptop',
  addedAt: '2026-01-02T00:00:00Z',
  fingerprint: 'aaaa',
  isThis: false,
  isRevoked: false,
  removal: 'none',
  removalDetail: '',
  removedBy: '',
  removedAt: '',
  isAddedWithWords: false,
}

describe('removal', () => {
  it('returns no text and no removal for a device without a removal', () => {
    expect(getRemovalText(DEVICE)).toBe('')
    expect(isRemoving(DEVICE)).toBe(false)
  })

  it('returns the reason of a failed removal and allows a new one', () => {
    const failed: DeviceInfo = { ...DEVICE, removal: 'failed', removalDetail: 'offline' }
    expect(getRemovalText(failed)).toBe(words.deviceRemovalFailed('offline'))
    expect(isRemoving(failed)).toBe(false)
  })

  it('marks a signed-out device as removing', () => {
    const signedOut: DeviceInfo = { ...DEVICE, removal: 'signedOut' }
    expect(getRemovalText(signedOut)).toBe(words.deviceSignedOut)
    expect(isRemoving(signedOut)).toBe(true)
  })
})
