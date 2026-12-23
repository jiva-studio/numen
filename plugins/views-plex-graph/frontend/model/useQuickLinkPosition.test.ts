/** The quick link popover stays in the visible part of its container while the sizes around it change. */
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, useTemplateRef } from 'vue'
import { useQuickLinkPosition } from './useQuickLinkPosition'

const FRAME = { width: 200, height: 40 }

const createRect = (rect: { left: number; top: number; width: number; height: number }) =>
  rect as DOMRect

class Viewport extends EventTarget {
  offsetLeft = 0
  offsetTop = 0
  width = 400
  height = 800
}

let container: HTMLElement
let containerHeight: number
let viewport: Viewport
let resizeCallbacks: (() => void)[]

beforeEach(() => {
  containerHeight = 800
  container = document.body.appendChild(document.createElement('div'))
  container.getBoundingClientRect = () => 
    createRect({ left: 0, top: 0, width: 400, height: containerHeight })
  viewport = new Viewport()
  vi.stubGlobal('visualViewport', viewport)
  resizeCallbacks = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: () => void) {
        resizeCallbacks.push(callback)
      }
      observe = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  container.remove()
  vi.unstubAllGlobals()
})

const mountAt = (at: { x: number; y: number }) =>
  mount(
    defineComponent({
      props: { at: { type: Object as () => { x: number; y: number }, required: true } },
      setup(props) {
        const popover = useTemplateRef<HTMLElement>('popover')
        const frame = useTemplateRef<HTMLElement>('frame')
        const position = useQuickLinkPosition({
          popover,
          getFrame: () => frame.value ?? undefined,
          getAnchor: () => props.at,
        })
        const setUpPopover = (element: HTMLElement) => {
          Object.defineProperty(element, 'offsetParent', { value: container })
          element.getBoundingClientRect = () => 
            createRect({ left: position.value.x, top: position.value.y, width: 0, height: 0 })
        }
        const setUpFrame = (element: HTMLElement) => {
          element.getBoundingClientRect = () =>
            createRect({ left: position.value.x - 100, top: position.value.y - 20, ...FRAME })
        }
        return () =>
          h(
            'div',
            { ref: 'popover', onVnodeBeforeMount: ({ el }) => setUpPopover(el as HTMLElement) },
            [
              h(
                'div',
                { ref: 'frame', onVnodeBeforeMount: ({ el }) => setUpFrame(el as HTMLElement) },
                `${position.value.x} ${position.value.y}`,
              ),
            ],
          )
      },
    }),
    { props: { at }, attachTo: container },
  )

const getPlace = async (wrapper: ReturnType<typeof mountAt>) => {
  await nextTick()
  return wrapper.text()
}

describe('useQuickLinkPosition', () => {
  it('stays at a point where the frame is visible', async () => {
    expect(await getPlace(mountAt({ x: 200, y: 600 }))).toBe('200 600')
  })

  it('moves into the container from its edges', async () => {
    expect(await getPlace(mountAt({ x: 390, y: 795 }))).toBe('300 780')
  })

  it('follows a container that becomes shorter and returns when it grows back', async () => {
    const wrapper = mountAt({ x: 200, y: 600 })
    containerHeight = 500
    for (const run of resizeCallbacks) run()
    expect(await getPlace(wrapper)).toBe('200 480')

    containerHeight = 800
    for (const run of resizeCallbacks) run()
    expect(await getPlace(wrapper)).toBe('200 600')
  })

  it('stays above what covers the foot of the visual viewport', async () => {
    const wrapper = mountAt({ x: 200, y: 600 })
    viewport.height = 450
    viewport.dispatchEvent(new Event('resize'))
    expect(await getPlace(wrapper)).toBe('200 430')
  })

  it('stays above the room the host keeps for floating controls', async () => {
    container.style.setProperty('--numen-float-above', '90px')
    expect(await getPlace(mountAt({ x: 200, y: 780 }))).toBe('200 690')
  })

  it('follows its point', async () => {
    const wrapper = mountAt({ x: 200, y: 600 })
    await wrapper.setProps({ at: { x: 150, y: 300 } })
    expect(await getPlace(wrapper)).toBe('150 300')
  })

  it('stops following the viewport when it is unmounted', () => {
    const wrapper = mountAt({ x: 200, y: 600 })
    const removeListener = vi.spyOn(viewport, 'removeEventListener')
    wrapper.unmount()
    expect(removeListener.mock.calls.map(([type]) => type)).toEqual(['resize', 'scroll'])
  })
})
