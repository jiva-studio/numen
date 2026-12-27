import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { describe, it } from 'node:test'
import { readRegistrations } from '../../../../shared/registrations.mjs'
import { findIncompleteCommands, findUnmatchedCommands, findWrongRegistrations } from './check.mjs'

const listSymbols = (findings) => findings.map((one) => one.symbol)

describe('the commands a manifest declares', () => {
  const findSymbols = (document) => listSymbols(findIncompleteCommands([{ name: 'views-lamp', document }]))

  it('passes a command with a title and an icon name, and a manifest without commands', () => {
    assert.deepEqual(findSymbols({ contributes: { commands: [{ id: 'lamp.light', title: 'Light', icon: 'lamp-2' }] } }), [])
    assert.deepEqual(findSymbols({}), [])
  })

  it('fails commands at the top level', () => {
    assert.deepEqual(findSymbols({ commands: [] }), ['declares commands at the top level'])
  })

  it('fails a command without a title, without an icon and with an icon that is no name', () => {
    const commands = [
      { id: 'lamp.light', icon: 'lamp' },
      { id: 'lamp.dim', title: 'Dim' },
      { id: 'lamp.trim', title: 'Trim', icon: '<svg/>' },
    ]
    assert.deepEqual(findSymbols({ contributes: { commands } }), [
      'lamp.light has no title',
      'lamp.dim has no icon name',
      'lamp.trim has no icon name',
    ])
  })
})

describe('the commands a frontend registers', () => {
  const findSymbols = (source) =>
    listSymbols(findWrongRegistrations(readRegistrations(source).map((one) => ({ file: 'plugins/views-lamp/frontend/index.ts', ...one }))))

  it('passes an id and a handler, with items and without', () => {
    assert.deepEqual(findSymbols("register.addCommand({ id: 'lamp.light', handler })\nregister.addCommand({ listItems, id: 'lamp.dim', handler })"), [])
  })

  it('fails another option, a missing handler and options it cannot read', () => {
    const source = [
      "register.addCommand({ id: 'lamp.light', handler, title: 'Light' })",
      "register.addCommand({ id: 'lamp.dim', listItems })",
      'register.addCommand(build())',
    ].join('\n')
    assert.deepEqual(findSymbols(source), [
      'registers a command with id, handler, title',
      'registers a command with id, listItems',
      'registers a command with options the check cannot read',
    ])
  })
})

describe('the handlers of the declared commands', () => {
  it('fails a declared command without a handler and a handler that is not declared', () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'plugin-commands-'))
    try {
      const frontend = path.join(root, 'views-lamp', 'frontend')
      fs.mkdirSync(frontend, { recursive: true })
      fs.writeFileSync(
        path.join(root, 'views-lamp', 'manifest.json'),
        JSON.stringify({
          id: 'md.numen.views.lamp',
          name: 'Lamp',
          version: '0.0.0',
          contributes: { commands: [{ id: 'lamp.light' }, { id: 'lamp.dim' }] },
        }),
      )
      const file = path.join(frontend, 'index.ts')
      fs.writeFileSync(file, "register.addCommand({ id: 'lamp.light', handler })\nregister.addCommand({ id: 'lamp.trim', handler })\n")
      assert.deepEqual(findUnmatchedCommands(root), [
        {
          file: 'plugins/views-lamp/manifest.json',
          line: 1,
          symbol: `command "lamp.trim" is registered in frontend (${file}), missing from manifest`,
        },
        {
          file: 'plugins/views-lamp/manifest.json',
          line: 1,
          symbol: 'command "lamp.dim" is declared in manifest.contributes.commands, missing handler in code',
        },
      ])
    } finally {
      fs.rmSync(root, { recursive: true, force: true })
    }
  })
})
