/** The plex at another size: what a size carries, and what it leaves alone. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { hasDocument } from '@numen/ui'
import type * as Ui from '@numen/ui'
import { getOptionsForType, useTypeSize } from './plexScale'
import { DESIGNED_TYPE, scaleOptions } from './typeScale'
import { arrangePlex, DEFAULT_OPTIONS, type PlexOptions } from '../../../lib/layout/arrange'
import { build } from '../../../lib/layout/fixtures/build'

vi.mock('@numen/ui', async (importOriginal) => {
  const ui = await importOriginal<typeof Ui>()
  return { ...ui, hasDocument: vi.fn(ui.hasDocument) }
})

const HALF_AGAIN = 1.5

describe('the size the plex was designed at', () => {
  it('is the size a label is set at with nothing multiplying it', () => {
    expect(getOptionsForType(DESIGNED_TYPE)).toStrictEqual(DEFAULT_OPTIONS)
  })

  it('is what a plex that was not measured is drawn at', () => {
    expect(getOptionsForType(0)).toStrictEqual(DEFAULT_OPTIONS)
  })

  it('places every node where it stood', () => {
    const crowd = build('A node', { parent: 3, child: 12, jump: 4, sibling: 4 })
    const viewport = { width: 1200, height: 800 }
    const was = arrangePlex(crowd, { options: { viewport } })
    const now = arrangePlex(crowd, {
      options: { ...getOptionsForType(DESIGNED_TYPE), viewport },
    })
    expect(now).toStrictEqual(was)
  })
})

describe('a label half again as large', () => {
  let larger: PlexOptions

  beforeEach(() => {
    larger = getOptionsForType(DESIGNED_TYPE * HALF_AGAIN)
  })

  it('is retained by a box half again as large', () => {
    expect(larger.nodeSize.width).toBeCloseTo(DEFAULT_OPTIONS.nodeSize.width * HALF_AGAIN, 6)
    expect(larger.nodeSize.height).toBeCloseTo(DEFAULT_OPTIONS.nodeSize.height * HALF_AGAIN, 6)
    expect(larger.focusSize.width).toBeCloseTo(DEFAULT_OPTIONS.focusSize.width * HALF_AGAIN, 6)
    expect(larger.focusSize.height).toBeCloseTo(DEFAULT_OPTIONS.focusSize.height * HALF_AGAIN, 6)
  })

  it('is cleared by every length between the boxes', () => {
    expect(larger.gap).toBe(24)
    expect(larger.lineGap).toBe(30)
    expect(larger.focusGap).toBe(84)
    expect(larger.margin).toBe(24)
    expect(larger.routing.minReach).toBe(33)
  })

  it('is retained by every length inside a box, and alongside the line it hangs on', () => {
    expect(larger.minWidth).toBe(108)
    expect(larger.iconWidth).toBe(24)
    expect(larger.routing.arrowClearance).toBe(30)
  })

  // Every length is multiplied, so one added and left out of the multiplying
  // would draw at the size the plex was designed at while the rest grew.
  it('leaves no length behind', () => {
    const lengths = (options: PlexOptions): number[] =>
      Object.entries(options)
        .flatMap(([name, value]) =>
          name === 'routing' ? Object.entries(value as object) : [[name, value] as const],
        )
        .filter(([name, value]) => typeof value === 'number' && name !== 'curvature')
        .filter(([name]) => !['maxPerCluster', 'squeeze', 'focusScale'].includes(name))
        .map(([, value]) => value as number)
        .concat([options.nodeSize, options.focusSize].flatMap((size) => [size.width, size.height]))
        .concat([options.padding.inline, options.padding.block])

    const was = lengths(DEFAULT_OPTIONS)
    const now = lengths(larger)
    expect(now).toHaveLength(was.length)
    for (let i = 0; i < was.length; i++) expect(now[i]).toBeCloseTo(was[i]! * HALF_AGAIN)
  })

  it('leaves the counts, the fractions and the directions where they were', () => {
    expect(larger.maxPerCluster).toBe(DEFAULT_OPTIONS.maxPerCluster)
    expect(larger.focusScale).toBe(DEFAULT_OPTIONS.focusScale)
    expect(larger.routing.curvature).toBe(DEFAULT_OPTIONS.routing.curvature)
    expect(larger.squeeze).toBe(DEFAULT_OPTIONS.squeeze)
    expect(larger.motion).toStrictEqual(DEFAULT_OPTIONS.motion)
    expect(larger.gesture).toStrictEqual(DEFAULT_OPTIONS.gesture)
    expect(larger.direction).toStrictEqual(DEFAULT_OPTIONS.direction)
  })

  it('carries boxes the caller chose, and not only the ones here', () => {
    const request = { ...DEFAULT_OPTIONS, nodeSize: { width: 200, height: 40 } }
    expect(getOptionsForType(DESIGNED_TYPE * HALF_AGAIN, request).nodeSize).toStrictEqual({
      width: 300,
      height: 60,
    })
  })

  it('is spaced by a room half again as large', () => {
    const request = { ...DEFAULT_OPTIONS, room: 10 }
    expect(getOptionsForType(DESIGNED_TYPE * HALF_AGAIN, request).room).toBe(15)
  })

  it('is drawn in the window the screen really has', () => {
    const viewport = { width: 1200, height: 800 }
    expect(scaleOptions({ ...DEFAULT_OPTIONS, viewport }, HALF_AGAIN).viewport).toStrictEqual(
      viewport,
    )
  })

  it('keeps every box in the window, so nothing reaches past the edge', () => {
    const viewport = { width: 900, height: 700 }
    const crowd = build('A node', { parent: 3, child: 12, jump: 4, sibling: 4 })
    const frame = arrangePlex(crowd, { options: { ...larger, viewport } })
    const escapes = frame.nodes.filter(
      (node) =>
        Math.abs(node.x) + node.width / 2 > viewport.width / 2 - larger.margin ||
        Math.abs(node.y) + node.height / 2 > viewport.height / 2 - larger.margin,
    )
    expect(escapes.map((node) => node.title)).toStrictEqual([])
  })
})

function stubObserver() {
  const watched: Element[] = []
  const state = { ring: (_entries: unknown[]): void => undefined, disconnected: 0 }

  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(ring: (entries: unknown[]) => void) {
        state.ring = ring
      }
      observe(element: Element) {
        watched.push(element)
      }
      disconnect() {
        state.disconnected++
      }
    },
  )

  return { watched, state }
}

const tell = (state: { ring: (entries: unknown[]) => void }, width: number) =>
  state.ring([{ contentRect: { width } }])

describe('the size a label is being set at', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.replaceChildren()
  })

  it('is the size the plex was designed at where nothing watches a box', () => {
    const scope = effectScope()
    const type = scope.run(() => useTypeSize())
    expect(type?.value).toBe(DESIGNED_TYPE)
    expect(document.body.children).toHaveLength(0)
    scope.stop()
  })

  it('is the size the plex was designed at where there is no document', () => {
    const { watched } = stubObserver()
    vi.mocked(hasDocument).mockReturnValueOnce(false)
    const scope = effectScope()
    const type = scope.run(() => useTypeSize())
    expect(type?.value).toBe(DESIGNED_TYPE)
    expect(watched).toHaveLength(0)
    scope.stop()
  })

  it('is measured off a hidden box of the window’s own type', () => {
    const { watched } = stubObserver()
    const scope = effectScope()
    scope.run(() => useTypeSize())
    const probe = document.body.firstElementChild as HTMLElement
    expect(probe.tagName).toBe('DIV')
    expect(probe.getAttribute('aria-hidden')).toBe('true')
    expect(watched).toStrictEqual([probe])
    scope.stop()
  })

  it('follows the width the box takes', () => {
    const { state } = stubObserver()
    const scope = effectScope()
    const type = scope.run(() => useTypeSize())!
    tell(state, 19.5)
    expect(type.value).toBe(19.5)
    scope.stop()
  })

  it('keeps its size when the box has no width yet', () => {
    const { state } = stubObserver()
    const scope = effectScope()
    const type = scope.run(() => useTypeSize())!
    tell(state, 0)
    expect(type.value).toBe(DESIGNED_TYPE)
    tell(state, -3)
    expect(type.value).toBe(DESIGNED_TYPE)
    scope.stop()
  })

  it('keeps its size when the observer reports no box at all', () => {
    const { state } = stubObserver()
    const scope = effectScope()
    const type = scope.run(() => useTypeSize())!
    state.ring([])
    expect(type.value).toBe(DESIGNED_TYPE)
    scope.stop()
  })

  it('stops watching and leaves nothing in the page when its scope ends', () => {
    const { state } = stubObserver()
    const scope = effectScope()
    scope.run(() => useTypeSize())
    expect(document.body.children).toHaveLength(1)
    scope.stop()
    expect(state.disconnected).toBe(1)
    expect(document.body.children).toHaveLength(0)
  })

  it('is read without a warning where no scope holds it', () => {
    stubObserver()
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    useTypeSize()
    expect(warn).not.toHaveBeenCalled()
    warn.mockRestore()
  })
})
