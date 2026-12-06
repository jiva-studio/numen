/** The keys of the window: the tabs take a key first, then the keybindings the plugins declare. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { Dialog, isModalOpen } from '@numen/ui'
import {
  createPluginHost,
  getWhenValues,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
} from '@numen/plugin-loader'
import { COMMAND, type CommandTarget } from '@/shared/model/command'
import type { DeclaredKeybinding } from '@/entities/plugin'
import { createAppKeyRunner, createKeyHandler } from './createKeyHandler'
import { syncKeybindings } from './syncKeybindings'

const TARGET = {
  tab: 'note:1',
  kind: 'note',
  path: 'Tides.md',
  title: 'Tides',
  file: 'Tides.md',
  vault: { id: 'sea', name: 'Sea' },
  isReady: true,
} as CommandTarget

const bind = (
  key: string,
  command: string,
  values?: Record<string, string>,
): DeclaredKeybinding => ({
  pluginId: 'org.example.tide',
  key,
  command,
  values: values ?? {},
})

const setup = (keybindings: readonly DeclaredKeybinding[], takesKey = false) => {
  const host = createPluginHost({
    window: { ...NO_WINDOW, target: 'desktop.editor' },
    plugins: NO_PLUGINS,
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind: () => () => undefined },
    tabs: { ...NO_TABS, openTab: () => Promise.resolve('tab-1') },
    slots: {
      ...NO_SLOTS,
      getSlotWhenValues: (target) => getWhenValues({ window: {}, target, contentTypes: {} }),
    },
    vault: NO_VAULT,
    work: NO_WORK,
  })
  const calls = {
    toggleSearch: vi.fn(),
    toggleCommands: vi.fn(),
    runCommand: vi.fn(),
    runWithValues: vi.fn(),
  }
  const onKeyPress = vi.fn(() => takesKey)
  syncKeybindings(host.keybindings, ref(keybindings), ref([]))
  const onKeyDown = createKeyHandler({
    windowTabs: { panes: { onKeyPress } },
    runApp: createAppKeyRunner({ ...calls, getTarget: () => TARGET }),
    getTarget: () => TARGET,
    isModalOpen,
    handleShortcut: (event, _getTarget, runApp) =>
      host.commands.handleShortcut(event, async () => ({}) as never, {
        target: {
          path: TARGET.path,
          title: TARGET.title,
          isFolder: false,
          others: [],
          tab: TARGET.tab,
        },
        runApp,
      }),
  })
  const press = (init: KeyboardEventInit = { code: 'KeyL', ctrlKey: true }) => {
    const event = new KeyboardEvent('keydown', { cancelable: true, ...init })
    onKeyDown(event)
    return event
  }
  return { press, onKeyDown, onKeyPress, ...calls }
}

describe('a key press', () => {
  it('does nothing where the event was already handled', () => {
    const one = setup([bind('mod+l', COMMAND.searchVault)])
    const event = new KeyboardEvent('keydown', { code: 'KeyL', ctrlKey: true, cancelable: true })
    event.preventDefault()

    one.onKeyDown(event)

    expect(one.toggleSearch).not.toHaveBeenCalled()
  })

  it('stops at the tabs where they take the key', () => {
    const one = setup([bind('mod+l', COMMAND.searchVault)], true)

    const event = one.press()

    expect(event.defaultPrevented).toBe(true)
    expect(one.toggleSearch).not.toHaveBeenCalled()
  })

  it('is left alone where no keybinding matches', () => {
    const one = setup([bind('mod+l', COMMAND.searchVault)])

    const event = one.press({ code: 'KeyZ', ctrlKey: true })

    expect(event.defaultPrevented).toBe(false)
  })
})

describe('the command a key is bound to', () => {
  it('toggles the search for the search command', () => {
    const one = setup([bind('mod+l', COMMAND.searchVault)])

    const event = one.press()

    expect(event.defaultPrevented).toBe(true)
    expect(one.toggleSearch).toHaveBeenCalledOnce()
    expect(one.runCommand).not.toHaveBeenCalled()
  })

  it('toggles the commands for the command that opens them', () => {
    const one = setup([bind('mod+l', COMMAND.openCommands)])

    one.press()

    expect(one.toggleCommands).toHaveBeenCalledOnce()
  })

  it('runs any other command of the window over the target in front', () => {
    const one = setup([bind('mod+l', 'app:note.save')])

    one.press()

    expect(one.runCommand).toHaveBeenCalledExactlyOnceWith('app:note.save', TARGET)
  })

  it('runs a command with the values its keybinding carries', () => {
    const one = setup([bind('mod+l', 'app:file.reveal', { kind: 'plex' })])

    one.press()

    expect(one.runWithValues).toHaveBeenCalledExactlyOnceWith('app:file.reveal', TARGET, {
      kind: 'plex',
    })
    expect(one.runCommand).not.toHaveBeenCalled()
  })
})

describe('a key press while a modal dialog is open', () => {
  const open: { unmount: () => void }[] = []

  const openDialog = () => {
    const dialog = mount(Dialog, {
      attachTo: document.body,
      props: { label: 'Delete note', closeLabel: 'Close' },
      slots: { actions: '<button type="button">Delete</button>' },
    })
    const answer = document.body.querySelector<HTMLElement>('.dialog__actions button')!
    open.push(dialog)
    const close = () => {
      open.splice(open.indexOf(dialog), 1)
      dialog.unmount()
    }
    return { close, answer }
  }

  const pressOn = (one: ReturnType<typeof setup>, element: Element, init: KeyboardEventInit) => {
    window.addEventListener('keydown', one.onKeyDown)
    const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
    element.dispatchEvent(event)
    window.removeEventListener('keydown', one.onKeyDown)
    return event
  }

  afterEach(() => {
    open.splice(0).forEach((dialog) => dialog.unmount())
    document.body.replaceChildren()
  })

  it('runs no hotkey while a modal dialog is open', () => {
    const one = setup([bind('mod+w', COMMAND.closeTab)])
    const { answer } = openDialog()

    const event = pressOn(one, answer, { code: 'KeyW', ctrlKey: true })

    expect(one.runCommand, 'Ctrl+W in the dialog closed the tab behind it').not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })

  it('gives the tabs no key pressed inside a modal dialog', () => {
    const one = setup([], true)
    const { answer } = openDialog()

    const event = pressOn(one, answer, { code: 'Digit3', key: '3' })

    expect(one.onKeyPress, 'the tab behind the dialog took the key 3').not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })

  it('opens no palette over a modal dialog', () => {
    const one = setup([bind('mod+p', COMMAND.openCommands)])
    openDialog()

    pressOn(one, document.body, { code: 'KeyP', ctrlKey: true })

    expect(one.toggleCommands, 'Ctrl+P opened the palette over the dialog').not.toHaveBeenCalled()
  })

  it('runs the hotkey again once the modal dialog is closed', () => {
    const one = setup([bind('mod+w', COMMAND.closeTab)])
    const { close } = openDialog()
    close()

    pressOn(one, document.body, { code: 'KeyW', ctrlKey: true })

    expect(one.runCommand).toHaveBeenCalledExactlyOnceWith(COMMAND.closeTab, TARGET)
  })
})
