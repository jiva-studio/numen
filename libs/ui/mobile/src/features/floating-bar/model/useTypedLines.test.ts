import { effectScope, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import type { PreviewPart } from '../lib/preview'
import { useTypedLines } from './useTypedLines'

const LINE_HEIGHT = 20

/** A letter on each of the lines, which starts to appear after the given time. */
function createLines(starts: readonly number[]) {
  const element = document.body.appendChild(document.createElement('div'))
  const startedAt = performance.now()
  element.style.lineHeight = `${LINE_HEIGHT}px`
  const parts: PreviewPart[] = starts.map((delay, line) => {
    const part = document.createElement('span')
    const letter = document.createElement('span')
    Object.defineProperties(letter, {
      offsetTop: { value: line * LINE_HEIGHT },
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
    document.body.replaceChildren()
  })

  const showLines = async (starts: readonly number[]) => {
    const { element, parts } = createLines(starts)
    const { timer, fire } = createManualTimer()
    const heights: (number | undefined)[] = []
    const scope = effectScope()
    scope.run(() =>
      useTypedLines(ref(element), {
        getParts: () => parts,
        isWide: () => true,
        timer,
        grow: (height) => heights.push(height),
      }),
    )
    await nextTick()
    return { heights, fire, stop: () => scope.stop() }
  }

  it('gives a line its room when its first letter is about to appear', async () => {
    const { heights, fire, stop } = await showLines([10, 200, 400])
    expect(heights).toEqual([20])

    vi.advanceTimersByTime(140)
    fire()
    expect(heights).toEqual([20, 40])

    vi.advanceTimersByTime(200)
    fire()
    expect(heights).toEqual([20, 40, undefined])
    stop()
  })

  it('gives every line that is due its room at once after the page was busy', async () => {
    const { heights, fire, stop } = await showLines([10, 200, 400, 900])

    vi.advanceTimersByTime(500)
    fire()

    expect(heights).toEqual([20, 60])
    stop()
  })
})
