import { describe, expect, it } from 'vitest'
import { openSelect } from './openSelect'

describe('openSelect', () => {
  it('ignores null or undefined and focuses and dispatches ArrowDown on an element', () => {
    expect(() => openSelect(null)).not.toThrow()
    expect(() => openSelect(undefined)).not.toThrow()

    const button = document.createElement('button')
    document.body.append(button)
    const events: KeyboardEvent[] = []
    button.addEventListener('keydown', (event) => events.push(event))

    openSelect(button)

    expect(document.activeElement).toBe(button)
    expect(events).toHaveLength(1)
    expect(events[0]?.key).toBe('ArrowDown')
    expect(events[0]?.bubbles).toBe(true)
    expect(events[0]?.cancelable).toBe(true)
    button.remove()
  })
})
