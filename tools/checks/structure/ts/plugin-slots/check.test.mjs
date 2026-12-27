import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findUndocumentedSlots, findWrongSlotEntries, readEditorCommands } from './check.mjs'

const listSymbols = (findings) => findings.map((one) => one.symbol)

describe('the commands of the editor', () => {
  it('reads the ids of the table, and an icon name only from the declaration of a command', () => {
    const ids = [
      "const OTHER = { hidden: formatAppCommandId('lamp.hidden') }",
      'export const COMMAND = {',
      "  light: formatAppCommandId('lamp.light'),",
      "  dim: formatAppCommandId('lamp.dim'),",
      "  trim: formatAppCommandId('lamp.trim'),",
      '} as const',
    ].join('\n')
    const feature = [
      "const commands = [{ id: COMMAND.light, iconName: 'lamp-2' }, { id: COMMAND.dim, iconName: '<svg/>' }]",
      "const other = { id: OTHER.trim, iconName: 'lamp' }",
    ].join('\n')
    assert.deepEqual(
      [...readEditorCommands(ids, [feature])],
      [
        ['app:lamp.light', { hasIconName: true }],
        ['app:lamp.dim', { hasIconName: false }],
        ['app:lamp.trim', { hasIconName: false }],
      ],
    )
  })
})

describe('the slot entries of a plugin', () => {
  const application = {
    slots: ['titleBar.commands', 'statusBar.right'],
    sharedCommands: new Set(['app:file.createText']),
    editorCommands: new Map([
      ['app:note.create', { hasIconName: true }],
      ['app:note.trash', { hasIconName: false }],
    ]),
  }
  const commands = [{ id: 'lamp.light', icon: 'lamp' }, { id: 'lamp.dim' }]
  const findSymbols = (slots, others = []) =>
    listSymbols(findWrongSlotEntries([{ name: 'views-lamp', document: { contributes: { commands, slots } } }, ...others], application))

  it('passes a slot of the window, a slot point of another plugin and a submenu', () => {
    const tree = { name: 'views-tree', document: { contributes: { slotPoints: [{ slot: 'tree.context' }] } } }
    const slots = [
      { slot: 'statusBar.right', view: 'lamp-status' },
      { slot: 'tree.context', submenu: 'lamp.more' },
      { slot: 'lamp.more', command: 'lamp.dim' },
    ]
    assert.deepEqual(findSymbols(slots, [tree]), [])
  })

  it('fails an entry in an unknown place', () => {
    assert.deepEqual(findSymbols([{ slot: 'tree.context', view: 'lamp-status' }]), [
      'tree.context lamp-status is neither in a slot of the window, nor in a slot point nor in a submenu a plugin declares',
    ])
  })

  it('passes a command of the manifest, of the editor and a shared one', () => {
    const slots = ['lamp.dim', 'app:note.trash', 'app:file.createText'].map((command) => ({ slot: 'statusBar.right', command }))
    assert.deepEqual(findSymbols(slots), [])
  })

  it('fails a command that nobody declares', () => {
    const slots = ['lamp.trim', 'app:note.shred'].map((command) => ({ slot: 'statusBar.right', command }))
    assert.deepEqual(findSymbols(slots), [
      'statusBar.right lamp.trim is not declared by the manifest',
      'statusBar.right app:note.shred is neither a command of the editor nor a shared command',
    ])
  })

  it('fails a button of the title bar whose command has no icon name', () => {
    const slots = ['lamp.light', 'app:note.create', 'lamp.dim', 'app:note.trash', 'app:file.createText'].map((command) => ({
      slot: 'titleBar.commands',
      command,
    }))
    assert.deepEqual(findSymbols(slots), [
      'titleBar.commands lamp.dim has no icon name',
      'titleBar.commands app:note.trash has no icon name in the editor',
      'titleBar.commands app:file.createText has no icon name in the editor',
    ])
  })
})

describe('the slots in the plugin documentation', () => {
  const slots = ['titleBar', 'statusBar']

  it('passes a section that names every slot', () => {
    assert.deepEqual(findUndocumentedSlots('# Plugins\n\n## Slots\n\n`titleBar`\n\n### Points\n\n`statusBar`\n\n## Conditions\n', slots), [])
  })

  it('fails a slot named only outside the section, and every slot of a document without it', () => {
    assert.deepEqual(listSymbols(findUndocumentedSlots('`statusBar`\n\n## Slots\n\n`titleBar`\n\n## Conditions\n\n`statusBar`\n', slots)), [
      'the section "Slots" does not name statusBar',
    ])
    assert.equal(findUndocumentedSlots('`titleBar` and `statusBar`\n', slots).length, 2)
  })
})
