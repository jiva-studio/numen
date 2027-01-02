import { effectScope, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import type { PreviewPart } from '../lib/preview'
import { useTypedLines } from './useTypedLines'

const LINE_HEIGHT = 20

function createLines(starts: readonly number[]) {
  const element = document.body.appendChild(document.createElement('div'))
  const startedAt = performance.now()
  element.style.lineHeight = `${LINE_HEIGHT}px`
  const parts: PreviewPart[] = starts.map((delay, line) => {
    const part = document.createElement('span')
    const letter = document.createElement('span')
    Object.defineProperties(letter, {
      offsetTop: { value: line * LINE_HEIGHT, configurable: true },
      offsetHeight: { value: LINE_HEIGHT },
    })
    part.append(letter)
    element.append(part)
    const id = line + 1
    const drawn = { id, text: 'a', createdAt: startedAt, delay }
    return { key: `word-${id}`, id, letters: [drawn], isRevised: false }
  })
  return { element, parts }
}

describe('useTypedLines', () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ['performance'] }))
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.body.replaceChildren()
  })

  const showLines = async ({ element, parts }: ReturnType<typeof createLines>) => {
    const manual = createManualTimer()
    const timer = { ...manual.timer, start: vi.fn(manual.timer.start) }
    const isWide = ref(false)
    const heights: (number | undefined)[] = []
    const scope = effectScope()
    scope.run(() =>
      useTypedLines(ref(element), {
        getParts: () => parts,
        isWide: () => isWide.value,
        timer,
        grow: (height) => heights.push(height),
      }),
    )
    await nextTick()
    return { heights, manual, timer, isWide, fire: manual.fire, stop: () => scope.stop() }
  }

  it('gives a line its room when its first letter is about to appear', async () => {
    const { heights, fire, stop, timer } = await showLines(createLines([10, 200, 400]))
    expect(timer.start).toHaveBeenCalledWith(expect.any(Function), 140)
    expect(heights).toEqual([20])

    vi.advanceTimersByTime(140)
    fire()
    expect(heights).toEqual([20, 40])

    vi.advanceTimersByTime(200)
    fire()
    expect(heights).toEqual([20, 40, undefined])
    stop()
  })

  it('reserves the first line even when all its letters still wait', async () => {
    const { heights, stop } = await showLines(createLines([100, 200]))
    expect(heights).toEqual([20])
    stop()
  })

  it('counts only lines with letters yet to start', async () => {
    const { heights, stop } = await showLines(createLines([0, 100, 200]))
    expect(heights).toEqual([40])
    stop()
  })

  it('reserves a line once when more letters on it are waiting', async () => {
    const lines = createLines([20, 200, 300])
    const second = lines.element.querySelectorAll('span > span')[1]!
    Object.defineProperty(second, 'offsetTop', { value: 0 })
    const { heights, timer, stop } = await showLines(lines)
    expect(heights).toEqual([20])
    expect(timer.start).toHaveBeenCalledWith(expect.any(Function), 240)
    stop()
  })

  it('waits for a positive line height before measuring', async () => {
    const lines = createLines([20, 200])
    lines.element.style.lineHeight = '0px'
    const { heights, manual, stop } = await showLines(lines)
    expect(heights).toEqual([undefined])
    expect(manual.isWaiting).toBe(false)
    stop()
  })

  it('ignores letters with no element and still text with no delay', async () => {
    const lines = createLines([20, 200, 400])
    lines.element.lastElementChild?.remove()
    const part = lines.parts[0]!
    lines.parts[0] = {
      ...part,
      letters: [{ ...part.letters[0]!, createdAt: 20, delay: undefined }],
    }
    const { heights, manual, stop } = await showLines(lines)
    expect(heights).toEqual([undefined])
    expect(manual.isWaiting).toBe(false)
    stop()
  })

  it('cancels the previous line timer on reflow and the last one on disposal', async () => {
    const lines = createLines([10, 200, 400])
    const { heights, isWide, manual, stop } = await showLines(lines)
    isWide.value = true
    await nextTick()
    vi.advanceTimersByTime(140)
    manual.fire()
    expect(heights).toEqual([20, 20, 40])
    expect(manual.isWaiting).toBe(true)
    stop()
    expect(manual.isWaiting).toBe(false)
  })

  it('starts each animation at the arrival of its letter, even after a late first paint', async () => {
    const lines = createLines([10, 200])
    const target = lines.element.querySelector('span > span')
    class KeyframeEffect {
      constructor(readonly target: Element | null) {}
    }
    vi.stubGlobal('KeyframeEffect', KeyframeEffect)
    const animation = { effect: new KeyframeEffect(target), startTime: 50 }
    const other = { effect: new KeyframeEffect(lines.element), startTime: 50 }
    const getAnimations = vi.fn(() => [animation, other])
    Object.defineProperty(lines.element, 'getAnimations', { value: getAnimations })
    const { stop } = await showLines(lines)
    expect(getAnimations).toHaveBeenCalledWith({ subtree: true })
    expect(animation.startTime).toBe(lines.parts[0]!.letters[0]!.createdAt)
    expect(other.startTime).toBe(50)
    stop()
  })

  it('gives every line that is due its room at once after the page was busy', async () => {
    const { heights, fire, stop } = await showLines(createLines([10, 200, 400, 900]))

    vi.advanceTimersByTime(500)
    fire()

    expect(heights).toEqual([20, 60])
    stop()
  })
})
