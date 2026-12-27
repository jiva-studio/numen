/** Controls the stand named by the test run: its containers through Compose, its server and data through the stand control API. */
import { execFile } from 'node:child_process'
import { setTimeout as wait } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { BucketTransfer, type ComposeCommand, type ComposeOptions } from './bucketTransfer.js'
import { ENV_ACCOUNT_URL } from './sync-stack.js'
import { isRemoteId, type FileTarget } from './syncRemoval.js'

const run = promisify(execFile)

export const ENV_OWN_STACK = 'NUMEN_SYNC_OWN_STACK'
/** The address of the stand control API of that stand. */
export const ENV_STAND_URL = 'NUMEN_SYNC_TEST_STAND_URL'
const COMPOSE_FILE = fileURLToPath(new URL('../../../server/compose.yaml', import.meta.url))
const GIB = 1024 ** 3
const SECONDS_PER_DAY = 24 * 60 * 60
const START_LIMIT_MS = 90_000
const STAND_CALL_LIMIT_MS = 180_000
const PROBE_LIMIT_MS = 10_000
/** The line the account server logs when a retention sweep ends. */
const SWEEP_END = 'retention sweep'

interface RetentionState {
  readonly hasErasure: boolean
  readonly vaultCount: number
}

type StandMethod = 'GET' | 'POST' | 'DELETE'

const getAccount = (fingerprint: string): string => {
  const account = fingerprint.replace(/ /g, '').toLowerCase()
  if (!/^[0-9a-f]{32}$/.test(account)) throw new Error('the stand needs a valid account fingerprint')
  return account
}

/** Repeats the check until it passes. */
const waitFor = async (what: string, check: () => Promise<unknown>): Promise<void> => {
  const deadline = Date.now() + START_LIMIT_MS
  for (;;) {
    try {
      await check()
      return
    } catch (error) {
      if (Date.now() > deadline) throw new Error(what + ' did not come within ' + START_LIMIT_MS / 1000 + ' seconds', { cause: error })
      await wait(250)
    }
  }
}

const getPortBase = (env: NodeJS.ProcessEnv): number => Number(env.NUMEN_SYNC_PORT_BASE ?? 8787)

const readStandUrl = (): string => process.env[ENV_STAND_URL] ?? 'http://127.0.0.1:' + (getPortBase(process.env) + 4)

/** Returns the environment of Compose: the six ports stack.sh derives, and the profile of the account server when the stand runs one, so an up after a down starts it again. */
export const getComposeEnvironment = (env: NodeJS.ProcessEnv): NodeJS.ProcessEnv => {
  const port = getPortBase(env)
  return {
    ...env,
    NUMEN_SYNC_PORT_SERVER: String(port),
    NUMEN_SYNC_PORT_PAYMENT: String(port + 1),
    NUMEN_SYNC_PORT_CONTROL: String(port + 2),
    NUMEN_SYNC_PORT_BUCKET: String(port + 3),
    NUMEN_SYNC_PORT_STAND: String(port + 4),
    NUMEN_SYNC_PORT_ACCOUNT: String(port + 5),
    ...(env[ENV_ACCOUNT_URL] ? { COMPOSE_PROFILES: 'account', NUMEN_SYNC_WEBHOOK_PORT: '8792' } : {}),
  }
}

const createCompose = (project: string): ComposeCommand => {
  const env = getComposeEnvironment(process.env)
  return async (args: readonly string[], stdin?: string, options: ComposeOptions = {}): Promise<string> => {
    const child = run('docker', ['compose', '-f', COMPOSE_FILE, '-p', project, ...args], {
      env,
      timeout: options.timeout ?? 120_000,
      signal: options.signal,
      maxBuffer: 16 * 1024 * 1024,
    })
    child.child.stdin?.end(stdin)
    return (await child).stdout
  }
}

const readStartTime = async (container: string): Promise<string> =>
  (await run('docker', ['inspect', '--format', '{{.State.StartedAt}}', container])).stdout.trim()

export class OwnStack {
  readonly bucketTransfer: BucketTransfer
  private backup: string | undefined
  /** The snapshot of the data from before the first change the scenario made to the data of every account. */
  private unchangedData: string | undefined
  private hasBrokenData = false

  constructor(
    project: string,
    private readonly compose = createCompose(project),
    private readonly standUrl = readStandUrl(),
    private readonly readContainerStart = readStartTime,
  ) {
    this.bucketTransfer = new BucketTransfer(compose)
  }

