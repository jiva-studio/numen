/** Configures the sync server for a scenario and drives the server and the sync processes in that scenario. */
import { execFile } from 'node:child_process'
import path from 'node:path'
import { promisify } from 'node:util'
import { expect, test } from 'playwright/test'
import type { PlanSpec } from '../support/syncArguments.js'
import { removeSeed, makeSeed, type IdentitySeed } from './identity-seed.js'
import type { IdentityDriver } from './identity.js'
import { ENV_ROOT_KEY, expectTextNotStored, NO_STACK_MESSAGE, readDevices, readPlans, readStack, requireStack, sendSubscriptionStatus, type SyncStack } from './sync-stack.js'
import type { Scenario } from './scenario.js'
import { readFileTarget, readRemoteVaultId, type FileTarget } from './syncRemoval.js'
import { ENV_OWN_STACK, OwnStack } from './own-stack.js'

export const SYNC_PLUGIN = 'md.numen.sync'
const ACCOUNT_PLUGIN = 'md.numen.account'
/** The address the plugin signs in to is the one the server names as its own, and the key it trusts for the epochs of that server. */
const SETTING_SERVER = 'server'
const SETTING_SIGN_IN_SERVER = 'signInServer'
const SETTING_ROOT_KEY = 'epochRootKey'
const SETTING_ON_DEMAND = 'downloadOnDemand'
/** How often the plugin asks the server for changes, so a scenario waits seconds and not half a minute. */
const SYNC_INTERVAL_SECONDS = 1
/** How long the plugin watches a removed file before it sends the removal, so a scenario waits a second and not a minute. */
const REMOVAL_DELAY_SECONDS = 1
/** The plugin asks the server every second, so every computer ran several passes in this time; a note that has not arrived by then does not arrive. */
const SETTLE_MS = 6_000
/** A device the plugin added to the chain, or a revoked one, shows on the server within a few passes. */
const DEVICE_LIST_TIMEOUT_MS = 15_000
/** A pass commits a settled change after the sync server returns. */
const COMMIT_LIMIT_MS = 30_000
/** Longer ago than the retention of a plan (60 days) and of an operator grant (53 days). */
const ENDED_RETENTION_DAYS = 70

/** The plugins a scenario names, by the name a person reads: the id of the manifest and the file of the backend. */
const PLUGINS: Readonly<Partial<Record<string, { readonly id: string; readonly backend: string }>>> = {
  'Numen Sync': { id: SYNC_PLUGIN, backend: 'numen-sync' },
}

interface ProcessRow {
  readonly pluginId?: string
  readonly startTimeUnixMs?: string
}

const run = promisify(execFile)

const findPlugin = (name: string): { readonly id: string; readonly backend: string } => {
  const found = PLUGINS[name]
  if (found === undefined) throw new Error(`"${name}" is not a plugin the scenarios know: use ${Object.keys(PLUGINS).join(', ')}`)
  return found
}

/** The ids of the processes whose program is the file of the backend of a plugin, as the system lists them. */
export const findBackendPids = (processes: string, backend: string): number[] =>
  processes
    .split('\n')
    .map((line) => /^\s*(\d+)\s+(\S+)/.exec(line))
    .flatMap((found) => (found?.[1] !== undefined && found[2].endsWith(`/bin/${backend}`) ? [Number(found[1])] : []))

/** Finds the plugin among the descendants of this computer's application process. */
export const findChildBackendPids = (processes: string, root: number, backend: string): number[] => {
  const children = new Map<number, number[]>()
  const programs = new Map<number, string>()
  for (const line of processes.split('\n')) {
    const found = /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line)
    if (found === null) continue
    const pid = Number(found[1])
    const parent = Number(found[2])
    const siblings = children.get(parent) ?? []
    siblings.push(pid)
    children.set(parent, siblings)
    programs.set(pid, pid + ' ' + found[3])
  }
  const family = new Set<number>([root])
  const pending = [root]
  while (pending.length > 0) {
    const parent = pending.pop()
    if (parent === undefined) break
    for (const pid of children.get(parent) ?? []) {
      if (family.has(pid)) continue
      family.add(pid)
      pending.push(pid)
    }
  }
  family.delete(root)
  return findBackendPids([...family].map((pid) => programs.get(pid)).join('\n'), backend)
}

