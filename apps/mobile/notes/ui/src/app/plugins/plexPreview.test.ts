/** The preview of the plex settings over the real Plex plugin, started on the plugin host of the phone. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { setWire } from '@numen/plugin-host'
import { PlexPreview } from '@/pages/plex'
import { createStoryPhone, EMPTY_VAULTS, startPlex, type StoryVault } from '@/testing/home'

const SAMPLE = ['Garden', 'Home', 'Herbs', 'Roses', 'Kitchen', 'Seasons', 'Weather']

const mounted: VueWrapper[] = []

async function openPreview(onPhone?: readonly StoryVault[]) {
  const vault = createStoryPhone({}, onPhone)
  const { phone, errors, settings } = await startPlex({
    clients: vault.clients,
    getEntries: vault.getEntries,
    lastPath: ref('Home.md'),
    plexPath: ref(null),
    open: () => undefined,
    askNewNote: () => undefined,
  })
  const preview = mount(PlexPreview, {
    attachTo: document.body,
    props: {
      kinds: phone.kinds.value,
      styles: phone.styles,
      getSettingsViews: phone.getSettingsViews,
    },
  })
  mounted.push(preview)
  await flushPromises()
  return { preview, errors, settings }
}

const readTitles = (preview: VueWrapper): string[] =>
  preview.findAll('[data-node]').map((node) => node.text())

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly report: ResizeObserverCallback) {}
      observe(target: Element) {
        if (!target.classList.contains('plex-frame')) return
        const contentRect = { width: 380, height: 224 } as DOMRectReadOnly
        this.report([{ contentRect } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      disconnect = () => undefined
    },
  )
})

afterEach(() => {
  for (const preview of mounted.splice(0)) preview.unmount()
  setWire(null)
  vi.unstubAllGlobals()
})

describe('the preview of the plex settings', () => {
  it.each([
    ['an empty vault', EMPTY_VAULTS],
    ['a vault with notes', undefined],
  ])('draws the sample plex over %s', async (_name, onPhone) => {
    const { preview, errors } = await openPreview(onPhone)

    expect(errors.value).toStrictEqual([])
    expect(readTitles(preview).sort()).toStrictEqual([...SAMPLE].sort())
  })

  it('draws a setting as soon as the person changes it', async () => {
    const { preview, settings } = await openPreview()
    expect(preview.findAll('.plex__box').length).toBeGreaterThan(0)

    await settings.api.write('md.numen.views.plex.graph/showPills', false)
    await flushPromises()

    expect(preview.findAll('.plex__box')).toHaveLength(0)
  })
})
