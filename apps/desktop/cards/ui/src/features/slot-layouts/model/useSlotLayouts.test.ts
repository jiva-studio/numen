import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createCoreHandlerTransport } from '@numen/core-client/testing'
import { getPluginText } from '@numen/plugin-host'
import { getLanguage, setLanguage } from '@numen/ui'
import { createWindowClients } from '@/shared/api/clients'
import { createSlotLayoutSource } from '../api/settings'
import { useSlotLayouts } from './useSlotLayouts'

const BAR = 'org.example.bar'
const BUTTONS = [{ id: 'org.example.a/command/org.example.a:one' }, { id: '---' }]

const plugin = (id: string, settings: object[]) => ({ id, settings })
const slotsSetting = (value: unknown) => ({ type: 'slots', valueJson: JSON.stringify(value) })

function mountLayouts(
  getSettings: () => object,
  watchSettings: (signal: AbortSignal) => AsyncGenerator<object>,
) {
  const clients = createWindowClients(
    createCoreHandlerTransport({
      getSettings,
      watchSettings: (_request: unknown, context: { signal: AbortSignal }) =>
        watchSettings(context.signal),
    }),
  )
  let layouts!: ReturnType<typeof useSlotLayouts>
  const wrapper = mount(
    defineComponent({
      setup() {
        layouts = useSlotLayouts(
          createSlotLayoutSource(clients.settingsService, () => new Promise<void>(() => undefined)),
        )
        return () => h('div')
      },
    }),
  )
  return { wrapper, layouts }
}

afterEach(() => setLanguage('en'))

describe('the layout of the slots a plugin draws', () => {
  it('is read from the setting of the type slots of the plugin when the window mounts', async () => {
    const { layouts } = mountLayouts(
      () => ({
        plugins: [
          plugin(BAR, [
            { type: 'bool', valueJson: 'true' },
            slotsSetting({ 'bar.buttons': BUTTONS }),
          ]),
          plugin('org.example.plain', [{ type: 'bool', valueJson: 'true' }]),
          plugin('org.example.broken', [{ type: 'slots', valueJson: '[1]' }]),
          plugin('org.example.noid', [slotsSetting({ 'bar.buttons': [{ hidden: true }] })]),
          plugin('org.example.notlist', [slotsSetting({ 'bar.buttons': 'a' })]),
          plugin('org.example.badhidden', [slotsSetting({ 'bar.buttons': [{ id: 'a', hidden: 'yes' }] })]),
        ],
      }),
      async function* () {
        yield { changed: [] }
      },
    )

    await flushPromises()

    expect(layouts.getSlotLayout(BAR)).toStrictEqual({ 'bar.buttons': BUTTONS })
    expect(layouts.getSlotLayout('org.example.plain')).toBeUndefined()
    expect(layouts.getSlotLayout('org.example.broken')).toBeUndefined()
    expect(layouts.getSlotLayout('org.example.noid')).toBeUndefined()
    expect(layouts.getSlotLayout('org.example.notlist')).toBeUndefined()
    expect(layouts.getSlotLayout('org.example.badhidden')).toBeUndefined()
  })

  it('leaves the texts of the core as sentences after the texts of the plugins are read', async () => {
    mountLayouts(
      () => ({ plugins: [plugin(BAR, [])] }),
      async function* () {
        yield { changed: [] }
      },
    )
    expect(getPluginText('', 'task.indexVault', {})).toBe('Indexing the vault')

    await flushPromises()

    expect(getPluginText(BAR, 'task.indexVault', {})).toBe('Indexing the vault')
  })

  it('is read again when the settings change', async () => {
    let stored: unknown = {}
    let change: () => void = () => undefined
    const { layouts } = mountLayouts(
      () => ({ plugins: [plugin(BAR, [slotsSetting(stored)])] }),
      async function* (signal) {
        yield { changed: [] }
        await new Promise<void>((resolve) => {
          change = resolve
          signal.addEventListener('abort', () => resolve())
        })
        yield { changed: [{ keyPath: [BAR, 'slots'], value: '{}' }] }
      },
    )
    await flushPromises()
    stored = { 'bar.buttons': BUTTONS }

    change()
    await flushPromises()

    expect(layouts.getSlotLayout(BAR)).toStrictEqual({ 'bar.buttons': BUTTONS })
  })

  it('comes with the language of the window, which changes as soon as the settings do', async () => {
    let language = 'ru'
    let change: () => void = () => undefined
    mountLayouts(
      () => ({
        plugins: [],
        app: [{ key: 'appearance.language', valueJson: JSON.stringify(language) }],
      }),
      async function* (signal) {
        yield { changed: [] }
        await new Promise<void>((resolve) => {
          change = resolve
          signal.addEventListener('abort', () => resolve())
        })
        yield { changed: [] }
      },
    )
    await flushPromises()
    expect(getLanguage()).toBe('ru')
    language = 'en'

    change()
    await flushPromises()

    expect(getLanguage()).toBe('en')
  })

  it('stops following the settings when the window unmounts', async () => {
    const aborted = vi.fn()
    const { wrapper } = mountLayouts(
      () => ({ plugins: [] }),
      async function* (signal) {
        signal.addEventListener('abort', aborted)
        yield { changed: [] }
        await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve()))
      },
    )
    await flushPromises()

    wrapper.unmount()

    expect(aborted).toHaveBeenCalledTimes(1)
  })
})