export class SyncDriver {
  private stack: SyncStack | undefined
  private startedAt = new Date()
  private own: OwnStack | undefined
  private isStandChanged = false
  private isEagerDownload = false
  private deferred: { readonly scenario: Scenario; readonly vaultId: string; readonly before: bigint } | undefined
  private readonly paused = new Map<Scenario, Set<number>>()
  private readonly removalTargets: FileTarget[] = []
  private seeded: { readonly seed: IdentitySeed; readonly folder: string } | undefined

  constructor(
    private readonly scenario: Scenario,
    private readonly identity: IdentityDriver,
  ) {}

  /** Routes the scenario to its disposable stack before any application starts. */
  async prepareStand(): Promise<void> {
    const stack = readStack()
    if (stack === undefined) throw new Error(NO_STACK_MESSAGE)
    await this.configureStack(stack)
  }

  /** Names the sync server and chooses the credentials file for the first computer. */
  async start(): Promise<void> {
    if (!this.isStarted()) await this.configureStack(requireStack())
    this.startedAt = new Date()
    this.scenario.usePlaintextKeyFile()
  }

  private async configureStack(stack: SyncStack): Promise<void> {
    const rootKey = await this.getOwn()?.readRootKey()
    this.stack = rootKey === undefined ? stack : requireStack({ ...process.env, [ENV_ROOT_KEY]: rootKey })
    this.startedAt = new Date()
    this.configurePlugin(this.scenario)
  }

  isStarted(): boolean {
    return this.stack !== undefined
  }

  /** Names the server that sells subscriptions: the stand-in of the payment of the stack. */
  async startSellingSubscriptions(): Promise<void> {
    await this.start()
  }

  /** Names the server that sells the plans, and expects the stand-in of the payment to sell those, by name and size. */
  async startSellingPlans(plans: readonly PlanSpec[]): Promise<void> {
    await this.start()
    const sold = await readPlans(this.requireStack())
    for (const plan of plans) {
      expect(sold, `the stand-in sells the plan "${plan.name}" with ${plan.gigabytes} GB`).toContainEqual(plan)
    }
  }

  /** Makes the account of the scenario on the server, with the keys of three computers, and buys a plan at the stand-in when one is named. */
  async makeAccount(plan: string | undefined): Promise<IdentitySeed> {
    this.seeded = await makeSeed(this.requireStack(), plan)
    return this.seeded.seed
  }

  /** The account made for the scenario. */
  getSeed(): IdentitySeed {
    if (this.seeded === undefined) throw new Error('no account was made: begin with the person has an identity')
    return this.seeded.seed
  }

  downloadFilesAtOnce(): void {
    this.scenario.setPluginSetting(SYNC_PLUGIN, SETTING_ON_DEMAND, false)
    this.isEagerDownload = true
  }

  /** Tells the plugin of a scenario where the sync server and the account server are, which key vouches for its epochs and how often to ask it. */
  setPlugin(scenario: Scenario): void {
    scenario.usePlaintextKeyFile()
    this.configurePlugin(scenario)
    if (this.isEagerDownload) scenario.setPluginSetting(SYNC_PLUGIN, SETTING_ON_DEMAND, false)
  }

