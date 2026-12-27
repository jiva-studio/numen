import type * as childProcess from 'node:child_process'
import { test, type TestInfo } from 'playwright/test'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { BucketTransfer } from './bucketTransfer.js'
import type { IdentityDriver } from './identity.js'
import { ENV_OWN_STACK, OwnStack } from './own-stack.js'
import type { Scenario } from './scenario.js'
import { ENV_ACCOUNT_URL, ENV_ROOT_KEY, ENV_URL, NO_STACK_MESSAGE } from './sync-stack.js'
import { getIntervalSeconds, parsePlans } from '../support/syncArguments.js'
import { findBackendPids, findChildBackendPids } from './backend-processes.js'
import { SYNC_PLUGIN, SyncDriver } from './sync.js'

const execFileMock = vi.hoisted(() => vi.fn())
vi.mock('node:child_process', async (importOriginal) => {
  const actual = await importOriginal<typeof childProcess>()
  return { ...actual, execFile: execFileMock }
})

const LISTING = [
  '    1 /sbin/init',
  ' 4242 /home/p/.local/share/numen/plugins/md.numen.sync/bin/numen-sync',
  ' 4243 /home/p/.local/share/numen/plugins/md.numen.sync/bin/numen-sync --flag',
  ' 4300 /home/p/plugins/numen-sync/bin/syncaccount seed',
  ' 4400 grep numen-sync',
].join('\n')

describe('findBackendPids', () => {
  it('finds the processes whose program is the backend file of the plugin', () => {
    expect(findBackendPids(LISTING, 'numen-sync')).toStrictEqual([4242, 4243])
  })

  it('finds none where no process runs the file', () => {
    expect(findBackendPids(LISTING, 'tools-other')).toStrictEqual([])
    expect(findBackendPids('', 'numen-sync')).toStrictEqual([])
  })
})

