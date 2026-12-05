/**
 * How the build puts the folder sharing of a plugin into its manifest and takes it out again.
 */
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { isSharingBuilt, writeSharingEntries } from './sharing.mjs'

const manifest = {
  id: 'md.numen.tools.sample',
  name: 'Sample',
  version: '1.0.0',
  targets: ['desktop.editor'],
  contributes: { commands: [{ id: 'vault.sync', title: 'Sync this vault', icon: 'refresh-cw' }] },
  settings: [{ key: 'server', type: 'string', title: 'Server', default: '' }],
}

const sharing = {
  contributes: {
    commands: [{ id: 'share.open', title: 'Share...', icon: 'share-2' }],
    slots: [{ slot: 'fileTree.context', command: 'share.open' }],
  },
  settings: [{ key: 'receivedFolder', type: 'string', title: 'Folder', default: '' }],
  settingsViews: [{ id: 'shares', title: 'Shared folders', tab: 'sync' }],
}

const withPlugin = (check) => {
  const root = mkdtempSync(join(tmpdir(), 'plugin-sharing-'))
  try {
    mkdirSync(join(root, 'tools-sample'))
    writeFileSync(join(root, 'tools-sample', 'manifest.json'), JSON.stringify(manifest))
    writeFileSync(join(root, 'tools-sample', 'sharing.json'), JSON.stringify(sharing))
    mkdirSync(join(root, 'tools-other'))
    writeFileSync(join(root, 'tools-other', 'manifest.json'), JSON.stringify(manifest))
    check(root, () => JSON.parse(readFileSync(join(root, 'tools-sample', 'manifest.json'), 'utf8')))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

test('sharing is built only where NUMEN_SHARING is 1', () => {
  assert.equal(isSharingBuilt({ NUMEN_SHARING: '1' }), true)
  assert.equal(isSharingBuilt({ NUMEN_SHARING: '0' }), false)
  assert.equal(isSharingBuilt({}), false)
})

test('a build with sharing adds the entries of sharing.json to the manifest', () =>
  withPlugin((root, read) => {
    assert.deepEqual(writeSharingEntries(root, true), ['tools-sample'])

    const built = read()
    assert.deepEqual(
      built.contributes.commands.map((one) => one.id),
      ['vault.sync', 'share.open'],
    )
    assert.deepEqual(built.contributes.slots, sharing.contributes.slots)
    assert.deepEqual(
      built.settings.map((one) => one.key),
      ['server', 'receivedFolder'],
    )
    assert.deepEqual(built.settingsViews, sharing.settingsViews)
  }))

test('a second build with sharing adds nothing twice', () =>
  withPlugin((root, read) => {
    writeSharingEntries(root, true)
    const first = read()

    writeSharingEntries(root, true)

    assert.deepEqual(read(), first)
  }))

test('a build without sharing takes the entries out of a manifest a build with sharing wrote', () =>
  withPlugin((root, read) => {
    writeSharingEntries(root, true)

    writeSharingEntries(root, false)

    assert.deepEqual(read(), manifest)
  }))

test('the manifest of the repository has no entry of its sharing.json', () => {
  const dir = join(import.meta.dirname, '../../plugins/tools-sync')
  const document = JSON.parse(readFileSync(join(dir, 'manifest.json'), 'utf8'))
  const entries = JSON.parse(readFileSync(join(dir, 'sharing.json'), 'utf8'))
  const ids = new Set(entries.contributes.commands.map((one) => one.id))
  const keys = new Set(entries.settings.map((one) => one.key))
  const views = new Set(entries.settingsViews.map((one) => one.id))

  assert.deepEqual(
    document.contributes.commands.filter((one) => ids.has(one.id)),
    [],
  )
  assert.deepEqual(
    document.contributes.slots.filter((one) => ids.has(one.command)),
    [],
  )
  assert.deepEqual(
    document.settings.filter((one) => keys.has(one.key)),
    [],
  )
  assert.deepEqual(
    document.settingsViews.filter((one) => views.has(one.id)),
    [],
  )
})
