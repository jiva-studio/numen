/**
 * The page of the shell settings in a real browser: the gap from the heading to the first card is
 * the gap between cards, on the page that opens with a card of connections as on one that opens with
 * the card of plain settings, and the heading starts on the left edge of the cards. Every value here
 * is invented.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, ref } from 'vue'
import '@numen/ui/styles.css'
import '@numen/plugin-manager'
import SystemDetail from './SystemDetail.vue'
import { createInstallation } from '@/testing/settings/installation'
import type { PluginSettingInfo } from '@/entities/settings'
import type { AppSettingPage } from '../lib/appSettingPage'

const hosts: HTMLElement[] = []

afterEach(() => {
  for (const host of hosts.splice(0)) host.remove()
})

const RERANKING: PluginSettingInfo = {
  key: 'search.reranking',
  type: 'connections',
  title: 'Reranking',
  description: 'Services that order the results of a query, tried in order',
  default: undefined,
  operations: ['llm.rerank'],
  max: 5,
  isShown: true,
}

const WINDOW: PluginSettingInfo = {
  key: 'search.rerankWindow',
  type: 'number',
  title: 'Rerank window',
  description: '',
  default: 60,
  min: 1,
  max: 500,
  step: 1,
  isShown: true,
  value: 80,
}

const THEME: PluginSettingInfo = {
  key: 'appearance.reduceMotion',
  type: 'boolean',
  title: 'Reduce motion',
  description: '',
  default: false,
  isShown: true,
  value: false,
}

function draw(section: AppSettingPage, app: readonly PluginSettingInfo[]): HTMLElement {
  const installation = createInstallation({ app: ref(app) })
  const host = document.createElement('div')
  hosts.push(host)
  host.style.width = '720px'
  host.style.height = '600px'
  document.body.append(host)
  createApp({
    render: () =>
      h(SystemDetail, {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        vectorRecipes: installation.vectorRecipes,
        section,
      }),
  }).mount(host)
  return host
}

const getTop = (element: Element) => element.getBoundingClientRect().top
const getBottom = (element: Element) => element.getBoundingClientRect().bottom

describe('the gap under the heading of a shell settings page', () => {
  it('is the gap between the first two cards on the Search page, which opens with connections', () => {
    const root = draw('search', [RERANKING, WINDOW])
    const heading = root.querySelector('.settings-header')!
    const [first, second] = [...root.querySelectorAll('.island-card, .settings-card')]

    expect(first).toBeDefined()
    expect(second).toBeDefined()
    expect(getTop(first!) - getBottom(heading)).toBe(getTop(second!) - getBottom(first!))
  })

  it('is the gap between cards on a page that opens with the card of plain settings', () => {
    const root = draw('appearance', [THEME])
    const heading = root.querySelector('.settings-header')!
    const first = root.querySelector('.settings-card')!
    const search = draw('search', [RERANKING, WINDOW])
    const searchHeading = search.querySelector('.settings-header')!
    const searchFirst = search.querySelector('.island-card, .settings-card')!

    expect(getTop(first) - getBottom(heading)).toBe(getTop(searchFirst) - getBottom(searchHeading))
  })
})

describe('the left edge of the heading of a shell settings page', () => {
  it('is the left edge of the cards, with the first crumb pill on it', () => {
    const root = draw('search', [RERANKING, WINDOW])
    const heading = root.querySelector('.settings-header')!
    const crumb = root.querySelector('.settings-header__crumb')!
    const card = root.querySelector('.island-card, .settings-card')!

    expect(heading.getBoundingClientRect().left).toBe(card.getBoundingClientRect().left)
    expect(crumb.getBoundingClientRect().left).toBe(card.getBoundingClientRect().left)
  })
})
