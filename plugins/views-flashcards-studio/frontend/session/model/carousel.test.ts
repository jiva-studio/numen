/**
 * The strip of three panels: where it stops, what a pointer and a wheel do to it,
 * and what a key-initiated move does to both.
 *
 * jsdom performs no layout, so the strip is given fixed widths: a
 * panel on either side of a card as wide as the window, with the card at 220 and
 * the strip ending at 440.
 */
import { mount } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, nextTick, ref, shallowRef } from 'vue'
import type { Ref } from 'vue'

import { useCarouselStrip } from './carousel'
import type { PanelPlace } from './carousel'

const mounted: VueWrapper[] = []

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  for (const one of mounted.splice(0)) one.unmount()
  vi.useRealTimers()
})

const press = (more: { button?: number; clientX?: number; pointerId?: number } = {}) => {
  const event = new MouseEvent('pointerdown', {
    button: more.button ?? 0,
    clientX: more.clientX ?? 0,
  })
  Object.defineProperty(event, 'pointerId', { value: more.pointerId ?? 1 })
  return event as PointerEvent
}

const createStrip = (
  initialPlace: PanelPlace = 'here',
  more: { hasCard?: boolean; owner?: Ref<PanelPlace> } = {},
) => {
  const window_ = document.createElement('div')
  Object.defineProperty(window_, 'scrollWidth', { value: 1040 })
  Object.defineProperty(window_, 'clientWidth', { value: 600 })
  const moves: number[] = []
  let scrollLeftValue = 0
  Object.defineProperty(window_, 'scrollLeft', {
    get: () => scrollLeftValue,
    set: (to: number) => {
      scrollLeftValue = to
      moves.push(to)
    },
  })
  const capture = vi.fn()
  window_.setPointerCapture = capture

  const card = document.createElement('div')
  Object.defineProperty(card, 'offsetLeft', { value: 220, configurable: true })

  const windowRef = shallowRef<HTMLElement | null>(window_)
  const middleRef = shallowRef<HTMLElement | null>(more.hasCard === false ? null : card)
  const displayedItems = more.owner ?? ref<PanelPlace>(initialPlace)
  const errors: unknown[] = []

  let target: ReturnType<typeof useCarouselStrip> | null = null
  const one = mount(
    defineComponent({
      setup() {
        target = useCarouselStrip({
          window: windowRef,
          middle: middleRef,
          currentPlace: displayedItems,
        })
        return () => null
      },
    }),
    { global: { config: { errorHandler: (why) => errors.push(why) } } },
  )
  mounted.push(one)
  if (!target) throw new Error('the strip was not set up')
  const strip: ReturnType<typeof useCarouselStrip> = target

  /** Sets the strip's scroll position as a wheel would, and notifies the strip. */
  const scrollTo = (to: number) => {
    window_.scrollLeft = to
    strip.onScroll()
  }

  /** The owner moving the strip, as a key does. */
  const moveTo = async (where: PanelPlace) => {
    displayedItems.value = where
    await nextTick()
  }

  /** The strip taken off the screen, as the window closing takes it. */
  const removeStrip = () => {
    mounted.splice(mounted.indexOf(one), 1)
    one.unmount()
  }

  return {
    ...strip,
    removeStrip,
    window_,
    card,
    windowRef,
    currentPlace: displayedItems,
    moves,
    capture,
    errors,
    scrollTo,
    moveTo,
  }
}

describe('where the strip remains', () => {
  // A window opening on a card puts the card there: one seen sliding into place
  // looks like it is leaving.
  it('is put on its stop as it opens, in one move', () => {
    const { window_, moves } = createStrip('after')

    expect(window_.scrollLeft).toBe(440)
    expect(moves).toEqual([440])
  })

  it('remains every stop at the start while there is no card to read them off', () => {
    const { window_, currentPlace, errors, scrollTo } = createStrip('after', { hasCard: false })
    expect(window_.scrollLeft).toBe(0)

    scrollTo(300)

    expect(currentPlace.value).toBe('before')
    expect(errors).toEqual([])
  })

  it('reads the stop from the current offset of the card', async () => {
    const { window_, card, moveTo } = createStrip('before')
    Object.defineProperty(card, 'offsetLeft', { value: 300 })

    await moveTo('here')

    expect(window_.scrollLeft).toBe(300)
  })

  it('takes the earlier of two stops it remains exactly between', () => {
    const { currentPlace, scrollTo } = createStrip('here')
    scrollTo(330)
    expect(currentPlace.value).toBe('here')
  })
})

