/** The titles of the tabs that have none of their own, from the manifest. Every plugin here is invented. */
import { createMockManifest } from '@numen/core-client/testing'
import { afterEach, describe, expect, it } from 'vitest'
import { computed, ref } from 'vue'
import { setPluginLocales } from '../manifestTexts'
import { createTestPluginHost } from '../testing/hostDeps'
import { STUB_COMPONENT } from '../testing/stubComponent'
import type { AnyTabKind } from './tabKinds'

const GARDEN = 'org.example.garden'

const ENGLISH = { 'tab.beds': 'Beds', 'tab.seeds': 'Seed catalog' }
const RUSSIAN = { 'tab.beds': 'Грядки', 'tab.seeds': 'Каталог семян' }

type Texts = Readonly<Record<string, string>>

const language = ref('en')
const createTranslator = (files: Readonly<Record<string, Texts>>) => (key: string) =>
  files[language.value]?.[key] ?? key

afterEach(() => {
  language.value = 'en'
  setPluginLocales([], createTranslator)
})

const createGarden = () => {
  const kinds: AnyTabKind[] = []
  const host = createTestPluginHost({
    target: 'desktop.notes',
    registerKind: (kind) => {
      kinds.push(kind)
      return () => undefined
    },
  })
  const manifest = createMockManifest(GARDEN, {
    permissions: ['vault:read'],
    readers: ['seeds'],
    tabKinds: [
      { kind: 'beds', title: 'tab.beds' },
      { kind: 'reader:seeds', title: 'tab.seeds' },
      'shed',
    ],
  })
  const { register } = host.lifecycle.createContext(GARDEN, manifest).plugin
  const openTab = (path = '') => {
    const kind = kinds.at(-1)!
    const state = kind.open(path, 'tab')
    return computed(() => kind.getTitle?.(state))
  }
  setPluginLocales(
    [{ id: GARDEN, locales: { en: JSON.stringify(ENGLISH), ru: JSON.stringify(RUSSIAN) } }],
    createTranslator,
  )
  return { register, openTab }
}

describe('the title of an open tab with no title of its own', () => {
  it('is the title of its kind and follows the language of the window', () => {
    const { register, openTab } = createGarden()
    register.addTabKind({ kind: 'beds', component: STUB_COMPONENT })
    const title = openTab()
    expect(title.value).toBe('Beds')

    language.value = 'ru'

    expect(title.value).toBe('Грядки')
  })

  it('follows the language for a kind that opens its tabs itself', () => {
    const { register, openTab } = createGarden()
    register.addTabKind({ kind: 'beds', component: STUB_COMPONENT, open: () => ({}) })
    const title = openTab()
    expect(title.value).toBe('Beds')

    language.value = 'ru'

    expect(title.value).toBe('Грядки')
  })

  it('follows the language for a reader', () => {
    const { register, openTab } = createGarden()
    register.addReader({ id: 'seeds', component: STUB_COMPONENT })
    const title = openTab()
    expect(title.value).toBe('Seed catalog')

    language.value = 'ru'

    expect(title.value).toBe('Каталог семян')
  })

  it('is the kind where the manifest declares no title', () => {
    const { register, openTab } = createGarden()
    register.addTabKind({ kind: 'shed', component: STUB_COMPONENT })

    expect(openTab().value).toBe('shed')
  })
})

describe('the title of the tab of a file', () => {
  it('is the name of the file in every language', () => {
    const { register, openTab } = createGarden()
    register.addReader({ id: 'seeds', component: STUB_COMPONENT })
    const title = openTab('Catalogs/Tomatoes.seeds')

    language.value = 'ru'

    expect(title.value).toBe('Tomatoes.seeds')
  })
})
