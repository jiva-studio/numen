/** What a computer or a reader tells the person: the warnings of Numen Sync and the words the window shows. */
import { expect } from 'playwright/test'
import type { ComputerDriver, ComputerName } from './computer.js'
import type { SharedReaderDriver } from './shared-reader.js'
import type { SharingDriver } from './sharing.js'
import type { Scenario } from './scenario.js'
import { SYNC_PLUGIN } from './sync.js'
import type { JsonObject } from '../../../e2e/desktop/tests/support/json.js'

/** A notice shows within a few passes of the plugin on both computers. */
const TOLD_LIMIT_MS = 20_000

const escapePattern = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

const WATCH_HEALTH = 'PluginHealthService/WatchHealth'

const getSyncWarnings = (head: JsonObject): string[] => {
  const items = (head['items'] ?? []) as { pluginId?: string; text?: string }[]
  return items.flatMap((one) => (one.pluginId === SYNC_PLUGIN && one.text !== undefined ? [one.text] : []))
}

const readSyncWarnings = async (scenario: Scenario): Promise<string[]> =>
  getSyncWarnings(await scenario.getServer().readStreamHead(WATCH_HEALTH, {}))

const diagnostics = async (scenario: Scenario): Promise<string> => {
  const server = scenario.getServer()
  const [health, log] = await Promise.all([
    server.readStreamHead(WATCH_HEALTH, {}),
    server.readStreamHead('LogService/WatchLogs', {}),
  ])
  const items = (health['items'] ?? []) as { pluginId?: string; key?: string; detail?: string }[]
  const entries = (log['entries'] ?? []) as { source?: string; message?: string; propertiesJson?: Record<string, string> }[]
  const categories: readonly (readonly [string, RegExp])[] = [
    ['unreachable', /unreachable/i], ['connection-refused', /connection refused/i],
    ['connection-reset', /connection reset/i], ['eof', /\bEOF\b/i],
    ['timeout', /time ?out|deadline/i], ['health-rejected', /(?:reporting|clearing) the health item/i],
    ['invalid-argument', /invalid_argument/i], ['internal', /internal:/i],
    ['unknown', /unknown:/i], ['canceled', /context cancel/i],
    ['generic-detail', /something went wrong in sync/i], ['folder-missing', /folder.*missing/i],
    ['host-missing', /a file or a folder of the vault is gone/i], ['stalled', /sync server stopped sending/i],
    ['sync-pass', /a pass over a vault failed/i], ['transport', /failed to parse|malformed|protocol error/i],
    ['request', /http request|connect|dial tcp/i], ['bad-status', /404|502|503/i],
  ]
  const plugin = entries.filter((entry) => entry.source === SYNC_PLUGIN)
  const matches = (message: string) => categories.filter(([, pattern]) => pattern.test(message)).map(([name]) => name)
  return JSON.stringify({
    health: items.filter((item) => item.pluginId === SYNC_PLUGIN).map((item) => ({
      key: item.key,
      detail: /^numen-diagnostic [a-z0-9*._,= -]+$/i.test(item.detail ?? '') ? item.detail : matches(item.detail ?? ''),
    })),
    logs: plugin.slice(-20).map((entry) => matches((entry.message ?? '') + ' ' + Object.values(entry.propertiesJson ?? {}).join(' '))),
  })
}

export class NoticeDriver {
  constructor(
    private readonly computers: ComputerDriver,
    private readonly sharing: SharingDriver,
    private readonly readers: SharedReaderDriver,
  ) {}

  async expectSyncWarning(computer: ComputerName, text: string): Promise<void> {
    const scenario = this.computers.getScenario(computer)
    try {
      await expect
        .poll(() => readSyncWarnings(scenario), { message: `Numen Sync reports "${text}" on the ${computer} computer`, timeout: TOLD_LIMIT_MS })
        .toContain(text)
    } catch (error) {
      throw new Error(`sync warning diagnostic ${await diagnostics(scenario)}`, { cause: error })
    }
  }

  async expectSyncWarningDuring(computer: ComputerName, text: string, action: () => Promise<void>): Promise<void> {
    const server = this.computers.getScenario(computer).getServer()
    const stop = new AbortController()
    const signal = AbortSignal.any([stop.signal, AbortSignal.timeout(TOLD_LIMIT_MS)])
    try {
      await new Promise<void>((resolve, reject) => {
        let running: Promise<void> | undefined
        server.readStreamUntil(WATCH_HEALTH, {}, (message) => {
          if (running !== undefined) return getSyncWarnings(message).includes(text)
          running = action()
          running.catch(reject)
          return false
        }, signal).then(() => running).then(resolve, reject)
      })
    } catch (error) {
      throw new Error(`sync warning diagnostic ${await diagnostics(this.computers.getScenario(computer))}`, { cause: error })
    } finally {
      stop.abort()
    }
  }

  /** Expects the teller to see the words: in a warning of Numen Sync, or by any text the window shows, whatever its case. */
  async expectTold(teller: string, text: string): Promise<void> {
    if (teller === 'the reader') return this.readers.expectTold('reader', text)
    if (teller === 'the second reader') return this.readers.expectTold('second reader', text)
    if (teller === 'the person' && this.sharing.isRefusedWith(text)) return
    const scenario = this.computers.getScenario(teller === 'the person' ? 'first' : 'second')
    const words = new RegExp(escapePattern(text), 'i')
    await expect
      .poll(async () => (await readSyncWarnings(scenario)).includes(text) || scenario.page.getByText(words).first().isVisible(), {
        message: `${teller} is told "${text}"`,
        timeout: TOLD_LIMIT_MS,
      })
      .toBe(true)
  }
}
