/** Who draws the scroll bars: the value of the setting, and for `auto` what the platform takes. */
import { describe, expect, it } from 'vitest'
import { resolveScrollBars } from './scrollBars'

describe('resolveScrollBars', () => {
  it.each([
    ['linux', 'thin'],
    ['darwin', 'system'],
    ['windows', 'system'],
  ] as const)('takes for auto on %s the scroll bars of %s', (platform, scrollBars) => {
    expect(resolveScrollBars('auto', platform)).toBe(scrollBars)
  })

  it.each(['linux', 'darwin', 'windows'] as const)('keeps a value chosen on %s', (platform) => {
    expect(resolveScrollBars('thin', platform)).toBe('thin')
    expect(resolveScrollBars('system', platform)).toBe('system')
  })

  it('reads a value it does not know as auto', () => {
    expect(resolveScrollBars('wide', 'linux')).toBe('thin')
    expect(resolveScrollBars(undefined, 'darwin')).toBe('system')
  })
})
