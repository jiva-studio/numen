/** What interrupts a gesture: a context menu, and a second press while one is under way. */
import { effectScope, type EffectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { usePlexGesture } from './gesture'
import { arrangePlex, DEFAULT_OPTIONS, type Drop } from '../../lib/layout/arrange'
import { build } from '../../lib/layout/fixtures/build'

const frame = arrangePlex(build('A node', { parent: 1, child: 2 }))

const scopes: EffectScope[] = []

const setUp = () => {
  const commit = vi.fn<(drop: Drop) => void>()
  const scope = effectScope()
  scopes.push(scope)
  const gesture = scope.run(() =>
    usePlexGesture({
      getFrame: () => frame,
      getOptions: () => DEFAULT_OPTIONS,
      getRelations: () => ['parent', 'child'],
      getThreshold: () => 10,
      commit,
    }),
  )!
  return { gesture, commit }
}

const drawing = () => ({
  setPointerCapture: vi.fn(),
  releasePointerCapture: vi.fn(),
  getScreenCTM: () => ({ inverse: () => ({ a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 }) }),
})

const pressOn = (surface: ReturnType<typeof drawing>, pointerId: number, pointerType = 'mouse') =>
  ({
    target: { ownerSVGElement: surface },
    clientX: 1,
    clientY: 2,
    pointerId,
    pointerType,
  }) as unknown as PointerEvent

const createTouchEvent = (type: string, x = 1, y = 2) =>
  new PointerEvent(type, {
    clientX: x,
    clientY: y,
    pointerId: 1,
    pointerType: 'touch',
    bubbles: true,
    cancelable: true,
  })

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  vi.restoreAllMocks()
})

describe('a context menu while a gesture is under way', () => {
  it('cancels the gesture and keeps the menu from opening', () => {
    const { gesture } = setUp()
    gesture.begin('focus', pressOn(drawing(), 1))
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })

    window.dispatchEvent(event)

    expect(gesture.from.value).toBeNull()
    expect(event.defaultPrevented).toBe(true)
  })

  it('is left alone while no gesture is under way', () => {
    const { gesture } = setUp()
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })

    window.dispatchEvent(event)

    expect(gesture.from.value).toBeNull()
    expect(event.defaultPrevented).toBe(false)
  })
})

describe('the context menu of a long press while the same finger draws', () => {
  const holdUntilContextMenu = () => {
    const { gesture, commit } = setUp()
    gesture.begin('focus', pressOn(drawing(), 1, 'touch'))
    const contextMenu = createTouchEvent('contextmenu')
    window.dispatchEvent(contextMenu)
    return { gesture, commit, contextMenu }
  }

  it('keeps the gesture and prevents the default menu', () => {
    const { gesture, contextMenu } = holdUntilContextMenu()

    expect(gesture.from.value).toBe('focus')
    expect(contextMenu.defaultPrevented).toBe(true)
  })

  it('leaves the finger free to move and commit on release', () => {
    const { gesture, commit } = holdUntilContextMenu()

    window.dispatchEvent(createTouchEvent('pointermove', 1, -300))
    expect(gesture.at.value).toEqual({ x: 1, y: -300 })
    window.dispatchEvent(createTouchEvent('pointerup', 1, -300))

    expect(commit.mock.calls).toEqual([[{ kind: 'create', from: 'focus', relation: 'parent' }]])
    expect(gesture.from.value).toBeNull()
  })

  it('still ends without a commit when the browser cancels the pointer', () => {
    const { gesture, commit } = holdUntilContextMenu()
    expect(gesture.from.value).toBe('focus')

    window.dispatchEvent(createTouchEvent('pointercancel'))
    window.dispatchEvent(createTouchEvent('pointerup', 1, -300))

    expect(gesture.from.value).toBeNull()
    expect(commit).not.toHaveBeenCalled()
  })
})

describe('a context menu while a pen draws', () => {
  it('keeps the gesture and does not reach the page', () => {
    const { gesture } = setUp()
    gesture.begin('focus', pressOn(drawing(), 1, 'pen'))
    const onPageContextMenu = vi.fn()
    document.body.addEventListener('contextmenu', onPageContextMenu)
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })

    document.body.dispatchEvent(event)
    document.body.removeEventListener('contextmenu', onPageContextMenu)

    expect(gesture.from.value).toBe('focus')
    expect(event.defaultPrevented).toBe(true)
    expect(onPageContextMenu).not.toHaveBeenCalled()
  })
})

describe('a second press while a gesture is under way', () => {
  it('removes the listeners of the first pointer', () => {
    const add = vi.spyOn(window, 'addEventListener')
    const remove = vi.spyOn(window, 'removeEventListener')
    const { gesture } = setUp()

    gesture.begin('focus', pressOn(drawing(), 1))
    gesture.begin('focus', pressOn(drawing(), 2))
    gesture.cancel()

    expect(add.mock.calls.filter(([type]) => type === 'pointermove')).toHaveLength(2)
    expect(remove.mock.calls.filter(([type]) => type === 'pointermove')).toHaveLength(2)
  })

  it('releases the first pointer', () => {
    const { gesture } = setUp()
    const first = drawing()

    gesture.begin('focus', pressOn(first, 1))
    gesture.begin('focus', pressOn(drawing(), 2))

    expect(first.releasePointerCapture).toHaveBeenCalledWith(1)
  })
})