describe('a move requested for', () => {
  it('drops the settling a wheel left pending', async () => {
    const { window_, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    scrollTo(300)
    await moveTo('before')
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(0)
  })

  it('cancels the pending settling when the strip is already at the new stop', async () => {
    const { window_, scrollTo, moveTo } = createStrip('here')

    scrollTo(300)
    window_.scrollLeft = 440
    await moveTo('after')
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(440)
  })

  // A move that moves nothing never arrives, and a pixel off is standing there.
  it('leaves a strip standing within a pixel of its stop where it is', () => {
    const { window_, scrollTo } = createStrip('here')

    scrollTo(221)
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(221)
  })

  it('says nothing of where it passes through while the later of two moves is on its way', async () => {
    const { currentPlace, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    vi.advanceTimersByTime(500)
    await moveTo('before')
    vi.advanceTimersByTime(200)
    scrollTo(400)

    expect(currentPlace.value).toBe('before')
  })

  it('receives a wheel as soon as the move has arrived', async () => {
    const { currentPlace, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    scrollTo(439)
    vi.advanceTimersByTime(100)
    scrollTo(200)

    expect(currentPlace.value).toBe('here')
  })

  // A move that never arrives is over when its time is up.
  it('receives a wheel once the move has had its time, arrived or not', async () => {
    const { currentPlace, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    vi.advanceTimersByTime(700)
    scrollTo(200)

    expect(currentPlace.value).toBe('here')
  })

  it('leaves the time of a move that arrived running out on no later move', async () => {
    const { currentPlace, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    vi.advanceTimersByTime(100)
    scrollTo(440)
    vi.advanceTimersByTime(100)
    await moveTo('before')
    vi.advanceTimersByTime(450)
    scrollTo(400)

    expect(currentPlace.value).toBe('before')
  })

  it('does not move the strip anywhere while a hand is on it', async () => {
    const { window_, onPointerDown, moveTo } = createStrip('here')

    onPointerDown(press({ clientX: 500 }))
    await moveTo('after')

    expect(window_.scrollLeft).toBe(220)
  })
})

describe('a resize', () => {
  it('remains the strip on its stop, and no settling left pending takes it off', async () => {
    const { window_, onPointerDown, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    scrollTo(300)
    onPointerDown(press({ clientX: 500 }))
    await moveTo('before')
    window.dispatchEvent(new Event('resize'))
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(0)
  })

  it('leaves no earlier move still running out its time', async () => {
    const { currentPlace, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    vi.advanceTimersByTime(100)
    window.dispatchEvent(new Event('resize'))
    vi.advanceTimersByTime(100)
    await moveTo('before')
    vi.advanceTimersByTime(450)
    scrollTo(400)

    expect(currentPlace.value).toBe('before')
  })
})

describe('a wheel', () => {
  it('waits for the strip to stop before it settles it', () => {
    const { window_, scrollTo } = createStrip('here')

    scrollTo(260)
    vi.advanceTimersByTime(100)
    scrollTo(300)
    vi.advanceTimersByTime(60)
    expect(window_.scrollLeft).toBe(300)

    vi.advanceTimersByTime(100)
    expect(window_.scrollLeft).toBe(220)
  })

  it('takes the strip the rest of the way to the stop it was turned towards', async () => {
    const { window_, currentPlace, scrollTo } = createStrip('here')

    scrollTo(380)
    await nextTick()
    expect(currentPlace.value).toBe('after')
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(440)
  })

  it('settles the strip on the stop it is being taken to', async () => {
    const { window_, scrollTo, moveTo } = createStrip('here')

    await moveTo('after')
    scrollTo(300)
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(440)
  })

  it('is taken back off a stop the owner did not accept', async () => {
    const owner = computed<PanelPlace>({ get: (): PanelPlace => 'here', set: () => undefined })
    const { window_, scrollTo } = createStrip('here', { owner })

    scrollTo(380)
    await nextTick()
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(220)
  })
})

describe('a hand', () => {
  it('keeps hold of the pointer that took the strip', () => {
    const { capture, onPointerDown } = createStrip('here')
    onPointerDown(press({ pointerId: 7 }))
    expect(capture).toHaveBeenCalledWith(7)
  })

  // A strip holding the pointer would take the click of the control it went down on.
  it('leaves a press on a control in a panel to the control', () => {
    const { window_, capture, taking, onPointerDown } = createStrip('here')
    const send = document.createElement('button')
    window_.append(send)
    const event = press({ clientX: 500 })
    Object.defineProperty(event, 'target', { value: send })

    onPointerDown(event)

    expect(taking.value).toBe(false)
    expect(capture).not.toHaveBeenCalled()
  })

  it('takes the strip with the main button alone', () => {
    const { window_, capture, taking, onPointerDown, onPointerMove } = createStrip('here')

    onPointerDown(press({ button: 2, clientX: 500 }))
    onPointerMove(press({ clientX: 380 }))

    expect(taking.value).toBe(false)
    expect(capture).not.toHaveBeenCalled()
    expect(window_.scrollLeft).toBe(220)
  })

  it('is not settled while the hand is still on it', () => {
    const { window_, onPointerDown, onPointerMove, onScroll } = createStrip('here')

    onPointerDown(press({ clientX: 500 }))
    onPointerMove(press({ clientX: 380 }))
    onScroll()
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(340)
  })

  // A move that moves nothing never arrives, and would leave the strip deaf until its time was up.
  it('leaves the strip listening to a wheel after a press that moved it nowhere', async () => {
    const { currentPlace, taking, onPointerDown, letGo, scrollTo } = createStrip('here')

    onPointerDown(press({ clientX: 500 }))
    expect(taking.value).toBe(true)
    await letGo()
    expect(taking.value).toBe(false)
    scrollTo(380)

    expect(currentPlace.value).toBe('after')
  })

  it('settles the strip back where it started when released short of the next stop', async () => {
    const { window_, currentPlace, onPointerDown, onPointerMove, letGo } = createStrip('here')

    onPointerDown(press({ clientX: 500 }))
    onPointerMove(press({ clientX: 440 }))
    await letGo()

    expect(window_.scrollLeft).toBe(220)
    expect(currentPlace.value).toBe('here')
  })

  it('settles nothing when it arrives off a strip it never went down on', async () => {
    const { window_, scrollTo, letGo } = createStrip('here')

    scrollTo(300)
    await letGo()

    expect(window_.scrollLeft).toBe(300)
  })
})

describe('a strip with no window', () => {
  it('does nothing when it is moved, scrolled, pressed or resized', async () => {
    const { windowRef, errors, onScroll, onPointerDown, onPointerMove, letGo, taking, moveTo } =
      createStrip('here')
    const uncaught: unknown[] = []
    const onError = (event: ErrorEvent) => uncaught.push(event.error)
    window.addEventListener('error', onError)

    windowRef.value = null
    await moveTo('after')
    onScroll()
    onPointerDown(press({ clientX: 500 }))
    onPointerMove(press({ clientX: 380 }))
    window.dispatchEvent(new Event('resize'))
    await letGo()
    window.removeEventListener('error', onError)

    expect(taking.value).toBe(false)
    expect(errors).toEqual([])
    expect(uncaught).toEqual([])
  })

  it('does nothing when a hand already on it moves after the window has closed', () => {
    const { windowRef, onPointerDown, onPointerMove } = createStrip('here')

    onPointerDown(press({ clientX: 500 }))
    windowRef.value = null

    expect(() => onPointerMove(press({ clientX: 380 }))).not.toThrow()
  })
})

describe('a strip taken off the screen', () => {
  it('is moved by neither a resize nor a settling left pending', () => {
    const { removeStrip, window_, scrollTo } = createStrip('here')

    scrollTo(300)
    removeStrip()
    window.dispatchEvent(new Event('resize'))
    vi.advanceTimersByTime(200)

    expect(window_.scrollLeft).toBe(300)
  })
})

const createOwner = (place: PanelPlace) => {
  const target = ref<PanelPlace>(place)
  const writes: PanelPlace[] = []
  const owner = computed<PanelPlace>({
    get: () => target.value,
    set: (to) => {
      writes.push(to)
      target.value = to
    },
  })
  return { owner, writes }
}

describe('what the owner is notified of', () => {
  it('receives nothing of a strip that is scrolled and still relies on the one it showed', () => {
    const { owner, writes } = createOwner('here')
    const { scrollTo } = createStrip('here', { owner })

    scrollTo(230)

    expect(writes).toEqual([])
  })

  it('receives nothing of a hand that releases on the one the strip showed', async () => {
    const { owner, writes } = createOwner('here')
    const { onPointerDown, letGo } = createStrip('here', { owner })

    onPointerDown(press({ clientX: 500 }))
    await letGo()

    expect(writes).toEqual([])
  })

  it('receives the one a hand releases nearest to', async () => {
    const { owner, writes } = createOwner('here')
    const { window_, onPointerDown, letGo } = createStrip('here', { owner })

    onPointerDown(press({ clientX: 500 }))
    window_.scrollLeft = 400
    await letGo()

    expect(writes).toEqual(['after'])
    expect(window_.scrollLeft).toBe(440)
  })
})

describe('a move in flight when the strip is taken off the screen', () => {
  it('leaves no timer running', async () => {
    const { removeStrip, moveTo } = createStrip('here')

    await moveTo('after')
    expect(vi.getTimerCount()).toBe(1)
    removeStrip()

    expect(vi.getTimerCount()).toBe(0)
  })
})
