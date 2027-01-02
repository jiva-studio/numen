import { describe, expect, it } from 'vitest'
import { useClearedText, type TextLook } from './useClearedText'

const look: TextLook = {
  text: 'peas',
  scrollTop: 12,
  edges: { hasEarlier: true, hasLater: false },
  isOverRow: false,
  place: { left: 8, top: 4, width: 200, height: 40 },
}

describe('the text fading out after Clear', () => {
  it('keeps the text only while both its box and its position are available', () => {
    const box = document.createElement('div')
    const missingBox = useClearedText(
      () => null,
      () => look,
    )
    const missingLook = useClearedText(
      () => box,
      () => undefined,
    )
    missingBox.keepText()
    missingLook.keepText()
    expect(missingBox.cleared.value).toBeNull()
    expect(missingLook.cleared.value).toBeNull()
  })
})
