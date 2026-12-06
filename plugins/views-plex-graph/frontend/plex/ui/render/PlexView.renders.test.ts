/** What a move of the pointer redraws: the notes it concerns, and nothing else. */
import { mount } from '@vue/test-utils'
import { defineComponent, h, markRaw, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import PlexNodeView from './PlexNodeView.vue'
import PlexView from './PlexView.vue'
import { arrangePlex, DEFAULT_OPTIONS } from '../../../lib/layout/arrange'
import type { Drop } from '../../../lib/layout/arrange'
import type { PlacedNode, Position } from '../../../lib/layout/node'
import type { PlexRelation } from '../../../lib/plexGraph'
import { build } from '../../../lib/layout/fixtures/build'

const frame = arrangePlex(build('Hub', { parent: 2, child: 6, jump: 2 }))

const VIEWPORT = { width: 1200, height: 800 }

const createCountedView = (props: Record<string, unknown> = {}) => {
  const redrawn = new Map<string, number>()
  const view = mount(PlexView, {
    attachTo: document.body,
    props: {
      frame,
      viewport: VIEWPORT,
      nodeSize: DEFAULT_OPTIONS.nodeSize,
      look: { highlightLinks: true },
      ...props,
    },
    global: {
      mixins: [
        {
          updated(this: { $props: { node?: PlacedNode }; $: { type: unknown } }) {
            if (this.$.type !== PlexNodeView) return
            const id = this.$props.node!.id
            redrawn.set(id, (redrawn.get(id) ?? 0) + 1)
          },
        },
      ],
    },
  })
  const reset = () => redrawn.clear()
  return { view, redrawn, reset }
}

const note = (view: ReturnType<typeof createCountedView>['view'], id: string) =>
  view.get(`[data-testid="${id}"], [aria-label^="${id}"]`)

describe('the pointer moving over a note', () => {
  it('redraws only that note, and not the others', async () => {
    const { view, redrawn, reset } = createCountedView()
    reset()

    await note(view, frame.nodes[3]!.title).trigger('pointerenter')
    await nextTick()

    expect(frame.nodes.length).toBeGreaterThan(8)
    expect([...redrawn.keys()]).toStrictEqual([frame.nodes[3]!.id])
  })

  it('settles the width of the hovered note alone, and not again when the pointer leaves', async () => {
    const widen = vi.fn((node: PlacedNode) => ({ width: node.width + 40, offset: 0 }))
    const { view } = createCountedView({ widen })
    const target = frame.nodes[4]!
    expect(widen).not.toHaveBeenCalled()

    await note(view, target.title).trigger('pointerenter')
    await nextTick()
    const widened = widen.mock.calls.length
    expect(widened).toBeGreaterThan(0)
    expect(widen.mock.calls.every(([node]) => node.id === target.id)).toBe(true)

    await note(view, target.title).trigger('pointerleave')
    await nextTick()

    expect(widen.mock.calls.length).toBe(widened)
  })

  it('redraws only that note when every note has a view across it', async () => {
    const view = markRaw(defineComponent({ render: () => h('span') }))
    const widgetsOver = [{ key: 'org.example.over/view/over', component: view }]
    const { redrawn, reset, view: mounted } = createCountedView({ widgets: { over: widgetsOver } })
    await nextTick()
    reset()

    await note(mounted, frame.nodes[3]!.title).trigger('pointerenter')
    await nextTick()

    expect([...redrawn.keys()]).toStrictEqual([frame.nodes[3]!.id])
  })

  it('lifts the lines of the note without redrawing the others', async () => {
    const { view, redrawn, reset } = createCountedView()
    reset()

    await note(view, frame.nodes[0]!.title).trigger('pointerenter')
    await nextTick()

    expect(view.findAll('.plex__raised .plex__edge').length).toBeGreaterThan(0)
    expect([...redrawn.keys()]).toStrictEqual([frame.nodes[0]!.id])
  })
})

describe('a frame that changes', () => {
  it('redraws the note that moved', async () => {
    const { view, redrawn, reset } = createCountedView()
    reset()
    const moved = frame.nodes[3]!

    await view.setProps({
      frame: {
        ...frame,
        nodes: frame.nodes.map((node) => (node === moved ? { ...node, x: node.x + 10 } : node)),
      },
    })
    await nextTick()

    expect(redrawn.has(moved.id)).toBe(true)
  })
})

describe('the pointer moving during a gesture or a drag', () => {
  it('redraws no note when only the end of the thread moves', async () => {
    const source = frame.nodes[0]!
    const create = { kind: 'create', from: source.id, relation: 'child' } as const
    const gesture = {
      from: ref<string | null>(source.id),
      at: ref<Position | null>({ x: 10, y: 10 }),
      outcome: ref<Drop | null>(create),
    }
    const dragging = { at: ref<Position | null>(null), relation: ref<PlexRelation | null>(null) }
    const { redrawn, reset } = createCountedView({ reach: { gesture, dragging } })
    reset()

    gesture.at.value = { x: 30, y: 60 }
    gesture.outcome.value = { ...create }
    await nextTick()
    dragging.relation.value = 'child'
    dragging.at.value = { x: 5, y: 5 }
    await nextTick()
    dragging.at.value = { x: 9, y: 9 }
    await nextTick()

    // The ghost of the note to make and the note dragged are drawn by the same view; no note of the frame is.
    expect([...redrawn.keys()].filter((id) => id !== 'ghost' && id !== 'dragged')).toStrictEqual([])
  })

  it('draws the thread where the pointer is', async () => {
    const source = frame.nodes[0]!
    const at = ref<Position | null>({ x: 10, y: 10 })
    const gesture = { from: ref<string | null>(source.id), at, outcome: ref<Drop | null>(null) }
    const { view } = createCountedView({ reach: { gesture } })
    const before = view.get('.plex__reach .plex__thread').attributes('d')

    at.value = { x: 200, y: 150 }
    await nextTick()

    expect(view.get('.plex__reach .plex__thread').attributes('d')).not.toBe(before)
  })
})
