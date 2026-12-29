import { describe, expect, it } from 'vitest'
import { parsePluginDumps } from './goroutine-dumps.js'

const createLine = (plugin: string, message: string, source = 'plugin'): string =>
  JSON.stringify({ time: '2026-03-14T09:30:00Z', level: 'warning', source, message, properties: { plugin } })

describe('parsePluginDumps', () => {
  it('keeps the lines of each plugin from its dump on, apart from the lines of the others', () => {
    const log = [
      'numen debug server listening on https://127.0.0.1:4000',
      createLine('md.numen.sync', 'an earlier line'),
      createLine('md.numen.sync', 'SIGQUIT: quit'),
      createLine('md.numen.account', 'SIGQUIT: quit'),
      createLine('md.numen.sync', 'goroutine 1 [chan receive]:'),
      createLine('md.numen.sync', 'Plugin exited', 'core'),
      createLine('md.numen.account', 'goroutine 7 [select]:'),
    ].join('\n')
    expect([...parsePluginDumps(log)]).toStrictEqual([
      ['md.numen.sync', 'SIGQUIT: quit\ngoroutine 1 [chan receive]:\n'],
      ['md.numen.account', 'SIGQUIT: quit\ngoroutine 7 [select]:\n'],
    ])
  })

  it('finds no dump of a plugin that wrote none', () => {
    expect(parsePluginDumps(createLine('md.numen.sync', 'a line')).size).toBe(0)
  })
})
