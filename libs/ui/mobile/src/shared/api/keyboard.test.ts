import { afterEach, describe, expect, it, vi } from 'vitest'
import { browserKeyboard } from './keyboard'

const createViewport = () => Object.assign(new EventTarget(), { height: 480, offsetTop: 20 })

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the keyboard of the browser', () => {
  it('covers the foot of the page below the visual viewport', () => {
    vi.stubGlobal('innerHeight', 800)
    vi.stubGlobal('visualViewport', createViewport())
    expect(browserKeyboard.getInset()).toBe(300)
  })

  it('covers nothing without a visual viewport', () => {
    vi.stubGlobal('visualViewport', undefined)
    expect(browserKeyboard.getInset()).toBe(0)
  })

  it('calls the watcher on each resize and scroll of the visual viewport until the watch stops', () => {
    const viewport = createViewport()
    vi.stubGlobal('visualViewport', viewport)
    const run = vi.fn()
    const stop = browserKeyboard.watch(run)
    viewport.dispatchEvent(new Event('resize'))
    viewport.dispatchEvent(new Event('scroll'))
    expect(run).toHaveBeenCalledTimes(2)
    stop()
    viewport.dispatchEvent(new Event('resize'))
    viewport.dispatchEvent(new Event('scroll'))
    expect(run).toHaveBeenCalledTimes(2)
  })

  it('gives a watch that can be stopped without a visual viewport', () => {
    vi.stubGlobal('visualViewport', undefined)
    const stop = browserKeyboard.watch(vi.fn())
    expect(() => stop()).not.toThrow()
  })
})
