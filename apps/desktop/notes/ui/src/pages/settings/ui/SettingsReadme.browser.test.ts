/**
 * The README on the About tab of a plugin page in a real browser: it reads as the settings of the
 * same page. Its text takes the room the explanation of a row takes, a heading the room of the
 * heading of a group of settings, and a word set in bold, slanted or linked the room of the plain
 * word. The README is invented.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, createApp, h, nextTick, ref } from 'vue'
import { userEvent } from 'vitest/browser'
import '@numen/ui/styles.css'
import '@numen/plugin-manager'
import SettingsTab from './SettingsTab.vue'
import type { PluginInfo } from '@/entities/settings'
import { createInstallation, createSettingsState } from '@/testing/settings/installation'
import { SHIPPED_PLUGINS, setShippedLocales } from '@/testing/settings/shippedPlugins'

const README = [
  '# Plex Graph',
  '',
  'Draw a pill behind each title',
  '',
  'Pills **Pills** *Pills* [Pills](https://example.org/plex) `Pills`',
  '',
  '### Pills',
  '',
  '- Pills',
  '',
  '> Pills',
].join('\n')

interface TextBox {
  readonly width: number
  readonly height: number
}

const hosts: HTMLElement[] = []

afterEach(() => {
  for (const host of hosts.splice(0)) host.remove()
})

const showSettings = (plugin: PluginInfo): PluginInfo => ({
  ...plugin,
  settings: plugin.settings.map((one) => ({ ...one, isShown: true })),
})

async function draw(): Promise<HTMLElement> {
  setShippedLocales()
  const installation = createInstallation({
    plugins: computed(() => SHIPPED_PLUGINS.value.map(showSettings)),
    getReadme: () => Promise.resolve(README),
  })
  const host = document.createElement('div')
  hosts.push(host)
  host.className = 'numen'
  host.style.width = '900px'
  host.style.height = '900px'
  document.body.append(host)
  createApp({
    render: () =>
      h(SettingsTab, {
        state: createSettingsState(installation, {
          initialPluginId: ref('md.numen.views.plex.graph'),
        }),
      }),
  }).mount(host)
  await nextTick()
  await nextTick()
  return host
}

async function waitFor<T>(find: () => T | null | undefined): Promise<T> {
  return vi.waitFor(
    () => {
      const found = find()
      if (!found) throw new Error('never drawn')
      return found
    },
    { timeout: 2_000 },
  )
}

function getTextBox(element: Element): TextBox {
  const range = document.createRange()
  range.selectNodeContents(element)
  const { width, height } = range.getBoundingClientRect()
  return { width, height }
}

function getLineHeight(element: Element): number {
  return element.getBoundingClientRect().height
}

function findByText(host: HTMLElement, selector: string, text: string): Element | undefined {
  return [...host.querySelectorAll(selector)].find((one) => one.textContent?.trim() === text)
}

function expectSameTextBox(actual: TextBox, expected: TextBox): void {
  // A sentence drawn one element per word rounds its width apart by under half a pixel.
  expect(actual.width).toBeCloseTo(expected.width, 0)
  expect(actual.height).toBe(expected.height)
}

describe('the README on About', () => {
  it('is set in the type of the settings rows and group headings', async () => {
    const host = await draw()
    const groupHeading = await waitFor(() => findByText(host, 'h3', 'Pills'))
    const rowDetail = findByText(host, 'span', 'Draw a pill behind each title')!
    const heading = { text: getTextBox(groupHeading), line: getLineHeight(groupHeading) }
    const detail = { text: getTextBox(rowDetail), line: getLineHeight(rowDetail) }

    await userEvent.click(findByText(host, '[role="tab"]', 'About')!)
    const readme = await waitFor(() => host.querySelector('.prose'))
    const [explanation, runs] = readme.querySelectorAll(':scope > p')

    expectSameTextBox(getTextBox(explanation!), detail.text)
    expect(getLineHeight(explanation!)).toBe(detail.line)

    const readmeHeading = readme.querySelector('h3')!
    expectSameTextBox(getTextBox(readmeHeading), heading.text)
    expect(getLineHeight(readmeHeading)).toBe(heading.line)

    const plain = getTextBox(runs!.querySelector(':scope > .prose__word')!)
    for (const run of runs!.querySelectorAll('strong, em, a'))
      expect(getTextBox(run)).toStrictEqual(plain)
    expect(getTextBox(readme.querySelector('li')!)).toStrictEqual(plain)
    expect(getTextBox(readme.querySelector('blockquote p')!)).toStrictEqual(plain)

    const code = runs!.querySelector('code')!
    expect(getTextBox(code).width).not.toBe(plain.width)
    expect(code.getBoundingClientRect().width).toBe(getTextBox(code).width)
  })
})
