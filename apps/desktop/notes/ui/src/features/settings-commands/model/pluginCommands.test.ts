/**
 * The command that turns a plugin on, which a health item of a plugin offers as its fix.
 */
import { describe, expect, it } from 'vitest'
import { ReportedError } from '@numen/result'
import type { CommandTarget } from '@/shared/model/command'
import { invoke } from '@/testing/invocation'
import { createPluginCommands } from './pluginCommands'

const front: CommandTarget = {
  tab: '',
  kind: '',
  path: '',
  title: '',
  file: '',
  vault: { id: 'physics', name: 'Physics' },
  isReady: true,
}

const setup = () => {
  const enabled: string[] = []
  const commands = createPluginCommands({
    enablePlugin: (pluginId) => {
      enabled.push(pluginId)
      return Promise.resolve()
    },
    writeMessage: () => undefined,
  })
  const run = (values?: Readonly<Record<string, string>>) =>
    commands.handlers['app:plugin.enable']?.({
      ...invoke('app:plugin.enable', front),
      ...(values ? { values } : {}),
    })
  return { commands, enabled, run }
}

describe('the command that enables a plugin', () => {
  it('is no row of the palette', () => {
    const { commands } = setup()
    const row = commands.commands.find((one) => one.id === 'app:plugin.enable')

    expect(row?.isAvailable(front, { canRun: () => true, reportCannotRun: () => undefined })).toBe(
      false,
    )
  })

  it('turns on the plugin its value names', async () => {
    const { enabled, run } = setup()

    await run({ plugin: 'md.numen.account' })

    expect(enabled).toStrictEqual(['md.numen.account'])
  })

  it('writes why the plugin could not be turned on', async () => {
    const messages: string[] = []
    const commands = createPluginCommands({
      enablePlugin: () => Promise.reject(new ReportedError('the settings are read-only')),
      writeMessage: (text) => {
        messages.push(text)
      },
    })

    await commands.handlers['app:plugin.enable']?.({
      ...invoke('app:plugin.enable', front),
      values: { plugin: 'md.numen.account' },
    })

    expect(messages).toStrictEqual(['the settings are read-only'])
  })

  it('turns on nothing without a plugin', async () => {
    const { enabled, run } = setup()

    await run()

    expect(enabled).toStrictEqual([])
  })
})