  private configurePlugin(scenario: Scenario): void {
    const stack = this.requireStack()
    scenario.setPluginSetting(SYNC_PLUGIN, SETTING_SERVER, stack.url)
    scenario.setPluginSetting(SYNC_PLUGIN, SETTING_SIGN_IN_SERVER, stack.accountUrl)
    scenario.setPluginSetting(ACCOUNT_PLUGIN, SETTING_SERVER, stack.accountUrl)
    scenario.setPluginSetting(SYNC_PLUGIN, SETTING_ROOT_KEY, stack.rootKey)
    scenario.setPluginSetting(SYNC_PLUGIN, 'syncIntervalSeconds', SYNC_INTERVAL_SECONDS)
    scenario.setPluginSetting(SYNC_PLUGIN, 'removalDelaySeconds', REMOVAL_DELAY_SECONDS)
  }

  /** Reads what the server stores of every blob that came after the scenario began and expects the text to be in none of it. */
  async expectNoStoredText(text: string): Promise<void> {
    await expectTextNotStored(this.requireStack(), text, this.startedAt)
  }

  private async readDevices(): Promise<string[]> {
    return readDevices(this.requireStack(), this.identity.getWords())
  }

  async expectSessionOfDevice(fingerprint: string): Promise<void> {
    await expect.poll(() => this.readDevices(), { timeout: DEVICE_LIST_TIMEOUT_MS }).toContain(fingerprint)
  }

  /** Waits until the server holds the chain of the account of the words, which it keeps from the first sign-in of the account. */
  async expectAccountOfWords(words: readonly string[]): Promise<void> {
    await expect
      .poll(() => readDevices(this.requireStack(), words), { timeout: DEVICE_LIST_TIMEOUT_MS })
      .not.toHaveLength(0)
  }

  async expectNoSessionOfDevice(fingerprint: string): Promise<void> {
    await expect.poll(() => this.readDevices(), { timeout: DEVICE_LIST_TIMEOUT_MS }).not.toContain(fingerprint)
  }

  /** Expects the server to have issued no session since the scenario began. */
  async expectNotSignedIn(): Promise<void> {
    await this.expectSettled()
    const count = await this.requireOwn('read the sessions of the stand').countSessionsSince(this.startedAt)
    expect(count).toBe(0)
  }

  /** Waits so long that every computer ran passes of its own, twice over: the first round sends what the computers hold, the second brings it to the others. */
  async expectSettled(): Promise<void> {
    await new Promise((resolve) => setTimeout(resolve, SETTLE_MS))
  }

  async expectRunning(plugin: string, isRunning: boolean): Promise<void> {
    const { id } = findPlugin(plugin)
    await expect
      .poll(async () => (await this.readProcesses()).some((one) => one.pluginId === id), { message: `the plugin "${plugin}" runs`, timeout: 40_000 })
      .toBe(isRunning)
  }

  /** Ends the process of the backend of the plugin the way the system would, and waits until the list of processes no longer shows that process. */
  async endProcess(plugin: string, scenario: Scenario = this.scenario): Promise<void> {
    const { id, backend } = findPlugin(plugin)
    const before = (await this.readProcesses(scenario)).find((one) => one.pluginId === id)
    const pids = await this.findPluginPids(scenario, backend)
    if (pids.length === 0) throw new Error(`no process of the backend of the plugin "${plugin}" runs`)
    for (const pid of pids) process.kill(pid, 'SIGKILL')
    await expect
      .poll(async () => {
        const now = (await this.readProcesses(scenario)).find((one) => one.pluginId === id)
        return now === undefined || now.startTimeUnixMs !== before?.startTimeUnixMs
      })
      .toBe(true)
  }

  /** Resumes suspended computers and removes their seed files. */
  async remove(): Promise<void> {
    const tasks = await Promise.allSettled([...this.paused.keys()].map((scenario) => this.resumePlugin(scenario)))
    if (this.seeded !== undefined) {
      removeSeed(this.seeded.folder)
      this.seeded = undefined
    }
    const failures = tasks.flatMap((task) => (task.status === 'rejected' ? [task.reason as unknown] : []))
    if (failures.length > 0) throw new AggregateError(failures, 'the sync scenario cleanup failed')
  }

