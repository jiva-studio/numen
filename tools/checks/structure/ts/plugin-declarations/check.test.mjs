import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findTabMismatches, findUnreadSettings, listBackendFiles } from './check.mjs'

const listSymbols = (findings) => findings.map((one) => `${one.file} ${one.symbol}`)

describe('the tab kinds of a manifest', () => {
  const createPlugin = (kinds, ...frontend) => ({ name: 'views-lamp', document: { contributes: { tabKinds: kinds.map((kind) => ({ kind })) } }, frontend })

  it('passes the kinds the frontend registers, a reader under its own id, and a frontend that registers no tab', () => {
    const plugins = [
      createPlugin(['lamp'], "register.addTabKind({ kind: 'lamp' })"),
      createPlugin(['reader:wick'], 'const ID = "wick"', 'register.addReader({ id: ID })'),
      createPlugin([], 'register.addCommand({})'),
    ]
    assert.deepEqual(findTabMismatches(plugins), [])
  })

  it('fails a frontend that registers a tab the manifest leaves out', () => {
    const plugins = [createPlugin([], "register.addTabKind({ kind: 'lamp' })"), { name: 'views-wick', document: {}, frontend: ["register.addReader({ id: 'wick' })"] }]
    assert.deepEqual(listSymbols(findTabMismatches(plugins)), [
      'plugins/views-lamp/manifest.json declares no contributes.tabKinds, and the frontend registers a tab',
      'plugins/views-wick/manifest.json declares no contributes.tabKinds, and the frontend registers a tab',
    ])
  })

  it('fails a declared kind the frontend does not name', () => {
    assert.deepEqual(listSymbols(findTabMismatches([createPlugin(['lamp', 'reader:wick'], "register.addTabKind({ kind: 'lamp' })", "'reader:wick-2'")])), [
      'plugins/views-lamp/manifest.json declares the tab kind reader:wick, which the frontend does not register',
    ])
  })
})

describe('the settings of a manifest', () => {
  const createPlugin = (settings, sources, contributes) => ({ name: 'views-lamp', document: { id: 'org.example.lamp', settings, contributes }, sources })
  const findUnreadKeys = (...args) => listSymbols(findUnreadSettings([createPlugin(...args)])).map((one) => one.split(' ')[4].replace(',', ''))

  it('passes a key a source names in any quotes', () => {
    assert.deepEqual(findUnreadKeys([{ key: 'glow' }, { key: 'oil' }, { key: 'wick' }], ['values["glow"]', "const oil = 'oil'", '`wick`']), [])
  })

  it('fails a key no source names, and a key that is a part of another word', () => {
    assert.deepEqual(findUnreadKeys([{ key: 'glow' }, { key: 'oil' }], ['values["glow"]', 'const oil = "oils"']), ['oil'])
  })

  it('passes the rows and the slots the host reads', () => {
    assert.deepEqual(findUnreadKeys([{ key: 'rows', type: 'connections' }, { key: 'places', type: 'slots' }], []), [])
  })

  it('passes a key a condition of a trigger or a handler reads', () => {
    const contributes = { triggers: [{ when: 'config.org.example.lamp.isLit == true' }], handlers: [{}, { when: 'config.org.example.lamp.glow > 1' }] }
    assert.deepEqual(findUnreadKeys([{ key: 'isLit' }, { key: 'glow' }, { key: 'oil' }], [], contributes), ['oil'])
  })
})

describe('the files a backend is built from', () => {
  it('are its own at any depth and the packages of the repository they import, without the folders below those', () => {
    const root = 'github.com/jiva-studio/numen/'
    const imports = {
      'plugins/lamp/backend/service/glow.go': ['fmt', `${root}libs/oil`, `${root}plugins/lamp/backend/wick`],
      'libs/oil/oil.go': [`${root}libs/flask`],
      'libs/flask/flask.go': [`${root}libs/oil`],
    }
    const files = [
      'libs/flask/flask.go',
      'libs/oil/deep/deep.go',
      'libs/oil/oil.go',
      'libs/other/other.go',
      'plugins/lamp/backend/main.go',
      'plugins/lamp/backend/service/glow.go',
      'plugins/lamp/backend/wick/wick.go',
      'plugins/lamp/manifest.go',
    ]
    assert.deepEqual(listBackendFiles('plugins/lamp/backend', files, (file) => imports[file] ?? []).sort(), [
      'libs/flask/flask.go',
      'libs/oil/oil.go',
      'plugins/lamp/backend/main.go',
      'plugins/lamp/backend/service/glow.go',
      'plugins/lamp/backend/wick/wick.go',
    ])
  })
})
