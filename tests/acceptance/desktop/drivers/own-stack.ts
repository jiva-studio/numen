/** Controls the containers, administrative commands and database of the stand named by the test run. */
import { execFile } from 'node:child_process'
import { setTimeout as wait } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { BucketTransfer, type ComposeCommand, type ComposeOptions } from './bucketTransfer.js'
import { isRemoteId, type FileTarget } from './syncRemoval.js'

const run = promisify(execFile)

export const ENV_OWN_STACK = 'NUMEN_SYNC_OWN_STACK'
const COMPOSE_FILE = fileURLToPath(new URL('../../../server/compose.yaml', import.meta.url))
const DATABASE = 'numen_sync'
const OWNER = 'numen_sync_owner'
const DUMP = '/tmp/numen-acceptance.dump'
const GIB = 1024 ** 3
const START_LIMIT_MS = 90_000
const REMOVAL_LIMIT_MS = 20_000
/** The line the server logs when a retention sweep ends. */
const FIRST_SWEEP = 'retention sweep'

interface RetentionState {
  readonly hasErasure: boolean
  readonly vaultCount: number
}

const getAccountIdExpression = (fingerprint: string): string => {
  const account = fingerprint.replace(/ /g, '')
  if (!/^[0-9a-f]{32}$/i.test(account)) throw new Error('the stand needs a valid account fingerprint')
  return `decode('${account}', 'hex')`
}

const buildFileFilter = ({ vaultId, fileId }: FileTarget): string => {
  if (!isRemoteId(vaultId) || !isRemoteId(fileId)) throw new Error('a file target has an invalid vault or file id')
  return "(vault_id = decode('" + vaultId + "', 'hex') AND file_id = decode('" + fileId + "', 'hex'))"
}

