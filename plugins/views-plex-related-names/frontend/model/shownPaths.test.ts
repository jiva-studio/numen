import { describe, expect, it } from 'vitest'
import { createShownPaths } from './shownPaths'

describe('createShownPaths', () => {
  it('tracks reference counts per path until the last view unmounts', () => {
    const shown = createShownPaths()

    expect(shown.has('notes/Pear.md')).toBe(false)

    const releaseFirst = shown.add('notes/Pear.md')
    expect(shown.has('notes/Pear.md')).toBe(true)
    expect(shown.has('notes/Quince.md')).toBe(false)

    const releaseSecond = shown.add('notes/Pear.md')
    expect(shown.has('notes/Pear.md')).toBe(true)

    releaseFirst()
    expect(shown.has('notes/Pear.md')).toBe(true)

    releaseSecond()
    expect(shown.has('notes/Pear.md')).toBe(false)

    releaseSecond()
    expect(shown.has('notes/Pear.md')).toBe(false)
  })
})
