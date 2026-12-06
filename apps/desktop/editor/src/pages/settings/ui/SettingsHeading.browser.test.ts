/**
 * The heading of the settings tab in a real browser: the crumb Settings has the same position on the list of
 * plugins, which scrolls and has the search field, on the page of a plugin, which has the switch, and on the page
 * Appearance, which has no actions. Every value here is invented.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import '@numen/ui/styles.css'
import '@numen/plugin-manager'
import SettingsTab from './SettingsTab.vue'
import {
  createInstallation,
  createPluginInfo,
  createSettingsState,
} from '@/testing/settings/installation'

const hosts: HTMLElement[] = []

afterEach(() => {
  for (const host of hosts.splice(0)) host.remove()
})

const PLUGINS = Array.from({ length: 40 }, (_, index) =>
  createPluginInfo(`md.example.plugin${index}`, `Plugin ${index}`),
)

async function draw(page: string | null): Promise<HTMLElement> {
  const installation = createInstallation({ plugins: ref(PLUGINS) })
  const host = document.createElement('div')
  hosts.push(host)
  host.className = 'numen'
  host.style.width = '900px'
  host.style.height = '500px'
  document.body.append(host)
  createApp({
    render: () =>
      h(SettingsTab, {
        state: createSettingsState(installation, { initialPluginId: ref(page) }),
      }),
  }).mount(host)
  await nextTick()
  await nextTick()
  return host
}

function getSettingsText(host: HTMLElement): { top: number; left: number } {
  const first = host.querySelector('.settings-header__path > :is(button, h1)')!
  const range = document.createRange()
  range.selectNodeContents(first)
  const rect = range.getBoundingClientRect()
  const origin = host.getBoundingClientRect()
  return { top: rect.top - origin.top, left: rect.left - origin.left }
}

describe('the position of the crumb Settings', () => {
  it('is the same on the list, on a plugin page and on Appearance', async () => {
    const list = getSettingsText(await draw(null))
    const plugin = getSettingsText(await draw('md.example.plugin1'))
    const appearance = getSettingsText(await draw('appearance'))

    expect(plugin).toStrictEqual(list)
    expect(appearance).toStrictEqual(list)
  })
})
