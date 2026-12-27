/** The commands of the window, run with the dependencies of the window. */
import { describe, expect, it } from 'vitest'
import { COMMAND } from '@/shared/model/command'
import { PALETTE_WORDS } from '@/features/command-palette'
import {
  listCards,
  getWindowParts,
  mountWindow,
  mountWindowWithPalette,
  requests,
  settle,
  submitPalette,
  enterPaletteText,
} from '@/testing/window'

describe('a command run through the palette of the window', () => {
  it('is carried out by the handler registered for it', async () => {
    const window = await mountWindowWithPalette()
    const { palette } = getWindowParts(window)

    palette.runCommand(COMMAND.createNote, palette.getTarget())
    await settle()
    await enterPaletteText('Entropy')
    await submitPalette()

    expect(requests.made).toStrictEqual(['Entropy'])
  })

  it('is written as a message of the window where the command is not offered over the target', async () => {
    const window = await mountWindow()
    const { palette } = getWindowParts(window)

    palette.runCommand(COMMAND.openFile, { ...palette.getTarget(), path: '' })
    await settle()

    expect(listCards().join(' ')).toContain(PALETTE_WORDS.noNote)
  })
})

describe('the files a plugin is provided', () => {
  it('run their commands with the dependencies of the window', async () => {
    const window = await mountWindow()
    const { pluginHost } = getWindowParts(window)

    await pluginHost.contextHost.vault.getFiles()?.createFolder('Zoology')

    expect(requests.folders).toStrictEqual(['Zoology'])
  })
})
