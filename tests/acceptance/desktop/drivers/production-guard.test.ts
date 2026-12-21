import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { CLOSED_ADDRESS, expectNoPublicRequests, getPinnedServers, isPublicHost, PINNED_SERVERS, recordRequest, takePublicRequests } from './production-guard.js'

const PLUGINS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../plugins')

interface Manifest {
  readonly id: string
  readonly settings?: readonly { readonly key: string; readonly default?: unknown }[]
}

/** Each setting of a plugin of the repository whose default is the address of a public server of Numen, as plugin id and key. */
const readPublicDefaults = (): string[] =>
  fs
    .readdirSync(PLUGINS)
    .map((folder) => path.join(PLUGINS, folder, 'manifest.json'))
    .filter((file) => fs.existsSync(file))
    .flatMap((file) => {
      const manifest = JSON.parse(fs.readFileSync(file, 'utf8')) as Manifest
      return (manifest.settings ?? []).flatMap((setting) => {
        const address = typeof setting.default === 'string' ? URL.parse(setting.default) : null
        return address !== null && isPublicHost(address.host) ? [`${manifest.id} ${setting.key}`] : []
      })
    })

describe('PINNED_SERVERS', () => {
  it('names every plugin setting whose default is a public server of Numen', () => {
    const pinned = Object.entries(PINNED_SERVERS).flatMap(([plugin, servers]) => Object.keys(servers).map((key) => `${plugin} ${key}`))
    expect(pinned.sort()).toEqual(readPublicDefaults().sort())
  })
})

describe('getPinnedServers', () => {
  it('keeps the address a scenario names and pins the rest to the closed port', () => {
    const pinned = getPinnedServers({ 'md.numen.sync': { server: 'http://127.0.0.1:18787', syncIntervalSeconds: 1 } })
    expect(pinned['md.numen.sync']).toEqual({ server: 'http://127.0.0.1:18787', signInServer: CLOSED_ADDRESS, syncIntervalSeconds: 1 })
    expect(pinned['md.numen.compute']).toEqual({ server: CLOSED_ADDRESS, signInServer: CLOSED_ADDRESS })
  })
})

describe('isPublicHost', () => {
  it('takes numen.md and its subdomains, with or without a port', () => {
    expect(isPublicHost('account.numen.md:443')).toBe(true)
    expect(isPublicHost('numen.md')).toBe(true)
    expect(isPublicHost('Sync.Numen.MD.')).toBe(true)
  })

  it('leaves other hosts', () => {
    expect(isPublicHost('numen.dev')).toBe(false)
    expect(isPublicHost('127.0.0.1:18792')).toBe(false)
    expect(isPublicHost('notnumen.md')).toBe(false)
  })
})

describe('expectNoPublicRequests', () => {
  it('fails on a request to a public server and forgets it', () => {
    takePublicRequests()
    recordRequest('example.com:443', 'https://example.com:443')
    recordRequest('account.numen.md:443', 'https://account.numen.md:443')
    expect(() => expectNoPublicRequests()).toThrow('https://account.numen.md:443')
    expect(() => expectNoPublicRequests()).not.toThrow()
  })
})
