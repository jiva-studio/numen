import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import { createManualKeyboard } from '@/shared/fixtures/keyboard'
import { useKeyboardInset } from './useKeyboardInset'

describe('useKeyboardInset', () => {
  it('reads the keyboard at the start', () => {
    const keyboard = createManualKeyboard(120)
    const scope = effectScope()
    const inset = scope.run(() => useKeyboardInset(keyboard.keyboard))
    expect(inset?.value).toBe(120)
    scope.stop()
  })

  it('follows the keyboard as it rises and falls', () => {
    const keyboard = createManualKeyboard()
    const scope = effectScope()
    const inset = scope.run(() => useKeyboardInset(keyboard.keyboard))
    keyboard.raise(300)
    expect(inset?.value).toBe(300)
    keyboard.raise(0)
    expect(inset?.value).toBe(0)
    scope.stop()
  })

  it('stops watching when the scope ends', () => {
    const keyboard = createManualKeyboard()
    const scope = effectScope()
    scope.run(() => useKeyboardInset(keyboard.keyboard))
    expect(keyboard.isWatched()).toBe(true)
    scope.stop()
    expect(keyboard.isWatched()).toBe(false)
  })
})
