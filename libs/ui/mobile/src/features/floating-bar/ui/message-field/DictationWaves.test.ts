import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { createManualClock } from '@/shared/fixtures/clock'
import DictationWaves from './DictationWaves.vue'

const HEIGHT = 40
let bars: number[] = []
let width = 0
const setTransform = vi.fn()
const beginPath = vi.fn()
const drawBar = vi.fn()
const fill = vi.fn()
let resize: (entries: readonly object[]) => void

beforeEach(() => {
  bars = []
  width = 200
  vi.clearAllMocks()
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(report: (entries: readonly object[]) => void) {
        resize = report
      }
      observe() {
        resize([{ contentRect: { width, height: HEIGHT } }])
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
      setTransform,
      clearRect: () => {
        bars = []
      },
      beginPath,
      roundRect: (x: number, y: number, width: number, height: number, radius: number) => {
        drawBar(x, y, width, height, radius)
        bars.push(height)
      },
      fill,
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

  it('draw a centred rounded bar at the device pixel ratio after the first full step', () => {
    vi.stubGlobal('devicePixelRatio', 2)
    const { waves, level, manual } = mountWaves()
    const canvas = waves.get('canvas').element
    expect(canvas.width).toBe(400)
    expect(canvas.height).toBe(80)
    expect(canvas.getContext).toHaveBeenCalledWith('2d')
    level.value = 1
    manual.advance(80)
    expect(drawBar).not.toHaveBeenCalled()
    manual.advance(20)
    expect(setTransform).toHaveBeenLastCalledWith(2, 0, 0, 2, 0, 0)
    expect(beginPath).toHaveBeenCalled()
    expect(drawBar).toHaveBeenCalledExactlyOnceWith(194.5, 8, 2.5, 24, 1.25)
    expect(fill).toHaveBeenCalled()
    waves.unmount()
  })

  it('keep a still wave in silence and scale it with the voice', async () => {
    const { waves, level } = mountWaves()
    const still = waves.get('.dictation-waves__still')
    expect(still.attributes('style')).toContain('scaleY(0.06)')
    level.value = 0.5
    await nextTick()
    expect(still.attributes('style')).toContain('scaleY(0.3)')
    waves.unmount()
  })

  it('ignore an empty resize report and stop when the canvas loses its width', () => {
    const { manual, waves } = mountWaves()
    resize([])
    expect(manual.isWaiting).toBe(true)
    resize([{ contentRect: { width: 0, height: HEIGHT } }])
    expect(manual.isWaiting).toBe(false)
    waves.unmount()
  })

  it('skip drawing when the canvas has no context', () => {
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(null)
    const { manual, waves } = mountWaves()
    manual.advance(100)
    expect(fill).not.toHaveBeenCalled()
    waves.unmount()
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
