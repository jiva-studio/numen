/** A note is asked for its widened box only while it is attended to or open, whatever the frames of a move do. */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import PlexView from './PlexView.vue'
import { arrangePlex, DEFAULT_OPTIONS, interpolatePlex } from '../../../lib/layout/arrange'
import { build } from '../../../lib/layout/fixtures/build'
import type { PlacedNode } from '../../../lib/layout/node'

const FRAMES = 8

const from = arrangePlex(build('Hub', { child: 3 }))
const to = arrangePlex(build('Hub', { child: 2, jump: 1 }))

afterEach(() => {
  document.body.replaceChildren()
})

const mountView = () => {
  const widen = vi.fn((_node: PlacedNode) => null)
  const view = mount(PlexView, {
    attachTo: document.body,
    props: {
      frame: from,
      viewport: { width: 1200, height: 800 },
      nodeSize: DEFAULT_OPTIONS.nodeSize,
      widen,
    },
  })
  return { view, widen }
}

const play = async (view: ReturnType<typeof mountView>['view']) => {
  for (let step = 1; step <= FRAMES; step++) {
    await view.setProps({ frame: interpolatePlex(from, to, step / FRAMES) })
  }
}

describe('the sizes requested during a move', () => {
  it('are requested of no note while none is hovered', async () => {
    const { view, widen } = mountView()

    await play(view)

    expect(widen).not.toHaveBeenCalled()
  })

  it('are requested of the hovered note alone, at most once for each frame', async () => {
    const { view, widen } = mountView()
    const attended = from.nodes.find((node) => node.relation === 'child')!
    await view.get(`[aria-label^="${attended.title}"]`).trigger('pointerenter')
    await view.vm.$nextTick()
    widen.mockClear()

    await play(view)

    expect(new Set(widen.mock.calls.map(([node]) => node.id))).toStrictEqual(new Set([attended.id]))
    expect(widen.mock.calls.length).toBeLessThanOrEqual(FRAMES)
  })
})
