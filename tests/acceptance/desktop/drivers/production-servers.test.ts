import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { afterEach, describe, expect, it } from 'vitest'
import {
  assertNoProductionServer,
  isProductionAddress,
  keepOffProduction,
  listProductionServers,
  UNREACHABLE_SERVER,
} from './production-servers.js'

const REPO_PLUGINS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../plugins')
const STAND = 'http://127.0.0.1:18792'

const folders: string[] = []

const writePlugins = (manifests: Record<string, unknown>): string => {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-plugins-'))
  folders.push(folder)
  for (const [name, manifest] of Object.entries(manifests)) {
    fs.mkdirSync(path.join(folder, name))
    fs.writeFileSync(path.join(folder, name, 'manifest.json'), JSON.stringify(manifest))
  }
  return folder
}

afterEach(() => {
  for (const folder of folders.splice(0)) fs.rmSync(folder, { recursive: true, force: true })
})

describe('isProductionAddress', () => {
  it('takes numen.md and every host under it', () => {
    expect(isProductionAddress('https://account.numen.md')).toBe(true)
    expect(isProductionAddress('https://numen.md/sync')).toBe(true)
    expect(isProductionAddress('wss://compute.numen.md/v1')).toBe(true)
  })

  it('leaves the stand, other hosts and plain words', () => {
    expect(isProductionAddress(STAND)).toBe(false)
    expect(isProductionAddress('https://notnumen.md')).toBe(false)
    expect(isProductionAddress('https://numen.md.example.org')).toBe(false)
    expect(isProductionAddress('account.numen.md')).toBe(false)
    expect(isProductionAddress(1)).toBe(false)
  })
})

describe('listProductionServers', () => {
  it('lists the settings whose default is a production server', () => {
    const folder = writePlugins({
      compute: {
        id: 'md.numen.compute',
        settings: [
          { key: 'server', default: 'https://compute.numen.md' },
          { key: 'signInServer', default: 'https://account.numen.md' },
          { key: 'transcribeAutomatically', default: false },
        ],
      },
      notes: { id: 'md.numen.notes', settings: [{ key: 'folder', default: 'notes' }] },
    })

    expect(listProductionServers(folder)).toEqual([
      { pluginId: 'md.numen.compute', key: 'server', address: 'https://compute.numen.md' },
      { pluginId: 'md.numen.compute', key: 'signInServer', address: 'https://account.numen.md' },
    ])
  })

  it('finds the sign-in servers of Numen Account, Sync and Compute in the plugins of the repository', () => {
    const found = listProductionServers(REPO_PLUGINS).map((server) => `${server.pluginId}.${server.key}`)

    expect(found).toEqual(expect.arrayContaining(['md.numen.account.server', 'md.numen.sync.signInServer', 'md.numen.compute.signInServer']))
  })
})

describe('keepOffProduction', () => {
  const servers = [
    { pluginId: 'md.numen.account', key: 'server', address: 'https://account.numen.md' },
    { pluginId: 'md.numen.compute', key: 'signInServer', address: 'https://account.numen.md' },
  ]

  it('points a server the scenario does not name at a closed local port', () => {
    expect(keepOffProduction(servers, {})).toEqual({
      'md.numen.account': { server: UNREACHABLE_SERVER },
      'md.numen.compute': { signInServer: UNREACHABLE_SERVER },
    })
  })

  it('keeps the stand a scenario names and its other settings', () => {
    expect(keepOffProduction(servers, { 'md.numen.account': { server: STAND }, 'md.numen.sync': { syncIntervalSeconds: 1 } })).toEqual({
      'md.numen.account': { server: STAND },
      'md.numen.compute': { signInServer: UNREACHABLE_SERVER },
      'md.numen.sync': { syncIntervalSeconds: 1 },
    })
  })
})

describe('assertNoProductionServer', () => {
  const servers = [{ pluginId: 'md.numen.compute', key: 'signInServer', address: 'https://account.numen.md' }]

  it('passes settings that name the stand or the closed port', () => {
    expect(() => assertNoProductionServer(servers, { v: 1, 'md.numen.compute': { signInServer: STAND } })).not.toThrow()
  })

  it('refuses a production server left at its default', () => {
    expect(() => assertNoProductionServer(servers, { v: 1, 'md.numen.compute': { server: STAND } })).toThrow(
      'md.numen.compute.signInServer = https://account.numen.md (the default)',
    )
  })

  it('refuses a production server a scenario names', () => {
    expect(() =>
      assertNoProductionServer(servers, { 'md.numen.compute': { signInServer: STAND }, 'md.numen.sync': { server: 'https://sync.numen.md' } }),
    ).toThrow('md.numen.sync.server = https://sync.numen.md')
  })
})
