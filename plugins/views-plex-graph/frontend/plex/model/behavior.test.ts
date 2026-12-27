/**
 * How a plex offers to reach out from a node and to open it, for a mouse and for a touch.
 */
import { describe, expect, it } from 'vitest'
import { getInputStrategies } from './behavior'
import { byHandle } from './interaction/reachStrategy'
import { byDoubleClick } from './interaction/destination'

describe('the input strategies a plex takes for a pointer', () => {
  it('offers the handle and the second click to a mouse', () => {
    expect(getInputStrategies(false)).toEqual({ reaching: byHandle, showing: byDoubleClick })
  })

  it('offers a rest and two taps to a touch, with no handle', () => {
    const { reaching, showing } = getInputStrategies(true)
    expect(reaching.hasHandle).toBe(false)
    expect(showing.isDoubleClick).toBe(false)
  })
})