describe('findChildBackendPids', () => {
  it('finds only the sync backend started by the selected computer', () => {
    const processes = [
      ' 105 102 /tmp/first/plugins/numen-sync/bin/numen-sync --flag',
      ' 102 101 /tmp/first/numen-notes-debug',
      ' 110 107 /tmp/second/plugins/numen-sync/bin/numen-sync',
      ' 107 1 /tmp/second/numen-notes-debug',
      ' 109 101 /tmp/first/plugins/tools-logs/bin/tools-logs',
      ' 101 1 /tmp/first/numen-notes-debug',
    ].join('\n')

    expect(findChildBackendPids(processes, 101, 'numen-sync')).toEqual([105])
    expect(findChildBackendPids(processes, 107, 'numen-sync')).toEqual([110])
    expect(findChildBackendPids(processes, 200, 'numen-sync')).toEqual([])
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
    vi.stubEnv(ENV_ACCOUNT_URL, 'http://127.0.0.1:18792')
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
      expect(profile.setPluginSetting).toHaveBeenCalledWith(SYNC_PLUGIN, 'signInServer', 'http://127.0.0.1:18792')
      expect(profile.setPluginSetting).toHaveBeenCalledWith('md.numen.account', 'server', 'http://127.0.0.1:18792')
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

  it('makes the stand anew when it cannot be put back', async () => {
    vi.spyOn(OwnStack.prototype, 'stopServer').mockResolvedValue(undefined)
    vi.spyOn(OwnStack.prototype, 'resetServer').mockRejectedValue(new Error('the server did not start'))
    const recreate = vi.spyOn(OwnStack.prototype, 'recreateServer').mockResolvedValue(undefined)
    const attach = vi.fn()
    vi.spyOn(test, 'info').mockReturnValue({ attach } as unknown as TestInfo)
    const { sync } = createDriver()

    await sync.pause()
    await sync.resetStand()

    expect(recreate).toHaveBeenCalledOnce()
    expect(attach).toHaveBeenCalledWith('stand-reset.log', expect.objectContaining({ body: 'Error: the server did not start' }))
  })

  it('runs a task given before the server runs again only once', async () => {
    const calls: string[] = []
    const record = (name: string) => (): Promise<void> => {
      calls.push(name)
      return Promise.resolve()
    }
    vi.spyOn(OwnStack.prototype, 'stopServer').mockResolvedValue(undefined)
    vi.spyOn(OwnStack.prototype, 'startServer').mockImplementation(record('start'))
    const { sync } = createDriver()

    await sync.pause()
    expect(sync.isServerStopped()).toBe(true)
    sync.runBeforeResume(record('task'))
    await sync.resume()
    expect(sync.isServerStopped()).toBe(false)
    await sync.resume()

    expect(calls).toEqual(['task', 'start', 'start'])
  })

  it('puts the stand back after a server control step fails', async () => {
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

type ExecFileCallback = (error: Error | null, result: { readonly stdout: string; readonly stderr: string }) => void

describe('endProcess', () => {
  const createScenario = (serverPid: number | undefined, backendPid: number, running: Set<number>): Scenario =>
    ({
      getServer: () => ({
        getPid: () => serverPid,
        readStreamHead: () =>
          Promise.resolve({
            processes: running.has(backendPid) ? [{ pluginId: SYNC_PLUGIN, startTimeUnixMs: String(backendPid) }] : [],
          }),
      }),
    }) as unknown as Scenario

  const stubProcessList = (): void => {
    execFileMock.mockImplementation((_file: string, args: readonly string[], callback: ExecFileCallback) => {
      const stdout = args.includes('pid=,ppid=,args=')
        ? [
            ' 101 1 /tmp/first/numen-notes-debug',
            ' 102 101 /tmp/first/numen-notes-debug',
            ' 105 102 /tmp/first/plugins/numen-sync/bin/numen-sync --flag',
            ' 107 1 /tmp/second/numen-notes-debug',
            ' 110 107 /tmp/second/plugins/numen-sync/bin/numen-sync',
          ].join('\n')
        : [
            ' 105 /tmp/first/plugins/numen-sync/bin/numen-sync --flag',
            ' 110 /tmp/second/plugins/numen-sync/bin/numen-sync',
          ].join('\n')
      callback(null, { stdout, stderr: '' })
    })
  }

  afterEach(() => {
    execFileMock.mockReset()
    vi.restoreAllMocks()
  })

  it('ends only the backend of the selected server when two servers run', async () => {
    stubProcessList()
    const running = new Set([105, 110])
    const kill = vi.spyOn(process, 'kill').mockImplementation((pid, signal) => {
      if (signal === 'SIGKILL') running.delete(pid)
      return true
    })
    const first = createScenario(101, 105, running)
    const sync = new SyncDriver(first, {} as IdentityDriver)

    await sync.endProcess('Numen Sync')

    expect(kill).toHaveBeenCalledTimes(1)
    expect(kill).toHaveBeenCalledWith(105, 'SIGKILL')
    expect(running.has(105)).toBe(false)
    expect(running.has(110)).toBe(true)
  })

  it('ends only the backend of a named second server when passed explicitly', async () => {
    stubProcessList()
    const running = new Set([105, 110])
    const kill = vi.spyOn(process, 'kill').mockImplementation((pid, signal) => {
      if (signal === 'SIGKILL') running.delete(pid)
      return true
    })
    const first = createScenario(101, 105, running)
    const second = createScenario(107, 110, running)
    const sync = new SyncDriver(first, {} as IdentityDriver)

    await sync.endProcess('Numen Sync', second)

    expect(kill).toHaveBeenCalledTimes(1)
    expect(kill).toHaveBeenCalledWith(110, 'SIGKILL')
    expect(running.has(105)).toBe(true)
    expect(running.has(110)).toBe(false)
  })

  it('refuses to kill any process when the server has no pid', async () => {
    stubProcessList()
    const running = new Set([105, 110])
    const kill = vi.spyOn(process, 'kill').mockImplementation(() => true)
    const stopped = createScenario(undefined, 105, running)
    const sync = new SyncDriver(stopped, {} as IdentityDriver)

    await expect(sync.endProcess('Numen Sync')).rejects.toThrow('no process of the backend of the plugin "Numen Sync" runs')
    expect(kill).not.toHaveBeenCalled()
    expect(running).toEqual(new Set([105, 110]))
  })
})
