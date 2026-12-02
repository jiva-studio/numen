import { describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick, reactive, ref, shallowRef } from 'vue'
import type { NoteHeading } from '@numen/plugin-sdk'
import type { HeadingsSource } from './useHeadings'
import { useHeadingsView } from './useHeadingsView'

const HEADINGS: readonly NoteHeading[] = [{ text: 'One', level: 1, line: 1 }]

function createSource(): HeadingsSource {
  return {
    notes: {
      getHeadings: vi.fn<HeadingsSource['notes']['getHeadings']>(
        async (paths) => new Map(paths.map((p) => [p, HEADINGS])),
      ),
    },
    settings: { headingLimit: shallowRef(6) },
    open: vi.fn(),
    reportFailure: vi.fn(),
    wait: vi.fn(async () => undefined),
    hoverWait: 0,
    leaveGrace: 0,
  }
}

describe('useHeadingsView', () => {
  it('re-measures the anchor box when any node geometry field changes', async () => {
    Object.assign(window, { innerWidth: 1200, innerHeight: 800 })
    const el = document.createElement('div')
    let rect = new DOMRect(100, 100, 120, 40)
    vi.spyOn(el, 'getBoundingClientRect').mockImplementation(() => rect)

    const node = reactive({
      path: 'a.md',
      x: 100,
      y: 100,
      width: 120,
      height: 40,
      scale: 1,
    })
    const trigger = ref<HTMLElement | null>(el)
    let view!: ReturnType<typeof useHeadingsView>
    const host = document.createElement('div')
    const app = createApp(
      defineComponent({
        setup() {
          view = useHeadingsView(createSource(), () => node, trigger)
          return () => null
        },
      }),
    )
    app.mount(host)

    await view.enter()
    expect(view.layout.value?.nodeLeft).toBe(100)
    expect(view.layout.value?.top).toBe(140)

    rect = new DOMRect(200, 100, 120, 40)
    node.x = 200
    await nextTick()
    expect(view.layout.value?.nodeLeft).toBe(200)

    rect = new DOMRect(200, 150, 120, 40)
    node.y = 150
    await nextTick()
    expect(view.layout.value?.top).toBe(190)

    rect = new DOMRect(200, 150, 180, 40)
    node.width = 180
    await nextTick()
    expect(view.layout.value?.nodeWidth).toBe(180)

    rect = new DOMRect(200, 150, 180, 60)
    node.height = 60
    await nextTick()
    expect(view.layout.value?.top).toBe(210)

    rect = new DOMRect(220, 160, 180, 60)
    node.scale = 1.5
    await nextTick()
    expect(view.layout.value?.nodeLeft).toBe(220)

    app.unmount()
  })
})