  /** Restores the scenario stand after its applications have closed. */
  async resetStand(): Promise<void> {
    if (this.isStandChanged) await this.own?.resetServer()
  }

  private requireStack(): SyncStack {
    if (this.stack === undefined) throw new Error('no sync server named: begin with a sync server runs')
    return this.stack
  }

  private async readProcesses(scenario: Scenario = this.scenario): Promise<ProcessRow[]> {
    const head = await scenario.getServer().readStreamHead('PluginProcessService/WatchPluginProcesses', {})
    return (head['processes'] ?? []) as ProcessRow[]
  }

  private getOwn(): OwnStack | undefined {
    const project = process.env[ENV_OWN_STACK]
    if (project !== undefined && project !== '') this.own ??= new OwnStack(project)
    return this.own
  }

  private requireOwn(power: string): OwnStack {
    const own = this.getOwn()
    if (own === undefined) throw new Error(power + ': set ' + ENV_OWN_STACK + ' to the stand project for @stand')
    return own
  }

  private controlStand(power: string): OwnStack {
    const own = this.requireOwn(power)
    this.isStandChanged = true
    return own
  }

  private async findPluginPids(scenario: Scenario, backend = findPlugin('Numen Sync').backend): Promise<number[]> {
    const root = scenario.getServer().getPid()
    if (root === undefined) return []
    const listed = (await run('ps', ['-A', '-o', 'pid=,ppid=,args='])).stdout
    return findChildBackendPids(listed, root, backend)
  }

  private async pausePlugin(scenario: Scenario): Promise<void> {
    const running = await this.findPluginPids(scenario)
    if (running.length === 0) throw new Error('the computer has no running Numen Sync backend to pause')
    const paused = this.paused.get(scenario) ?? new Set<number>()
    this.paused.set(scenario, paused)
    for (const pid of running) {
      process.kill(pid, 'SIGSTOP')
      paused.add(pid)
    }
  }

  private async resumePlugin(scenario: Scenario): Promise<void> {
    const paused = this.paused.get(scenario)
    if (paused === undefined) return
    for (const pid of await this.findPluginPids(scenario)) {
      if (!paused.has(pid)) continue
      try {
        process.kill(pid, 'SIGCONT')
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error
      }
    }
    this.paused.delete(scenario)
  }

  async holdInCloud(gigabytes: number): Promise<void> {
    await this.controlStand('make the cloud hold gigabytes of notes').setUsage(gigabytes)
  }

  async deleteFromCloud(gigabytes: number): Promise<void> {
    await this.controlStand('delete gigabytes of notes from the cloud').addUsage(-gigabytes)
  }

  async endSubscription(daysAgo: number): Promise<void> {
    await this.controlStand('end the subscription of an account').endSubscription(this.identity.getAccountFingerprint(), daysAgo)
  }

  async grantTemporaryWrites(): Promise<void> {
    await this.controlStand('grant temporary writes').grantTemporaryWrites(this.identity.getAccountFingerprint())
  }

  async sweepExpiredSubscription(subscription: string): Promise<void> {
    const stand = this.controlStand('sweep vaults with expired retention')
    const account = this.identity.getAccountFingerprint()
    expect(await stand.readRetentionState(account)).toEqual({ hasErasure: false, vaultCount: 1 })
    await sendSubscriptionStatus(this.requireStack(), subscription, 'expired')
    await expect.poll(() => stand.readExpiredPaidSubscription(account), { timeout: DEVICE_LIST_TIMEOUT_MS }).toBe(subscription)
    // The server keeps the data as long as the longest entitlement promises, so the temporary grant has to end too.
    await stand.endEntitlements(ENDED_RETENTION_DAYS)

    const since = new Date()
    await stand.restartAccountServer()
    try {
      await expect.poll(() => stand.readRetentionState(account), { timeout: DEVICE_LIST_TIMEOUT_MS }).toEqual({ hasErasure: true, vaultCount: 0 })
    } catch (failure) {
      const log = await stand.readRetentionLog(since).catch((error: unknown) => String(error))
      await test.info().attach('retention.log', { body: log, contentType: 'text/plain' })
      throw failure
    }
  }