  private async callStand<T = undefined>(method: StandMethod, path: string, body?: unknown, timeout = STAND_CALL_LIMIT_MS): Promise<T> {
    const response = await fetch(this.standUrl.replace(/\/$/u, '') + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(timeout),
    })
    const text = await response.text()
    if (!response.ok) throw new Error(method + ' ' + path + ' of the stand answered ' + response.status + ': ' + text.trim())
    return (text === '' ? undefined : JSON.parse(text)) as T
  }

  private async waitHealthy(): Promise<void> {
    await waitFor('the sync server', () => this.callStand('GET', '/health', undefined, PROBE_LIMIT_MS))
  }

  /** Stops the server: every open stream ends with it. */
  async stopServer(): Promise<void> {
    await this.compose(['stop', '--timeout', '2', 'sync'])
  }

  /** Starts the server, and the bucket when a break stopped it, and waits until the server is healthy. */
  async startServer(): Promise<void> {
    await this.bucketTransfer.finish()
    await this.startServices()
  }

  /** Runs every service a scenario stopped, waits until the servers answer, and puts the data back from before a change of every account. */
  async resetServer(): Promise<void> {
    if (this.hasBrokenData) throw new Error('a restore of the data of the stand did not end')
    await this.bucketTransfer.reset()
    await this.startServices()
    await this.startAccountServer()
    if (this.unchangedData !== undefined) await this.callStand('POST', '/snapshots/' + this.unchangedData + '/restore')
    for (const id of [this.unchangedData, this.backup]) if (id !== undefined) await this.callStand('DELETE', '/snapshots/' + id)
    this.unchangedData = undefined
    this.backup = undefined
  }

  /** Makes the stand anew, with empty data and new keys. */
  async recreateServer(): Promise<void> {
    this.unchangedData = undefined
    this.backup = undefined
    this.hasBrokenData = false
    await this.compose(['down', '--volumes', '--remove-orphans'])
    await this.compose(['up', '--detach', '--wait', '--pull', 'never'])
  }

  /** Keeps the data as it is before a change of every account of the stand, which resetServer undoes. */
  private async keepData(): Promise<void> {
    this.unchangedData ??= await this.makeSnapshot()
  }

  private async makeSnapshot(): Promise<string> {
    const { id } = await this.callStand<{ id: string }>('POST', '/snapshots')
    return id
  }

  private async startAccountServer(): Promise<void> {
    const address = process.env[ENV_ACCOUNT_URL]
    if (address === undefined || address === '') return
    await this.compose(['start', 'account'])
    await waitFor('the account server', async () => {
      const response = await fetch(address.replace(/\/$/u, '') + '/livez', { signal: AbortSignal.timeout(PROBE_LIMIT_MS) })
      if (!response.ok) throw new Error('the account server answered ' + response.status)
    })
  }

  /**
   * Waits until the account server has run the retention sweep that follows its start by 5 seconds: the next one runs a day later, and the first
   * would delete the vaults of an account that buys a subscription ended long ago.
   */
  async waitForFirstSweep(): Promise<void> {
    const container = (await this.compose(['ps', '--quiet', 'account'])).trim()
    const startedAt = new Date(await this.readContainerStart(container))
    await waitFor('the first retention sweep', async () => {
      if (!(await this.readAccountLog(startedAt)).includes(SWEEP_END)) throw new Error('the account server logged no retention sweep')
    })
  }

  private async readAccountLog(since: Date): Promise<string> {
    return this.compose(['logs', '--no-color', '--since', since.toISOString(), 'account'])
  }

  /** Reads the root key of the running stand, including after it was recreated. */
  async readRootKey(): Promise<string> {
    const { root_key: key } = await this.callStand<{ root_key: string }>('GET', '/root-key')
    return key
  }

  private async startServices(): Promise<void> {
    await this.compose(['start', 'bucket', 'sync'])
    await this.waitHealthy()
  }

  async restartServer(): Promise<void> {
    await this.stopServer()
    await this.startServer()
  }

  async stopAccountServer(): Promise<void> {
    await this.compose(['stop', '--timeout', '2', 'account'])
  }

  /** Restarts the account server and waits until it is healthy: its retention sweep runs 5 s after the start. */
  async restartAccountServer(): Promise<void> {
    await this.compose(['restart', '--timeout', '2', 'account'])
    await this.compose(['up', '--detach', '--wait', '--no-deps', '--pull', 'never', 'account'])
  }

  async readVaultSequence(vaultId: string): Promise<bigint> {
    if (!isRemoteId(vaultId)) throw new Error('the linked vault has an invalid remote id')
    const { sequence } = await this.callStand<{ sequence: string }>('GET', '/vaults/' + vaultId + '/sequence')
    if (!/^\d+$/.test(sequence)) throw new Error('the stand has no sequence for the linked vault')
    return BigInt(sequence)
  }

  async readCommitTime({ vaultId, fileId }: FileTarget): Promise<number> {
    if (!isRemoteId(vaultId) || !isRemoteId(fileId)) throw new Error('a file target has an invalid vault or file id')
    const { committed_at_ms: committedAt } = await this.callStand<{ committed_at_ms: number }>('GET', '/vaults/' + vaultId + '/files/' + fileId + '/commit-time')
    if (!Number.isSafeInteger(committedAt) || committedAt <= 0) throw new Error('the stand has no commit time for the file')
    return committedAt
  }

  /** Ends the sessions of every account of the stack. */
  async endSessions(): Promise<void> {
    await this.keepData()
    await this.callStand('POST', '/sessions/revoke')
  }

  async countSessionsSince(since: Date): Promise<number> {
    const { count } = await this.callStand<{ count: number }>('GET', '/sessions/count?since=' + encodeURIComponent(since.toISOString()))
    return count
  }

  async endSubscription(fingerprint: string, daysAgo: number): Promise<void> {
    const account = getAccount(fingerprint)
    if (!Number.isSafeInteger(daysAgo) || daysAgo < 1) throw new Error('the subscription period must end a whole number of days ago')
    await this.callStand('POST', '/accounts/' + account + '/subscription/end', { days_ago: daysAgo })
  }

  /** Ends the entitlements of every account of the stack, purchases and operator grants, the given days ago. */
  async endEntitlements(daysAgo: number): Promise<void> {
    await this.keepData()
    await this.callStand('POST', '/entitlements/end', { ago_seconds: daysAgo * SECONDS_PER_DAY })
  }

  async grantTemporaryWrites(fingerprint: string): Promise<void> {
    const until = new Date(Date.now() + 60 * 60 * 1000).toISOString()
    await this.callStand('POST', '/accounts/' + getAccount(fingerprint) + '/grant', { until })
  }

  async readExpiredPaidSubscription(fingerprint: string): Promise<string> {
    const { subscription } = await this.callStand<{ subscription: string }>('GET', '/accounts/' + getAccount(fingerprint) + '/subscription/expired')
    return subscription
  }

  async readRetentionState(fingerprint: string): Promise<RetentionState> {
    const state = await this.callStand<{ has_erasure: boolean; vault_count: number }>('GET', '/accounts/' + getAccount(fingerprint) + '/retention')
    return { hasErasure: state.has_erasure, vaultCount: state.vault_count }
  }

  async readRetentionLog(since: Date): Promise<string> {
    const log = await this.readAccountLog(since)
    return log.split('\n').filter((line) => line.includes('retention')).join('\n')
  }

  /** Sets the bytes the cloud holds for every account. */
  async setUsage(gigabytes: number): Promise<void> {
    await this.keepData()
    await this.callStand('POST', '/usage/set', { bytes: Math.round(gigabytes * GIB) })
  }

  async addUsage(gigabytes: number): Promise<void> {
    await this.keepData()
    await this.callStand('POST', '/usage/add', { bytes: Math.round(gigabytes * GIB) })
  }

  /** Waits for the specified removals to reach the server, has the server forget them, and checks that pruning has retired them. */
  async forgetRemovals(targets: readonly FileTarget[]): Promise<void> {
    if (targets.length === 0) return
    for (const { vaultId, fileId } of targets) {
      if (!isRemoteId(vaultId) || !isRemoteId(fileId)) throw new Error('a file target has an invalid vault or file id')
    }
    await this.keepData()
    await this.callStand('POST', '/removals/forget', { files: targets.map(({ vaultId, fileId }) => ({ vault: vaultId, file: fileId })) })
  }

  async makeBackup(): Promise<void> {
    const previous = this.backup
    this.backup = await this.makeSnapshot()
    if (previous !== undefined) await this.callStand('DELETE', '/snapshots/' + previous)
  }

  /** Binds a provider subscription to an account in the stand. */
  async bindSubscription(account: string, subscriptionId: string): Promise<void> {
    await this.callStand('POST', '/accounts/' + getAccount(account) + '/subscription/bind', { subscription: subscriptionId })
  }

  /** Replaces the database with the backup, as an operator does, and tells the computers by a restore epoch when the step says so. */
  async restoreBackup(isTold: boolean): Promise<void> {
    await this.bucketTransfer.finish()
    if (this.backup === undefined) throw new Error('the stand has no backup to restore: make one first')
    this.hasBrokenData = true
    await this.callStand('POST', '/snapshots/' + this.backup + '/restore')
    this.hasBrokenData = false
    if (isTold) await this.callStand('POST', '/restore-epochs')
  }
}
