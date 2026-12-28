/**
 * The commands, invoked from the palette and from their keystrokes.
 *
 * A command is offered for the current selection, prompts for its inputs, and
 * runs on the note the window holds. Results are checked on the rendered window,
 * since the palette is where the user invokes commands.
 */
import { describe, expect, it, vi } from 'vitest'
import type { Component } from 'vue'
import { CATALOG_STATE } from '@numen/core-client'
import { createMockCatalogEntry } from '@numen/core-client/testing'
import { parseSavedTabs } from '@/entities/tab'
import { answerTabKinds } from '@/testing/tabCatalog'
import { Layers, LayoutTemplate } from '@lucide/vue'
import type { AnyTabKind } from '@/entities/tab'
// The mocked modules stand before the plugins that reach them are imported.
import {
  requests,
  listCards,
  createWindowTransport,
  DEBOUNCE,
  getWindowParts,
  mountWindow,
  mountWindowWithPalette,
  createNameAnswer,
  vaultState,
  settle,
} from '@/testing/window'
import { Palette, type PaletteGroup } from '@numen/workbench'
import { t } from '@/shared/lib/t'

describe('the palette', () => {
  /** A keystroke taken on the window, and whether the window took it. */
  const pressKey = (key: string) => {
    const event = new KeyboardEvent('keydown', { key, ctrlKey: true, cancelable: true })
    globalThis.dispatchEvent(event)
    return event
  }

  const getGroups = (window: Awaited<ReturnType<typeof mountWindow>>) =>
    (window.findComponent(Palette).props('groups') as readonly { id: string }[]).map(
      (one) => one.id,
    )

  it('opens on the search under its own keystroke', async () => {
    const window = await mountWindow()

    pressKey('k')
    await settle()

    expect(window.findComponent(Palette).props('isOpen')).toBe(true)
    expect(getGroups(window)).toStrictEqual([])
  })

  /** The words typed into the search, with the answers back. */
  const runSearch = async (window: Awaited<ReturnType<typeof mountWindowWithPalette>>) => {
    pressKey('k')
    await settle()
    vi.useFakeTimers()
    try {
      window.findComponent(Palette).vm.$emit('update:modelValue', 'ani')
      await vi.advanceTimersByTimeAsync(DEBOUNCE)
    } finally {
      vi.useRealTimers()
    }
    await settle()
  }

  /** The mark each row draws, by the name Lucide files it under. */
  const marks = () =>
    [...document.body.querySelectorAll('[data-palette="list"] [role="option"]')].map(
      (row) =>
        /(?:^|\s)lucide-([a-z-]+?)(?:-icon)?(?:\s|$)/.exec(
          row.querySelector('svg')?.getAttribute('class') ?? '',
        )?.[1] ?? '',
    )

  it('draws every kind of note a name turned up as what it is', async () => {
    vaultState.names = [
      createNameAnswer('Ants.md', 'Ants'),
      createNameAnswer('Animals.md', 'Animals', 'sample'),
      createNameAnswer('Animal.md', 'Animal', 'form'),
    ]
    const window = await mountWindowWithPalette()
    drawPluginTypes(window)

    await runSearch(window)

    expect(marks()).toStrictEqual(['file-text', 'layers', 'layout-template'])
  })
})

/**
 * The keystrokes shown on a command's row. Each is pressed on the window with
 * the palette closed.
 */
describe('a command reached by its own keystroke', () => {
  const field = () => document.body.querySelector<HTMLInputElement>('[data-palette="field"]')

  /** A keystroke taken on the window, and whether the window took it. */
  const pressKey = (key: string) => {
    const event = new KeyboardEvent('keydown', { key, ctrlKey: true, cancelable: true })
    globalThis.dispatchEvent(event)
    return event
  }

  const type = async (text: string) => {
    const into = field()
    if (!into) return
    into.value = text
    into.dispatchEvent(new Event('input'))
    await settle()
  }

  const press = async (key: string) => {
    field()?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    await settle()
  }

  /** The row of a command in the list of commands, by the identity it is drawn under. */
  const getRow = (window: Awaited<ReturnType<typeof mountWindow>>, id: string) => {
    const groups = window.findComponent(Palette).props('groups') as readonly PaletteGroup[]
    return groups.flatMap((group) => group.items).find((one) => one.id === id)
  }

  it('draws the keystroke on its row, written for the keyboard in hand', async () => {
    const window = await mountWindow()

    pressKey('p')
    await settle()

    expect(getRow(window, 'app:note.create')?.keys).toEqual({ icons: ['control'], letter: 'N' })
    expect(getRow(window, 'app:file.open#note')?.keys).toEqual({ icons: ['control'], letter: 'G' })
  })

  it('draws no keystroke on the rows no keystroke reaches', async () => {
    const window = await mountWindow()

    pressKey('p')
    await settle()

    expect(getRow(window, 'app:trash.empty')?.keys).toBeUndefined()
    expect(getRow(window, 'app:vault.erase')?.keys).toBeUndefined()
  })

  it('makes a note under the name typed, on the keystroke the new note draws', async () => {
    await mountWindowWithPalette()

    const event = pressKey('n')
    await settle()
    await type('Entropy')
    await press('Enter')
    await settle()

    expect(event.defaultPrevented).toBe(true)
    expect(requests.made).toStrictEqual(['Entropy'])
  })

  it('opens the step that picks a note, on the keystroke going to one draws', async () => {
    vaultState.names = [createNameAnswer('physics/Entropy.md', 'Entropy')]
    const window = await mountWindowWithPalette()

    const event = pressKey('g')
    await settle()

    expect(event.defaultPrevented).toBe(true)
    expect(window.findComponent(Palette).props('words')?.crumb).toBe('Go to note')
  })
})