const createCompose = (project: string): ComposeCommand => {
  const port = Number(process.env.NUMEN_SYNC_PORT_BASE ?? 8787)
  const env = {
    ...process.env,
    NUMEN_SYNC_PORT_SERVER: String(port),
    NUMEN_SYNC_PORT_PAYMENT: String(port + 1),
    NUMEN_SYNC_PORT_CONTROL: String(port + 2),
    NUMEN_SYNC_PORT_BUCKET: String(port + 3),
  }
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

export class OwnStack {
  readonly bucketTransfer: BucketTransfer

  constructor(project: string, private readonly compose = createCompose(project)) {
    this.bucketTransfer = new BucketTransfer(compose)
  }

  private async runSQL(statements: string, database = DATABASE, options?: ComposeOptions): Promise<string> {
    return this.compose(['exec', '-T', 'postgres', 'psql', '-U', 'postgres', '--set', 'ON_ERROR_STOP=1', '--quiet', '-At', '--dbname', database], statements, options)
  }

  private async waitHealthy(): Promise<void> {
    const deadline = Date.now() + START_LIMIT_MS
    for (;;) {
      try {
        await this.compose(['exec', '-T', 'sync', '/numen-sync', 'healthcheck'], undefined, { timeout: 10_000 })
        return
      } catch (error) {
        if (Date.now() > deadline) throw new Error('the sync server is not healthy after the start', { cause: error })
        await wait(250)
      }
    }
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

  /**
   * Recreates the stand after a scenario has changed its services or data, and waits for the first retention sweep of the new server: it runs
   * 5 s after the start, and in the next scenario it would delete the vaults of an account that bought a subscription ended long ago.
   */
  async resetServer(): Promise<void> {
    try {
      await this.bucketTransfer.reset()
    } finally {
      await this.compose(['down', '--volumes', '--remove-orphans'])
      const since = new Date()
      await this.compose(['up', '--detach', '--wait', '--pull', 'never'])
      await this.waitForFirstSweep(since)
    }
  }

  private async waitForFirstSweep(since: Date): Promise<void> {
    const deadline = Date.now() + START_LIMIT_MS
    while (!(await this.readServerLog(since)).includes(FIRST_SWEEP)) {
      if (Date.now() > deadline) throw new Error('the new sync server ran no retention sweep')
      await wait(250)
    }
  }

  private async readServerLog(since: Date): Promise<string> {
    return this.compose(['logs', '--no-color', '--since', since.toISOString(), 'sync'])
  }

  /** Reads the root key of the running stand, including after it was recreated. */
  async readRootKey(): Promise<string> {
    return (await this.compose(['run', '--rm', '--no-deps', '--entrypoint', 'cat', 'keys', '/keys/root-public.hex'])).trim()
  }

  private async startServices(): Promise<void> {
    await this.compose(['start', 'bucket', 'sync'])
    await this.waitHealthy()
  }

  async restartServer(): Promise<void> {
    await this.stopServer()
    await this.startServer()
  }

  async readVaultSequence(vaultId: string): Promise<bigint> {
    if (!isRemoteId(vaultId)) throw new Error('the linked vault has an invalid remote id')
    const sequence = (await this.runSQL(`SELECT seq FROM vaults WHERE id = decode('${vaultId}', 'hex');`)).trim()
    if (!/^\d+$/.test(sequence)) throw new Error('the stand has no sequence for the linked vault')
    return BigInt(sequence)
  }

  async readCommitTime(target: FileTarget): Promise<number> {
    const filter = buildFileFilter(target)
    const committedAt = Number((await this.runSQL(
      `SELECT floor(extract(epoch FROM committed_at) * 1000) FROM files WHERE NOT deleted AND ${filter};`,
    )).trim())
    if (!Number.isSafeInteger(committedAt) || committedAt <= 0) throw new Error('the stand has no commit time for the file')
    return committedAt
  }

  /** Ends the sessions of every account of the stack. */
  async endSessions(): Promise<void> {
    const accounts = (await this.runSQL('SELECT encode(id, \'hex\') FROM accounts')).split('\n').filter((line) => line !== '')
    for (const account of accounts) await this.compose(['exec', '-T', 'sync', '/numen-sync', 'admin', 'revoke-sessions', '--account', account])
  }

  async countSessionsSince(since: Date): Promise<number> {
    const output = await this.runSQL(`SELECT count(*) FROM sessions WHERE created_at >= '${since.toISOString()}'::timestamptz`)
    return Number.parseInt(output, 10)
  }

  async endSubscription(fingerprint: string, daysAgo: number): Promise<void> {
    const account = getAccountIdExpression(fingerprint)
    if (!Number.isSafeInteger(daysAgo) || daysAgo < 1) throw new Error('the subscription period must end a whole number of days ago')
    const periodEnd = `now() - make_interval(days => ${daysAgo})`
    const affected = await this.runSQL(`
      WITH ended AS (
        UPDATE subscriptions SET current_period_end = ${periodEnd}
        WHERE provider_id IN (SELECT subscription_id FROM subscription_grants WHERE account_id = ${account})
        RETURNING provider_id
      )
      UPDATE entitlements SET period_end = ${periodEnd}, ends_at = ${periodEnd} + grace_days * interval '1 day'
      WHERE account_id = ${account} AND source_ref IN (SELECT provider_id FROM ended)
      RETURNING 1
    `)
    if (affected.trim() !== '1') throw new Error('the stand did not end the subscription of this account')
  }

  async grantTemporaryWrites(fingerprint: string): Promise<void> {
    const until = new Date(Date.now() + 60 * 60 * 1000).toISOString()
    await this.compose(['exec', '-T', 'sync', '/numen-sync', 'admin', 'grant-entitlement', '--account', fingerprint, '--until', until])
  }

  async readExpiredPaidSubscription(fingerprint: string): Promise<string> {
    const account = getAccountIdExpression(fingerprint)
    return (await this.runSQL(`
      SELECT source_ref FROM entitlements WHERE account_id = ${account}
      AND source = 'provider' AND period_end < now() AND NOT is_trial
    `)).trim()
  }

  async readRetentionState(fingerprint: string): Promise<RetentionState> {
    const account = getAccountIdExpression(fingerprint)
    const output = await this.runSQL(`
      SELECT json_build_object(
        'hasErasure', EXISTS (SELECT 1 FROM account_erasures WHERE account_id = ${account}),
        'vaultCount', (SELECT count(*) FROM vaults WHERE account_id = ${account})
      )
    `)
    return JSON.parse(output) as RetentionState
  }

  async readRetentionLog(since: Date): Promise<string> {
    const log = await this.readServerLog(since)
    return log.split('\n').filter((line) => line.includes('retention')).join('\n')
  }

  /** Sets the bytes the cloud holds for every account. */
  async setUsage(gigabytes: number): Promise<void> {
    await this.runSQL(
      `INSERT INTO account_usage (account_id, used_bytes) SELECT id, ${Math.round(gigabytes * GIB)} FROM accounts ON CONFLICT (account_id) DO UPDATE SET used_bytes = EXCLUDED.used_bytes`,
    )
  }

  async addUsage(gigabytes: number): Promise<void> {
    await this.runSQL(`UPDATE account_usage SET used_bytes = greatest(used_bytes + ${Math.round(gigabytes * GIB)}, 0)`)
  }

  /** Waits for the specified removals to reach the server and checks that pruning has retired them. */
  async forgetRemovals(targets: readonly FileTarget[]): Promise<void> {
    const filters = [...new Set(targets.map(buildFileFilter))]
    if (filters.length === 0) return
    const scope = '(' + filters.join(' OR ') + ')'
    await this.waitForRemovals(scope, filters.length)
    const aged = await this.runSQL(
      "WITH aged AS (UPDATE files SET committed_at = now() - interval '91 days' WHERE deleted AND " + scope +
        ' RETURNING 1) SELECT count(*) FROM aged;',
    )
    if (aged.trim() !== String(filters.length)) throw new Error('the scenario removal records changed before they were aged')
    await this.compose(['exec', '-T', 'sync', '/numen-sync', 'admin', 'prune-tombstones'])
    const verification = await this.runSQL(
      "SELECT (SELECT count(*) FROM files WHERE " + scope + ") || ':' || (SELECT count(*) FROM file_floors WHERE " + scope + ');',
    )
    if (verification.trim() !== '0:' + filters.length) throw new Error('the server did not prune the scenario removal records')
  }

  private async waitForRemovals(scope: string, count: number): Promise<void> {
    const deadline = Date.now() + REMOVAL_LIMIT_MS
    for (;;) {
      const result = await this.runSQL(
        'SELECT count(*) FROM files WHERE deleted AND ' + scope + ';',
        DATABASE,
        { timeout: Math.max(1, deadline - Date.now()) },
      )
      if (result.trim() === String(count)) return
      if (Date.now() >= deadline) throw new Error('the scenario removals did not reach the server')
      await wait(200)
    }
  }

  async makeBackup(): Promise<void> {
    await this.compose(['exec', '-T', 'postgres', 'pg_dump', '-U', 'postgres', '--format=custom', '--file', DUMP, DATABASE])
  }

  /** Binds a provider subscription to an account in the stand. */
  async bindSubscription(account: string, subscriptionId: string): Promise<void> {
    await this.compose(['exec', '-T', 'sync', '/numen-sync', 'admin', 'bind-subscription', '--account', account, '--subscription', subscriptionId])
  }

  /** Replaces the database with the backup, as an operator does, and tells the computers by a restore epoch when the step says so. */
  async restoreBackup(isTold: boolean): Promise<void> {
    await this.bucketTransfer.finish()
    await this.compose(['stop', '--timeout', '2', 'sync'])
    await this.runSQL(`DROP DATABASE IF EXISTS ${DATABASE} WITH (FORCE)`, 'postgres')
    await this.runSQL(`CREATE DATABASE ${DATABASE} OWNER ${OWNER}`, 'postgres')
    await this.compose(['exec', '-T', 'postgres', 'pg_restore', '-U', 'postgres', '--exit-on-error', '--dbname', DATABASE, DUMP])
    await this.compose(['start', 'sync'])
    await this.waitHealthy()
    if (isTold) await this.compose(['exec', '-T', 'sync', '/numen-sync', 'admin', 'issue-restore-epoch'])
  }
}
