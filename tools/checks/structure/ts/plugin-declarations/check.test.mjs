import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { getGoReferences } from '../../../lib/graph.mjs'
import { findTabMismatches, findUnreadSettings, listBackendFiles, readFrontendSource } from './check.mjs'

const listSymbols = (findings) => findings.map((one) => `${one.file} ${one.symbol}`)

const readScript = (text) => readFrontendSource('index.ts', text)

describe('the tab kinds of a manifest', () => {
  const createPlugin = (kinds, ...frontend) => ({ name: 'views-lamp', document: { contributes: { tabKinds: kinds.map((kind) => ({ kind })) } }, frontend: frontend.map(readScript) })

  it('passes the kinds the frontend registers, a reader under its own id, and a frontend that registers no tab', () => {
    const plugins = [
      createPlugin(['lamp'], "register.addTabKind({ kind: 'lamp' })"),
      createPlugin(['reader:wick'], 'const ID = "wick"', 'register.addReader({ id: ID })'),
      createPlugin(['lamp'], "plugin.register.addTabKind<Lamp>(createLamp())", "const kind = 'lamp'"),
      createPlugin([], 'register.addCommand({})', '// register.addTabKind(lamp)', "const text = 'register.addReader()'", 'lamps.addReader({})'),
    ]
    assert.deepEqual(findTabMismatches(plugins), [])
  })

  it('fails a frontend that registers a tab the manifest leaves out', () => {
    const plugins = [createPlugin([], "register.addTabKind({ kind: 'lamp' })"), { name: 'views-wick', document: {}, frontend: [readScript("register.addReader({ id: 'wick' })")] }]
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

describe('a tab kind the frontend names only in a comment', () => {
  it('fails', () => {
    const plugin = { name: 'views-lamp', document: { contributes: { tabKinds: [{ kind: 'lamp' }] } }, frontend: [readScript("// The kind 'lamp'.\nregister.addTabKind(create())")] }
    assert.deepEqual(listSymbols(findTabMismatches([plugin])), [
      'plugins/views-lamp/manifest.json declares the tab kind lamp, which the frontend does not register',
    ])
  })
})

describe('a component of a frontend', () => {
  it('gives the registration and the literals of its script and the literals of its template, and none of its comments', () => {
    const text = [
      '<script setup lang="ts">',
      "// The setting 'oil'.",
      "register.addTabKind({ kind: 'lamp' })",
      '</script>',
      '<template>',
      "  <!-- 'wick' -->",
      "  <p>{{ values['glow'] }}</p>",
      '</template>',
    ].join('\n')
    assert.deepEqual(readFrontendSource('Lamp.vue', text), { hasTab: true, literals: ['lamp', 'glow'] })
  })
})

describe('the settings of a manifest', () => {
  const createPlugin = (settings, sources, contributes) => ({
    name: 'views-lamp',
    document: { id: 'org.example.lamp', settings, contributes },
    literals: new Set(sources.flatMap((source) => readScript(source).literals)),
  })
  const findUnreadKeys = (...args) => listSymbols(findUnreadSettings([createPlugin(...args)])).map((one) => one.split(' ')[4].replace(',', ''))

  it('passes a key a source names in any quotes', () => {
    assert.deepEqual(findUnreadKeys([{ key: 'glow' }, { key: 'oil' }, { key: 'wick' }], ['values["glow"]', "const oil = 'oil'", '`wick`']), [])
  })

  it('fails a key no source names, and a key that is a part of another word', () => {
    assert.deepEqual(findUnreadKeys([{ key: 'glow' }, { key: 'oil' }], ['values["glow"]', 'const oil = "oils"']), ['oil'])
  })

  it('fails a key a comment of a script or of a Go file names, and passes a key a Go literal names', () => {
    const settings = [{ key: 'glow' }, { key: 'oil' }]
    assert.deepEqual(findUnreadKeys(settings, ["// The key 'glow'.\n/* \"oil\" */"]), ['glow', 'oil'])
    const { literals } = getGoReferences('package lamp\n\n// The key "glow".\nvar oil = values["oil"]\n')
    const plugin = { ...createPlugin(settings, []), literals: new Set(literals.map((one) => one.value)) }
    assert.deepEqual(listSymbols(findUnreadSettings([plugin])), ['plugins/views-lamp/manifest.json declares the setting glow, which nothing the plugin is built from reads'])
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
