import { effectScope, shallowRef } from 'vue'
import { describe, expect, it } from 'vitest'
import { useScrollEdges } from './useScrollEdges'

const getEdges = (scrollTop: number, scrollHeight = 300) => {
  const area = document.createElement('div')
  Object.defineProperties(area, {
    scrollTop: { value: scrollTop },
    clientHeight: { value: 100 },
    scrollHeight: { value: scrollHeight },
  })
  const scope = effectScope()
  const { edges } = scope.run(() => useScrollEdges(shallowRef(area)))!
  scope.stop()
  return edges
}

describe('the edges of a scrolled area', () => {
  it('hide content below at the top, on both sides in the middle, and above at the end', () => {
    expect(getEdges(0)).toEqual({ hasEarlier: false, hasLater: true })
    expect(getEdges(80)).toEqual({ hasEarlier: true, hasLater: true })
    expect(getEdges(200)).toEqual({ hasEarlier: true, hasLater: false })
  })

  it('hide nothing when all the content fits', () => {
    expect(getEdges(0, 100)).toEqual({ hasEarlier: false, hasLater: false })
  })
})
