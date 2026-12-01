import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useAnchorBox } from './useAnchorBox'

describe('useAnchorBox', () => {
  it('leaves box null when element is absent', () => {
    const element = ref<HTMLElement | null>(null)
    const { box, measure } = useAnchorBox(element)

    measure()

    expect(box.value).toBeNull()
  })

  it('measures the element bounding rect into a box', () => {
    const el = document.createElement('div')
    vi.spyOn(el, 'getBoundingClientRect').mockReturnValue(new DOMRect(12, 34, 150, 48))
    const element = ref<HTMLElement | null>(el)
    const { box, measure } = useAnchorBox(element)

    measure()

    expect(box.value).toStrictEqual({ x: 12, y: 34, width: 150, height: 48 })
  })
})
