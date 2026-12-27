import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findStampedVersions, findUnderscoredSettingKeys } from './check.mjs'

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
