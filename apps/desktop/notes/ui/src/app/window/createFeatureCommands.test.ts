import { describe, expect, it } from 'vitest'
import { APP_KEYBINDINGS } from '@numen/plugin-host'
import { createNamedIcon } from '@numen/ui'
import { COMMAND, createRowKeys, findIcon } from '@/shared/model/command'
import { WORDS } from '@/shared/ui/words'
import { createAppCommands, createEmptyWindow } from '@/testing/appCommands'
import { collectFeatureCommands } from './createFeatureCommands'

/** The commands the palette carries out itself, with no handler declared by a feature. */
const OWNED_BY_PALETTE = ['app:tab.close', 'app:vault.search', 'app:settings.open']

/** The command that shows a note is drawn by the slots with a kind; the palette offers its rows. */
const DRAWN_BY_SLOTS = ['app:file.reveal']

const TITLES: Readonly<Record<string, string>> = {
  'app:file.open': 'Open note',
  'app:file.open#beside': 'Open note beside',
  'app:file.reveal': 'Show note',
  'app:note.create': 'Create note',
  'app:folder.create': 'Create folder',
  'app:note.createChild': 'Create child note',
  'app:note.createParent': 'Create parent note',
  'app:note.createJump': 'Create jump note',
  'app:note.rename': 'Rename note',
  'app:file.remove': 'Move to trash',
  'app:file.copyPath': 'Copy note path',
  'app:file.download': 'Download',
  'app:file.dropDownload': 'Remove download',
  'app:file.open#note': 'Go to note',
  'app:file.open#document': 'Open the document here',
  'app:tab.close': 'Close tab',
  'app:vault.search': 'Search vault',
  'app:settings.open': 'Open settings',
  'app:vault.open': 'Open vault',
  'app:vault.create': 'Create vault',
  'app:vault.rename': 'Rename vault',
  'app:vault.remove': 'Remove vault from list',
  'app:vault.erase': 'Erase vault',
  'app:trash.empty': 'Empty trash',
  'app:tab.detach': 'Detach tab',
  'app:tab.unlink': 'Unlink tab',
  'app:tab.moveToWindow': 'Move to window',
  'app:tab.link': 'Link with tab',
  'app:version.delete': 'Delete text',
  'app:plugin.enable': 'Enable plugin',
}

const APPLE = 'MacIntel'
const OPENS_A_PALETTE = ['app:vault.search', 'app:commands.open']
const appKeys = APP_KEYBINDINGS.filter((one) => !OPENS_A_PALETTE.includes(one.command))

describe('the commands of the features', () => {
  const collected = collectFeatureCommands(createEmptyWindow(), WORDS, 'linux')

  it('are carried out by something, each row either by a handler or through the command it names', () => {
    const missing = collected.commands
      .map((one) => one.command ?? one.id)
      .filter((id) => !DRAWN_BY_SLOTS.includes(id) && !OWNED_BY_PALETTE.includes(id))
      .filter((id) => collected.handlers[id] === undefined)

    expect(missing).toStrictEqual([])
  })

  it('are drawn in the order of their groups: note, file, window, settings, vault', () => {
    const ids = collected.commands.map((one) => one.id)

    expect(ids.indexOf('app:note.create')).toBeLessThan(ids.indexOf('app:folder.create'))
    expect(ids.indexOf('app:folder.create')).toBeLessThan(ids.indexOf('app:tab.close'))
    expect(ids.indexOf('app:tab.close')).toBeLessThan(ids.indexOf('app:vault.search'))
    expect(ids.indexOf('app:settings.open')).toBeLessThan(ids.indexOf('app:file.open#note'))
  })

  it('hold each id once', () => {
    const ids = collected.commands.map((one) => one.id)

    expect(new Set(ids).size).toBe(ids.length)
  })

  it('keep the rows of each group in the order they were drawn before the features declared them', () => {
    const byGroup = (group: string) =>
      collected.commands.filter((one) => one.group === group).map((one) => one.id)

    expect(byGroup('note')).toStrictEqual([
      'app:file.open',
      'app:file.open#beside',
      'app:file.reveal',
      'app:note.createChild',
      'app:note.createParent',
      'app:note.createJump',
      'app:note.rename',
      'app:file.remove',
      'app:file.copyPath',
    ])
    expect(byGroup('window')).toStrictEqual([
      'app:note.create',
      'app:folder.create',
      'app:tab.close',
      'app:vault.search',
      'app:tab.detach',
      'app:tab.unlink',
      'app:tab.moveToWindow',
      'app:tab.link',
    ])
    expect(byGroup('file')).toStrictEqual([
      'app:file.download',
      'app:file.dropDownload',
      'app:file.open#document',
      'app:version.delete',
    ])
    expect(byGroup('settings')).toStrictEqual(['app:settings.open', 'app:plugin.enable'])
    expect(byGroup('vault')).toStrictEqual([
      'app:file.open#note',
      'app:vault.open',
      'app:vault.create',
      'app:vault.rename',
      'app:vault.remove',
      'app:vault.erase',
      'app:trash.empty',
    ])
  })
})

describe('the commands of the editor', () => {
  const commands = createAppCommands()

  it('are offered under the titles that say what each does', () => {
    const titleById = Object.fromEntries(commands.map((one) => [one.id, one.text]))

    expect(titleById).toStrictEqual(TITLES)
  })
})

describe('the icon a command is drawn with', () => {
  it('is there for every command the palette draws', () => {
    for (const one of createAppCommands()) expect(findIcon(one.id), one.id).not.toBeNull()
  })

  it('is there for declared plugin commands and plugin settings, with distinct icons', () => {
    expect(findIcon('org.example.custom:task.run')).not.toBeNull()
    expect(findIcon('setting:org.example.custom:toggle')).not.toBeNull()
    expect(findIcon(COMMAND.openSettings)).not.toBe(findIcon('setting:org.example.custom:toggle'))
    expect(createNamedIcon('layers')).not.toBe(createNamedIcon('layout-template'))
    expect(createNamedIcon('audio-lines')).not.toBe(createNamedIcon('waypoints'))
  })

  it('is nothing for a command of the window that no icon is kept for', () => {
    expect(findIcon(COMMAND.moveFile)).toBeNull()
    expect(findIcon('mode:dark')).toBeNull()
  })

  it('is nothing for an identity no list carries', () => {
    expect(findIcon('constructor')).toBeNull()
    expect(findIcon('nothing of the sort')).toBeNull()
  })
})

describe('every key the application holds', () => {
  it('names a row the palette has, unless it opens a palette', () => {
    const recognized = new Set(createAppCommands(APPLE).map((one) => one.id))
    for (const one of appKeys) expect(recognized.has(one.command)).toBe(true)
  })

  it('is drawn on the row of the command it names', () => {
    const commands = createAppCommands(APPLE)
    for (const one of appKeys) {
      const row = commands.find((command) => command.id === one.command)
      expect(row?.keys).toEqual(createRowKeys(one.command, APPLE).keys)
    }
  })
})
