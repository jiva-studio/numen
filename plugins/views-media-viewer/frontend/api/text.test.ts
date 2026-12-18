/**
 * The text of a recording as the shared command `app:file.createText` creates it.
 */
import { describe, expect, it } from 'vitest'
import { createMockCommandsHost } from '@numen/plugin-sdk/testing'
import { createTextCommand } from './text'
import { CREATE_TEXT } from './createText'

const TARGET = { path: 'talks/Ants.mp3', title: 'Ants', isFolder: false, others: [], tab: '' }

describe('createTextCommand', () => {
  it('lists the handlers of the command over the file', async () => {
    const commands = createMockCommandsHost()
    commands.setItems(CREATE_TEXT, [{ id: 'md.numen.transcription', title: 'Transcribe' }])

    expect(await createTextCommand(() => commands).listTextItems('talks/Ants.mp3')).toStrictEqual([
      { id: 'md.numen.transcription', title: 'Transcribe' },
    ])
  })

  it('lists no handler where no plugin handles the command', async () => {
    const commands = createMockCommandsHost()

    expect(await createTextCommand(() => commands).listTextItems('talks/Ants.mp3')).toStrictEqual(
      [],
    )
    expect(await createTextCommand(() => undefined).listTextItems('talks/Ants.mp3')).toStrictEqual(
      [],
    )
  })

  it('runs the handler picked over the file', async () => {
    const commands = createMockCommandsHost()

    await createTextCommand(() => commands).createText('talks/Ants.mp3', 'md.numen.transcription')

    expect(commands.getRuns()).toStrictEqual([
      { command: 'app:file.createText', target: TARGET, itemId: 'md.numen.transcription' },
    ])
  })

  it('runs the command over the file', async () => {
    const commands = createMockCommandsHost()

    await createTextCommand(() => commands).createText('talks/Ants.mp3')

    expect(commands.getRuns()).toStrictEqual([
      { command: 'app:file.createText', target: TARGET, itemId: undefined },
    ])
  })
})
