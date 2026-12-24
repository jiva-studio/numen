/** The sample plex the plugin draws in the settings of the phone. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate } from './index'
import { createHost } from './fixtures/host'
import Plex from './ui/Plex.vue'

const startPlugin = (target: string, opening = 'Diary.md') => {
  const { host, requested, recorded } = createHost({ opening })
  const ctx = createMockPluginContext({ pluginId: 'md.numen.views.plex.graph', target })
  activate(
    ctx,
    createMockHostServices({
      workspace: host.workspace,
      notes: host.notes,
      relations: host.relations,
    }),
  )
  return { ctx, requested, recorded }
}

const mountSample = async (opening?: string) => {
  const started = startPlugin('mobile.notes', opening)
  const view = started.ctx.getRegisteredSettingsViews()[0]!
  const sample = mount(view.component, { attachTo: document.body })
  await nextTick()
  const getPlex = () => sample.findComponent(Plex)
  const getFocus = () => getPlex().props('graph').nodes[0]?.title
  return { ...started, sample, getPlex, getFocus }
}

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly took: ResizeObserverCallback) {}
      observe(target: Element) {
        if (!target.classList.contains('plex-frame')) return
        const contentRect = { width: 380, height: 224 } as DOMRectReadOnly
        this.took([{ contentRect } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      disconnect = () => undefined
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

describe('the sample plex in the settings', () => {
  it.each([
    ['an empty vault', ''],
    ['a vault with notes', 'Diary.md'],
  ])('draws the same invented notes over %s and reads nothing of it', async (_name, opening) => {
    const { getPlex, requested } = await mountSample(opening)

    expect(
      getPlex()
        .props('graph')
        .nodes.map((node: { title: string }) => node.title),
    ).toContain('Garden')
    expect(requested.related).toStrictEqual([])
    expect(requested.opening).toStrictEqual([])
  })

  it('is drawn with a setting as soon as it changes', async () => {
    const { ctx, sample, getPlex } = await mountSample()
    expect(sample.findAll('.plex__box').length).toBeGreaterThan(0)

    ctx.setSetting('showPills', false)
    ctx.setSetting('lineThickness', 4)
    await nextTick()

    expect(sample.findAll('.plex__box')).toHaveLength(0)
    expect(getPlex().props('look')).toMatchObject({ lineWidth: 4 })
  })

  it('moves to another note when the animation length changes, and back at the next change', async () => {
    const { ctx, getPlex, getFocus } = await mountSample()

    ctx.setSetting('animationLength', 800)
    await nextTick()
    expect(getFocus()).toBe('Herbs')
    expect(getPlex().props('look')).toMatchObject({ duration: 800 })

    ctx.setSetting('animationLength', 200)
    await nextTick()
    expect(getFocus()).toBe('Garden')
  })

  it('moves to a note that is tapped, and opens and creates nothing in the vault', async () => {
    const { getPlex, getFocus, recorded } = await mountSample()

    getPlex().vm.$emit('activate', 'Seasons')
    await nextTick()

    expect(getFocus()).toBe('Seasons')
    expect(getPlex().props('drag')).toStrictEqual({ creatable: [] })
    expect(recorded.synced).toStrictEqual([])
    expect(recorded.opened).toStrictEqual([])
  })

  it('is not registered in the window of the desktop', () => {
    expect(startPlugin('desktop.notes').ctx.getRegisteredSettingsViews()).toHaveLength(0)
  })
})
