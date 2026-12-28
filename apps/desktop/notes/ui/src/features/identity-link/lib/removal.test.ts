import { describe, expect, it } from 'vitest'
import type { DeviceInfo } from '@/entities/identity'
import { t } from '@/shared/lib/t'
import { getRemovalText, isRemoving } from './removal'

const DEVICE: DeviceInfo = {
  name: 'Laptop',
  addedAt: '2026-01-02T00:00:00Z',
  fingerprint: 'aaaa',
  isThis: false,
  isRevoked: false,
  removal: 'none',
  removalDetail: '',
  isAddedWithWords: false,
}

describe('removal', () => {
  it('returns no text and no removal for a device without a removal', () => {
    expect(getRemovalText(DEVICE)).toBe('')
    expect(isRemoving(DEVICE)).toBe(false)
  })

  it('puts no line under a row whose removal failed or is under way', () => {
    for (const removal of ['failed', 'pending'] as const) {
      expect(getRemovalText({ ...DEVICE, removal, removalDetail: 'offline' })).toBe('')
    }
    expect(isRemoving({ ...DEVICE, removal: 'failed' })).toBe(false)
  })

  it('marks a signed-out device as removing', () => {
    const signedOut: DeviceInfo = { ...DEVICE, removal: 'signedOut' }
    expect(getRemovalText(signedOut)).toBe(t('devices.signedOut'))
    expect(isRemoving(signedOut)).toBe(true)
  })
})
