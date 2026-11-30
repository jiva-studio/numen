import { describe, expect, it } from 'vitest'
import { pickNightly, type Release } from './installed-app.js'

const release = (tag: string, prerelease: boolean): Release => ({ tag_name: tag, prerelease, assets: [] })

describe('pickNightly', () => {
  it('takes the newest nightly and skips a stable release', () => {
    const releases = [release('v1.0.0', false), release('v1.1.0-nightly.5', true), release('v1.1.0-nightly.4', true)]
    expect(pickNightly(releases)?.tag_name).toBe('v1.1.0-nightly.5')
  })

  it('finds nothing when no release is a nightly', () => {
    expect(pickNightly([release('v1.0.0', false), release('v1.0.1-beta.1', true)])).toBeUndefined()
  })
})
