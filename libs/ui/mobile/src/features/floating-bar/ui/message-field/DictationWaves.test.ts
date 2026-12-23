import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { createManualClock } from '@/shared/fixtures/clock'
import DictationWaves from './DictationWaves.vue'

const HEIGHT = 40
let bars: number[] = []
let width = 0

beforeEach(() => {
  bars = []
  width = 200
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly report: (entries: readonly object[]) => void) {}
      observe() {
        this.report([{ contentRect: { width, height: HEIGHT } }])
      }
      disconnect() {
        return undefined
      }
    },
  )
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (
    this: HTMLCanvasElement,
  ) {
    return {
      canvas: this,
      setTransform: () => undefined,
      clearRect: () => {
        bars = []
      },
      beginPath: () => undefined,
      roundRect: (_x: number, _y: number, _width: number, height: number) => bars.push(height),
      fill: () => undefined,
    } as never
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const mountWaves = () => {
  const level = ref(0)
  const manual = createManualClock()
  const waves = mount(DictationWaves, {
    props: { getLevel: () => level.value, clock: manual.clock },
  })
  return { level, manual, waves }
}

describe('the waves next to the button', () => {
  it('lie flat in silence, rise with the voice and lie flat again after it', () => {
    const { level, manual } = mountWaves()
    manual.advance(1000)
    expect(bars.length).toBeGreaterThan(5)
    const flat = Math.max(...bars)
    expect(flat).toBeLessThan(HEIGHT / 4)

    level.value = 1
    manual.advance(300)
    expect(bars[0]).toBeGreaterThan(flat * 2)

    level.value = 0
    manual.advance(300)
    expect(bars[0]).toBeLessThanOrEqual(flat)
  })

  it('run no frames where reduced motion hides the moving waves', () => {
    width = 0
    const { manual } = mountWaves()
    expect(manual.isWaiting).toBe(false)
  })

  it('run no frames after they are removed', () => {
    const { manual, waves } = mountWaves()
    expect(manual.isWaiting).toBe(true)
    waves.unmount()
    expect(manual.isWaiting).toBe(false)
  })

  it('are hidden from a screen reader', () => {
    expect(mountWaves().waves.attributes('aria-hidden')).toBe('true')
  })
})
