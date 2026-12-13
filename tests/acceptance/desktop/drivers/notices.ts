/** What a computer or a reader tells the person: the warnings of Numen Sync and the words the window shows. */
import { expect } from 'playwright/test'
import type { ComputerName } from '../support/syncArguments.js'
import { TaskList } from './components/TaskList.js'
import type { ComputerDriver } from './computer.js'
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

export const readSyncWarnings = async (scenario: Scenario): Promise<string[]> =>
  getSyncWarnings(await scenario.getServer().readStreamHead(WATCH_HEALTH, {}))

export class NoticeDriver {
  constructor(
    private readonly computers: ComputerDriver,
    private readonly sharing: SharingDriver,
    private readonly readers: SharedReaderDriver,
  ) {}

  async expectSyncWarning(computer: ComputerName, text: string): Promise<void> {
    const scenario = this.computers.getScenario(computer)
    await expect
      .poll(() => readSyncWarnings(scenario), { message: `Numen Sync reports "${text}" on the ${computer} computer`, timeout: TOLD_LIMIT_MS })
      .toContain(text)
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
    } finally {
      stop.abort()
    }
  }

  /** Expects the teller to see the words on the screen: any text the window shows, whatever its case, or a failed task of the task list. */
  async expectTold(teller: string, text: string): Promise<void> {
    if (teller === 'the reader') return this.readers.expectTold('reader', text)
    if (teller === 'the second reader') return this.readers.expectTold('second reader', text)
    if (teller === 'the person' && this.sharing.isRefusedWith(text)) return
    const scenario = this.computers.getScenario(teller === 'the person' ? 'first' : 'second')
    const words = new RegExp(escapePattern(text), 'i')
    const tasks = new TaskList(scenario.page)
    await expect
      .poll(async () => (await scenario.page.getByText(words).first().isVisible()) || ((await tasks.canOpen()) && (await tasks.count(text, true)) > 0), {
        message: `${teller} is told "${text}"`,
        timeout: TOLD_LIMIT_MS,
      })
      .toBe(true)
  }
}
