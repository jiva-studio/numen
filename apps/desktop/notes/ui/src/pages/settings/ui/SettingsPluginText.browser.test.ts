/**
 * The text of a plugin page in a real browser: a drag over any text of the page on any of its tabs
 * selects nothing, the README of About included, while a field keeps its own selection. The audit
 * and the report of the registry are invented.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, createApp, h, nextTick, ref } from 'vue'
import { commands, userEvent } from 'vitest/browser'
import { asValue } from '@numen/result'
import '@numen/ui/styles.css'
import '@numen/plugin-manager'
import { createMockAudit, createMockReport } from '@numen/plugin-manager/testing'
import SettingsTab from './SettingsTab.vue'
import type { PluginInfo } from '@/entities/settings'
import { createInstallation, createSettingsState } from '@/testing/settings/installation'
import {
  SHIPPED_CATALOG,
  SHIPPED_PLUGINS,
  SHIPPED_READMES,
  setShippedLocales,
} from '@/testing/settings/shippedPlugins'

const PLEX = 'md.numen.views.plex.graph'

const FLASHCARDS = 'md.numen.views.flashcards.studio'

const TABS = [
  'Settings',
  'Slots',
  'About',
  'Contributes',
  'Quality',
  'Code audit',
  'Data',
  'Version history',
]

const CONTROLS =
  'button, a, input, textarea, select, summary, label, [role="tab"], [role="switch"], [role="slider"], [contenteditable]'

const BLOCKS = 'p, li, dt, dd, h1, h2, h3, h4, h5, h6, pre, blockquote, td, th, div'

const AUDIT = createMockAudit(SHIPPED_CATALOG.find((one) => one.id === PLEX)?.version ?? '1.0.0', {
  status: 'warn',
  summary: 'Draws the notes of the vault and opens no `network` connection.',
  findings: [
    {
      severity: 'info',
      rule: 'go-exec',
      file: 'backend/adapter/layout/graph.go',
      line: 12,
      message: 'Reads the links of a note.',
      explanation: 'It reads the `links` the notes plugin keeps.',
    },
  ],
})

const SLOT_GROUPS = [
  {
    slot: 'plex.node.over',
    title: 'Over a node',
    contributors: [{ key: 'tags/badge', label: 'Tags', pluginName: 'Tags', group: 'tags' }],
  },
]

const hosts: HTMLElement[] = []

afterEach(() => {
  for (const host of hosts.splice(0)) host.remove()
  window.getSelection()?.removeAllRanges()
})

const showSettings = (plugin: PluginInfo): PluginInfo => ({
  ...plugin,
  settings: plugin.settings.map((one) => ({ ...one, isShown: true })),
})

async function draw(pluginId: string): Promise<HTMLElement> {
  setShippedLocales()
  const installation = createInstallation({
    plugins: computed(() => SHIPPED_PLUGINS.value.map(showSettings)),
    getReadme: (id) => Promise.resolve(SHIPPED_READMES[id] ?? ''),
    getAudits: () => Promise.resolve(asValue([AUDIT])),
    getReport: () => Promise.resolve(asValue(createMockReport())),
    getSlotGroups: () => SLOT_GROUPS,
    getPluginData: () => Promise.resolve(3),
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
        state: createSettingsState(installation, { initialPluginId: ref(pluginId) }),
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

function findTab(host: HTMLElement, name: string): HTMLElement | undefined {
  return [...host.querySelectorAll<HTMLElement>('[role="tab"]')].find(
    (one) => one.textContent?.trim() === name,
  )
}

/** The first and the last text of a block that a person can drag over. */
interface Run {
  readonly first: Text
  readonly last: Text
}

function getRuns(page: Element): Run[] {
  const walker = document.createTreeWalker(page, NodeFilter.SHOW_TEXT)
  const runs = new Map<Element, Run>()
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = node as Text
    const parent = text.parentElement
    if (!parent || parent.closest(CONTROLS) || !/\w/.test(text.data)) continue
    if (getCharRect(text, text.data.search(/\w/)).width === 0) continue
    const block = parent.closest(BLOCKS) ?? page
    runs.set(block, { first: runs.get(block)?.first ?? text, last: text })
  }
  return [...runs.values()]
}

function getCharRect(text: Text, at: number): DOMRect {
  const range = document.createRange()
  range.setStart(text, at)
  range.setEnd(text, at + 1)
  return range.getBoundingClientRect()
}

async function dragOver(run: Run): Promise<string> {
  run.first.parentElement!.scrollIntoView({ block: 'center' })
  const first = getCharRect(run.first, run.first.data.search(/\w/))
  const last = getCharRect(run.last, run.last.data.trimEnd().length - 1)
  window.getSelection()?.removeAllRanges()
  await commands.sendPointer('down', { x: first.left + 1, y: first.top + first.height / 2 })
  await commands.sendPointer('up', { x: last.right - 1, y: last.top + last.height / 2 })
  return String(window.getSelection())
}

describe('the text of a plugin page', () => {
  it.each(TABS)('on %s selects nothing', async (name) => {
    const host = await draw(PLEX)
    await userEvent.click(await waitFor(() => findTab(host, name)))
    const panel = await waitFor(() => {
      const shown = host.querySelector('[role="tabpanel"]')
      return shown && getRuns(shown).length > 0 ? shown : undefined
    })
    for (const fold of panel.querySelectorAll('details')) fold.open = true
    await nextTick()

    const selected: string[] = []
    for (const run of getRuns(panel.parentElement!)) {
      const chosen = await dragOver(run)
      if (chosen.trim() !== '') selected.push(chosen)
    }

    expect(selected).toStrictEqual([])
  })
})

describe('a text field of a plugin page', () => {
  it('selects the word double-clicked in it', async () => {
    const host = await draw(FLASHCARDS)
    const field = await waitFor(() =>
      [...host.querySelectorAll<HTMLInputElement>('[role="tabpanel"] input')].find(
        (one) => one.value !== '',
      ),
    )

    await userEvent.dblClick(field, { position: { x: 12, y: field.offsetHeight / 2 } })

    expect(field.selectionEnd! - field.selectionStart!).toBeGreaterThan(0)
  })
})