describe('a command reached by a keystroke holding Shift', () => {
  /** A keystroke taken on the window, and whether the window took it. */
  const pressKey = (key: string, overrides: Partial<KeyboardEventInit> = {}) => {
    const event = new KeyboardEvent('keydown', {
      key,
      ctrlKey: true,
      cancelable: true,
      ...overrides,
    })
    globalThis.dispatchEvent(event)
    return event
  }

  it('no longer puts the palette up on the letter that puts it up alone', async () => {
    const window = await mountWindow()

    const event = pressKey('K', { shiftKey: true })
    await settle()

    expect(event.defaultPrevented).toBe(false)
    expect(window.findComponent(Palette).props('isOpen')).toBe(false)
  })

  it('no longer puts the commands up on the letter that puts them up alone', async () => {
    const window = await mountWindow()

    pressKey('P', { shiftKey: true })
    await settle()

    // The plex the window opened with is the one it is standing on, which is
    // what showing the note in the plex leaves in front.
    expect(window.findComponent(Palette).props('groups')).toStrictEqual([])
  })
})

/**
 * A vault that is still loading renders no tree, so commands on it are reached
 * by keyboard: this is the window shown while a vault is opening.
 */
describe('a command requested for while the vault is being read', () => {
  const field = () => document.body.querySelector<HTMLInputElement>('[data-palette="field"]')

  const type = async (text: string) => {
    const into = field()
    if (!into) return
    into.value = text
    into.dispatchEvent(new Event('input'))
    await settle()
  }

  const press = async (key: string) => {
    field()?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    await settle()
  }

  /** The keystroke for a new note, which is a command over the window. */
  const pressNewNote = async () => {
    globalThis.dispatchEvent(new KeyboardEvent('keydown', { key: 'n', ctrlKey: true }))
    await settle()
  }

  it('carries the command out, and shows no corner card while the vault is being read', async () => {
    vaultState.isReady = false
    vaultState.opening = null
    await mountWindowWithPalette()

    await pressNewNote()
    await type('Entropy')
    await press('Enter')

    expect(requests.made).toStrictEqual(['Entropy'])
    expect(listCards()).toStrictEqual([])
  })
})

/** The window as rendered, driven like a user with nothing stubbed. */

function drawPluginTypes(window: Awaited<ReturnType<typeof mountWindowWithPalette>>): void {
  const createKind = (kind: string, icon: Component): AnyTabKind => ({
    kind,
    open: (targetPath: string) => ({ targetPath, title: targetPath }),
    pane: {},
    getTitle: () => kind,
    display: { icon },
  })
  getWindowParts(window).tabs.windowTabs.kinds.registerKinds([
    createKind('sample', Layers),
    createKind('form', LayoutTemplate),
  ])
}

describe('the request to open the settings', () => {
  it('opens the settings tab from the placeholder of a plugin that is not running', async () => {
    const tabKinds = answerTabKinds([
      createMockCatalogEntry('sample.notes', {
        name: 'Notes',
        feature: 'Markdown notes',
        tabKinds: ['reader:viewer'],
        state: CATALOG_STATE.INSTALLED,
      }),
    ])
    const window = await mountWindow(createWindowTransport(tabKinds.answers))
    const getTabNames = () => window.findAll('[role="tab"]').map((one) => one.text())
    expect(getTabNames().some((name) => name.includes(t('common.settings')))).toBe(false)
    const saved = [
      { id: 'tab-1', kind: 'reader:viewer', path: 'cards/Place.md', title: 'Place', state: '' },
    ]
    getWindowParts(window).tabs.windowTabs.restored.restoreTabs(
      parseSavedTabs({ tabs: saved, activeId: 'tab-1' }),
      'tab-1',
    )
    await vi.waitFor(() => expect(window.find('.tab-unavailable__action').exists()).toBe(true))

    await window.find('.tab-unavailable__action').trigger('click')
    await settle()

    expect(getTabNames().some((name) => name.includes(t('common.settings')))).toBe(true)
  })
})
