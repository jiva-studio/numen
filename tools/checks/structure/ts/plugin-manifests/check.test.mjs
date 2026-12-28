import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findMisnamedPlugins, findPluginsWithoutReadme, findStampedVersions, findUnderscoredSettingKeys, findWrongEntrypoints } from './check.mjs'

const listFindings = (findings) => findings.map((one) => `${one.file} ${one.symbol}`)

describe('the version of a plugin of the tree', () => {
  it('passes the unstamped version, with a package.json that holds no version and with none', () => {
    const plugins = [
      { name: 'views-lamp', document: { version: '0.0.0' }, packageDocument: { name: 'lamp' } },
      { name: 'views-wick', document: { version: '0.0.0' } },
    ]
    assert.deepEqual(findStampedVersions(plugins), [])
  })

  it('fails a version in the manifest, and any version in the package.json', () => {
    const plugins = [
      { name: 'views-lamp', document: { version: '2026.12.1' } },
      { name: 'views-wick', document: { version: '0.0.0' }, packageDocument: { version: '0.0.0' } },
    ]
    assert.deepEqual(listFindings(findStampedVersions(plugins)), [
      'plugins/views-lamp/manifest.json holds the version 2026.12.1, not 0.0.0',
      'plugins/views-wick/package.json holds the version 0.0.0',
    ])
  })
})

describe('the setting keys of a plugin', () => {
  it('fails a key with an underscore, and passes the other keys and a manifest without settings', () => {
    const plugins = [
      { name: 'views-lamp', document: { settings: [{ key: 'glowColor' }, { key: 'glow_color' }] } },
      { name: 'views-wick', document: {} },
    ]
    assert.deepEqual(listFindings(findUnderscoredSettingKeys(plugins)), [
      'plugins/views-lamp/manifest.json the setting key glow_color contains an underscore',
    ])
  })
})

describe('the name of a plugin', () => {
  const countIssues = (name, id) => findMisnamedPlugins([{ name, document: { id } }]).length

  for (const [title, folder, id] of [
    ['a kebab folder', 'views-file-tree', 'md.numen.views.file.tree'],
    ['a dotted folder', 'views.file.tree', 'md.numen.views.file.tree'],
    ['a domain plugin', 'notes', 'md.numen.notes'],
    ['a plugin of a Numen service', 'numen-sync', 'md.numen.sync'],
    ['a camelCase segment of the id', 'views-title-bar', 'md.numen.views.titleBar'],
  ]) {
    it(`passes ${title}`, () => assert.equal(countIssues(folder, id), 0))
  }

  for (const [title, folder, id, issues] of [
    ['a folder that differs from the id', 'views-file-tree', 'md.numen.views.other', 1],
    ['an unknown kind', 'widgets-tree', 'md.numen.widgets.tree', 1],
    ['an id without the prefix', 'views-file-tree', 'views.file.tree', 2],
    ['a kind without a name', 'views', 'md.numen.views', 1],
    ['the kind of a Numen service in the id', 'numen-sync', 'md.numen.numen.sync', 1],
    ['the kind of a Numen service without a name', 'numen', 'md.numen.numen', 2],
    ['a camelCase folder', 'views-titleBar', 'md.numen.views.titleBar', 1],
  ]) {
    it(`fails ${title}`, () => assert.equal(countIssues(folder, id), issues))
  }
})

describe('the entrypoint of a backend', () => {
  it('fails another binary than bin/<folder>, and passes the built one and a plugin without a backend', () => {
    const plugins = [
      { name: 'numen-lamp', document: { backend: { entrypoint: 'bin/numen-lamp' } }, hasBackend: true },
      { name: 'numen-wick', document: { backend: { entrypoint: 'bin/wick' } }, hasBackend: true },
      { name: 'numen-oil', document: { backend: { entrypoint: 'numen-oil' } }, hasBackend: true },
      { name: 'numen-flame', document: {}, hasBackend: true },
      { name: 'views-lamp', document: {}, hasBackend: false },
    ]
    assert.deepEqual(listFindings(findWrongEntrypoints(plugins)), [
      'plugins/numen-wick/manifest.json the backend entrypoint is bin/wick, not bin/numen-wick',
      'plugins/numen-oil/manifest.json the backend entrypoint is numen-oil, not bin/numen-oil',
      'plugins/numen-flame/manifest.json the backend entrypoint is undefined, not bin/numen-flame',
    ])
  })
})

describe('the README.md of a plugin', () => {
  it('fails a plugin whose folder holds none', () => {
    const files = ['plugins/views-lamp/README.md', 'plugins/views-wick/frontend/README.md']
    assert.deepEqual(listFindings(findPluginsWithoutReadme([{ name: 'views-lamp' }, { name: 'views-wick' }], files)), ['plugins/views-wick has no README.md'])
  })
})
