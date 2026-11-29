import { afterEach, describe, expect, it, vi } from 'vitest'
import { BucketTransfer } from './bucketTransfer.js'
import type { IdentityDriver } from './identity.js'
import { ENV_OWN_STACK, OwnStack } from './own-stack.js'
import type { Scenario } from './scenario.js'
import { ENV_ROOT_KEY, ENV_URL, NO_STACK_MESSAGE } from './sync-stack.js'
import { getIntervalSeconds, parsePlans } from '../support/syncArguments.js'
import { findBackendPids, findChildBackendPids, SYNC_PLUGIN, SyncDriver } from './sync.js'

const LISTING = [
  '    1 /sbin/init',
  ' 4242 /home/p/.local/share/numen/plugins/md.numen.tools.sync/bin/tools-sync',
  ' 4243 /home/p/.local/share/numen/plugins/md.numen.tools.sync/bin/tools-sync --flag',
  ' 4300 /home/p/plugins/tools-sync/bin/syncaccount seed',
  ' 4400 grep tools-sync',
].join('\n')

describe('findBackendPids', () => {
  it('finds the processes whose program is the backend file of the plugin', () => {
    expect(findBackendPids(LISTING, 'tools-sync')).toStrictEqual([4242, 4243])
  })

  it('finds none where no process runs the file', () => {
    expect(findBackendPids(LISTING, 'tools-other')).toStrictEqual([])
    expect(findBackendPids('', 'tools-sync')).toStrictEqual([])
  })
})

describe('findChildBackendPids', () => {
  it('finds only the sync backend started by the selected computer', () => {
    const processes = [
      ' 105 102 /tmp/first/plugins/tools-sync/bin/tools-sync --flag',
      ' 102 101 /tmp/first/numen-debug',
      ' 110 107 /tmp/second/plugins/tools-sync/bin/tools-sync',
      ' 107 1 /tmp/second/numen-debug',
      ' 109 101 /tmp/first/plugins/tools-logs/bin/tools-logs',
      ' 101 1 /tmp/first/numen-debug',
    ].join('\n')

    expect(findChildBackendPids(processes, 101, 'tools-sync')).toEqual([105])
    expect(findChildBackendPids(processes, 107, 'tools-sync')).toEqual([110])
    expect(findChildBackendPids(processes, 200, 'tools-sync')).toEqual([])
  })
})

describe('parsePlans', () => {
  it('reads the plans of a list joined by commas and and', () => {
    expect(parsePlans('"Basic" with 10 GB, "Plus" with 100 GB and "Pro" with 250 GB')).toStrictEqual([
      { name: 'Basic', gigabytes: 10 },
      { name: 'Plus', gigabytes: 100 },
      { name: 'Pro', gigabytes: 250 },
    ])
  })

  it('reads one plan', () => {
    expect(parsePlans('"Basic" with 10 GB')).toStrictEqual([{ name: 'Basic', gigabytes: 10 }])
  })
})

describe('getIntervalSeconds', () => {
  it('reads the units a scenario names', () => {
    expect(getIntervalSeconds('1 second')).toBe(1)
    expect(getIntervalSeconds('1 hour')).toBe(3600)
  })

  it('refuses a text that is not a number of a unit', () => {
    expect(() => getIntervalSeconds('often')).toThrow('does not name an interval')
  })
})

describe('stand isolation', () => {
  const initialKey = '1'.repeat(64)
  const currentKey = '2'.repeat(64)

  const createDriver = () => {
    vi.stubEnv(ENV_OWN_STACK, 'test')
    vi.stubEnv(ENV_URL, 'http://127.0.0.1:18787')
    vi.stubEnv(ENV_ROOT_KEY, initialKey)
    const scenario = { setPluginSetting: vi.fn(), usePlaintextKeyFile: vi.fn() }
    const sync = new SyncDriver(scenario as unknown as Scenario, {} as IdentityDriver)
    return { sync, scenario }
  }

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllEnvs()
  })

  it('uses the current key and reuses the stand after observing a file transfer', async () => {
    vi.spyOn(OwnStack.prototype, 'readRootKey').mockResolvedValue(currentKey)
    const reset = vi.spyOn(OwnStack.prototype, 'resetServer').mockResolvedValue(undefined)
    const record = vi.spyOn(BucketTransfer.prototype, 'recordFile').mockResolvedValue(undefined)
    const { sync, scenario } = createDriver()

    await sync.start()
    await sync.recordFileTransfer('file.pdf', 100)
    await sync.remove()
    await sync.resetStand()

    expect(scenario.setPluginSetting).toHaveBeenCalledWith(SYNC_PLUGIN, 'epochRootKey', currentKey)
    expect(record).toHaveBeenCalledWith('file.pdf', 100)
    expect(reset).not.toHaveBeenCalled()
  })

  it('requires the disposable server before a stand application starts', async () => {
    const { sync, scenario } = createDriver()
    vi.stubEnv(ENV_URL, undefined)

    await expect(sync.prepareStand()).rejects.toThrow(NO_STACK_MESSAGE)
    expect(scenario.setPluginSetting).not.toHaveBeenCalled()
  })

  it('routes stand profiles before startup and lets the scenario choose storage', async () => {
    const readRootKey = vi.spyOn(OwnStack.prototype, 'readRootKey').mockResolvedValue(currentKey)
    const { sync, scenario } = createDriver()
    const second = { setPluginSetting: vi.fn(), usePlaintextKeyFile: vi.fn() }

    await sync.prepareStand()
    expect(scenario.usePlaintextKeyFile).not.toHaveBeenCalled()
    await sync.start()
    sync.setPlugin(second as unknown as Scenario)

    for (const profile of [scenario, second]) {
      expect(profile.setPluginSetting).toHaveBeenCalledWith(SYNC_PLUGIN, 'server', 'http://127.0.0.1:18787')
      expect(profile.setPluginSetting).toHaveBeenCalledWith(SYNC_PLUGIN, 'epochRootKey', currentKey)
      expect(profile.setPluginSetting).not.toHaveBeenCalledWith(SYNC_PLUGIN, 'downloadOnDemand', expect.anything())
      expect(profile.usePlaintextKeyFile).toHaveBeenCalledOnce()
    }
    expect(readRootKey).toHaveBeenCalledOnce()
  })

  it('downloads at once on both computers when the scenario asks for it', async () => {
    vi.spyOn(OwnStack.prototype, 'readRootKey').mockResolvedValue(currentKey)
    const { sync, scenario } = createDriver()
    const second = { setPluginSetting: vi.fn(), usePlaintextKeyFile: vi.fn() }

    await sync.prepareStand()
    sync.downloadFilesAtOnce()
    sync.setPlugin(second as unknown as Scenario)

    for (const profile of [scenario, second]) {
      expect(profile.setPluginSetting).toHaveBeenCalledWith(SYNC_PLUGIN, 'downloadOnDemand', false)
    }
  })

  it('recreates the stand after a server control step fails', async () => {
    const reset = vi.spyOn(OwnStack.prototype, 'resetServer').mockResolvedValue(undefined)
    vi.spyOn(OwnStack.prototype, 'stopServer').mockRejectedValue(new Error('the server did not stop'))
    const { sync } = createDriver()

    await expect(sync.pause()).rejects.toThrow('the server did not stop')
    await sync.remove()
    expect(reset).not.toHaveBeenCalled()
    await sync.resetStand()

    expect(reset).toHaveBeenCalledOnce()
  })
})
