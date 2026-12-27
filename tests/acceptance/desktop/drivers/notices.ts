/** What a computer or a reader tells the person: the warnings of Numen Sync and the words the window shows. */
import { expect, type Locator } from 'playwright/test'
import type { ComputerName } from '../support/syncArguments.js'
import { ApplicationDriver } from './application.js'
import { SettingsPage } from './components/SettingsPage.js'
import { TaskList } from './components/TaskList.js'
import type { ComputerDriver } from './computer.js'
import type { SharedReaderDriver } from './shared-reader.js'
import type { SharingDriver } from './sharing.js'
import { SettingsDriver } from './settings.js'

/** A notice shows within a few passes of the plugin on both computers. */
const TOLD_LIMIT_MS = 20_000
const SYNC_PLUGIN_NAME = 'Numen Sync'

const escapePattern = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

export class NoticeDriver {
  constructor(
    private readonly computers: ComputerDriver,
    private readonly sharing: SharingDriver,
    private readonly readers: SharedReaderDriver,
  ) {}

  private async showSyncPage(computer: ComputerName): Promise<Locator> {
    const scenario = this.computers.getScenario(computer)
    return new SettingsDriver(scenario, new ApplicationDriver(scenario)).showPage(SYNC_PLUGIN_NAME)
  }

  /** Expects the page of Numen Sync in the settings to show the warning: the window shows a warning of a plugin there. */
  async expectSyncWarning(computer: ComputerName, text: string): Promise<void> {
    const panel = await this.showSyncPage(computer)
    const settings = new SettingsPage(this.computers.getScenario(computer).page)
    await expect(settings.getPluginNotice(panel, text)).toBeVisible({ timeout: TOLD_LIMIT_MS })
  }

  /** Expects the open page of Numen Sync to show the warning from the start of the action on; the next pass takes the warning away. */
  async expectSyncWarningDuring(computer: ComputerName, text: string, action: () => Promise<void>): Promise<void> {
    const panel = await this.showSyncPage(computer)
    const settings = new SettingsPage(this.computers.getScenario(computer).page)
    await expect(settings.getPluginNotice(panel, text)).toHaveCount(0)
    await Promise.all([settings.waitForPluginNotice(text, TOLD_LIMIT_MS), action()])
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