  /** Stops the plugin of every computer but the lead; the server runs again first for the lead, and the others go on after it sent. */
  async holdOther(other: Scenario, vaultFolder: string): Promise<void> {
    const stand = this.requireOwn('cut the other computers off from the server')
    await this.pausePlugin(other)
    const vaultId = readRemoteVaultId(path.join(vaultFolder, '.numen', SYNC_PLUGIN))
    this.deferred = { scenario: other, vaultId, before: await stand.readVaultSequence(vaultId) }
  }

  async setReachable(scenario: Scenario, isReachable: boolean): Promise<void> {
    this.requireOwn('cut one computer off from the server')
    if (isReachable) await this.resumePlugin(scenario)
    else await this.pausePlugin(scenario)
  }

  async makeBackup(): Promise<void> {
    await this.controlStand('make a backup of the whole server').makeBackup()
  }

  async restoreFromBackup(isTold: boolean): Promise<void> {
    await this.controlStand('restore the whole server from a backup').restoreBackup(isTold)
  }

  async bindSubscription(subscriptionId: string): Promise<void> {
    await this.controlStand('bind a subscription to the restored account').bindSubscription(this.identity.getAccountFingerprint(), subscriptionId)
  }

  async pause(): Promise<void> {
    await this.controlStand('stop the server').stopServer()
  }

  async pauseAccount(): Promise<void> {
    await this.controlStand('stop the account server').stopAccountServer()
  }

  async resume(): Promise<void> {
    const own = this.requireOwn('run the server again')
    await own.startServer()
    if (this.deferred !== undefined) {
      const { scenario, vaultId, before } = this.deferred
      await expect
        .poll(() => own.readVaultSequence(vaultId), { message: 'the first computer to reach the server commits its change', timeout: COMMIT_LIMIT_MS })
        .toBeGreaterThan(before)
      await this.resumePlugin(scenario)
      this.deferred = undefined
    }
  }

  async recordFileTransfer(filePath: string, fileBytes: number): Promise<void> {
    await this.getOwn()?.bucketTransfer.recordFile(filePath, fileBytes)
  }

  breakAfter(filePath: string, direction: 'received' | 'sent', bytes: number): void {
    this.controlStand('break the connection of the server after some bytes').bucketTransfer.breakAfter(filePath, direction, bytes)
  }

  async waitForInterruption(): Promise<void> {
    await this.own?.bucketTransfer.waitForInterruption()
  }

  async recordRemoval(vaultFolder: string, filePath: string): Promise<void> {
    if (this.paused.size === 0) return
    const store = path.join(vaultFolder, '.numen', SYNC_PLUGIN)
    await expect(() => {
      this.removalTargets.push(readFileTarget(store, filePath))
    }).toPass({ timeout: 20_000 })
  }

  async waitForCommitTime(vaultFolder: string, filePath: string): Promise<number> {
    const store = path.join(vaultFolder, '.numen', SYNC_PLUGIN)
    let target: FileTarget | undefined
    await expect(() => {
      target = readFileTarget(store, filePath)
    }).toPass({ timeout: COMMIT_LIMIT_MS })
    if (target === undefined) throw new Error('the sender has no committed record for the file')
    return this.requireOwn('read the commit time of the file').readCommitTime(target)
  }

  async forgetRemovals(): Promise<void> {
    await this.controlStand('make the server drop the removals it keeps').forgetRemovals(this.removalTargets)
    this.removalTargets.length = 0
  }

  async dropStreams(): Promise<void> {
    await this.controlStand('end every stream of the server').restartServer()
  }

  async endSession(): Promise<void> {
    await this.controlStand('end the sessions of the server').endSessions()
  }
}
