/** The person at the Settings tab: the settings of the window and of each plugin, read and changed. */
import { expect, type Locator } from 'playwright/test'
import type { ApplicationDriver } from './application.js'
import { ConnectionRows } from './components/ConnectionRows.js'
import { ConnectionsPage } from './components/ConnectionsPage.js'
import { SettingsPage, type WindowPage } from './components/SettingsPage.js'
import { escapeRegExp } from './rules.js'
import type { Scenario } from './scenario.js'

const OPEN_SETTINGS = 'Open settings'
/** The settings of the window on the page Appearance; the others are on System. */
const APPEARANCE_SETTINGS = new Set(['Theme', 'Light or dark', 'Interface size', 'Reading size'])

const parseSwitch = (name: string, value: string): boolean => {
  if (value !== 'On' && value !== 'Off') throw new Error(`the setting "${name}" is a switch: its value is "On" or "Off", not "${value}"`)
  return value === 'On'
}

export class SettingsDriver {
  constructor(
    private readonly scenario: Scenario,
    private readonly application: ApplicationDriver,
  ) {}

  private get settings(): SettingsPage {
    return new SettingsPage(this.scenario.page)
  }

  private async openTab(): Promise<void> {
    await this.scenario.ensureWorkspace()
    const tab = this.settings.getTab()
    if ((await tab.count()) === 0) await this.application.runCommand(OPEN_SETTINGS)
    else await tab.click()
  }

  /** The panel on the page of the plugin, or on the page of the window when no plugin is named. */
  async showPage(plugin?: string, windowPage?: WindowPage): Promise<Locator> {
    await this.openTab()
    return this.settings.showPage(plugin, windowPage)
  }

  async openPage(plugin?: string, windowPage?: WindowPage): Promise<Locator> {
    await this.openTab()
    return this.settings.openPage(plugin, windowPage)
  }

  async showPluginSection(plugin: string, section: string): Promise<Locator> {
    const page = await this.showPage(plugin)
    await page.getByRole('tab', { name: section, exact: true }).click()
    return page.getByRole('tabpanel', { name: section, exact: true })
  }

  private async showPageOf(name: string, plugin?: string): Promise<Locator> {
    return this.showPage(plugin, APPEARANCE_SETTINGS.has(name) ? 'Appearance' : 'System')
  }

  /** The panel on the page "Connections". */
  async showConnections(): Promise<Locator> {
    await this.openTab()
    const panel = this.settings.getPanel()
    await expect(panel).toBeVisible()
    const entry = new ConnectionsPage(this.scenario.page).getEntry(panel)
    // A page hides the list of the pages: the way to another is back to the list.
    if (!(await entry.isVisible())) await this.settings.getBackButton().click()
    await entry.click()
    return panel
  }

  async set(name: string, value: string, plugin?: string): Promise<void> {
    const row = await this.settings.requireRow(await this.showPageOf(name, plugin), name)
    const toggle = this.settings.getSwitch(row)
    if ((await toggle.count()) > 0) {
      const isOn = parseSwitch(name, value)
      if ((await toggle.isChecked()) !== isOn) await toggle.click()
      await expect(toggle).toBeChecked({ checked: isOn })
      return
    }
    const choice = this.settings.getChoice(row)
    if ((await choice.count()) === 0) {
      const input = this.settings.getValueInput(row)
      await expect(input, `the setting "${name}" has an editable field`).toHaveCount(1)
      await input.fill(value)
      await input.press('Tab')
      return
    }
    await this.openChoices(choice)
    const option = this.settings.getOption(value)
    await expect(option, `the setting "${name}" has no option "${value}"`).toBeVisible()
    await option.click()
  }

  async expectValue(name: string, value: string, plugin?: string): Promise<void> {
    const row = await this.settings.requireRow(await this.showPageOf(name, plugin), name)
    const toggle = this.settings.getSwitch(row)
    if ((await toggle.count()) > 0) {
      await expect(toggle).toBeChecked({ checked: parseSwitch(name, value) })
      return
    }
    const choice = this.settings.getChoice(row)
    if ((await choice.count()) > 0) await expect(choice).toHaveText(value)
    else await expect(this.settings.getValueInput(row)).toHaveValue(value)
  }

  private async openChoices(choice: Locator): Promise<void> {
    // A notice over the rows goes once the plugin has checked a change and moves the rows up,
    // even between the press and the release of a pointer: a key reaches the line wherever it is.
    await choice.press('Enter')
  }

  private async countOptions(row: Locator, option: string): Promise<number> {
    const pattern = new RegExp(escapeRegExp(option))
    const choice = this.settings.getChoice(row)
    if ((await choice.count()) === 0) {
      const fixed = this.settings.getFixedValue(row)
      await expect(fixed, 'the setting has neither a menu of options nor one fixed option').toHaveCount(1)
      return pattern.test(await fixed.innerText()) ? 1 : 0
    }
    await this.openChoices(choice)
    await expect(this.settings.getAnyOption()).toBeVisible()
    const count = await this.settings.getOptions(pattern).count()
    await this.scenario.page.keyboard.press('Escape')
    return count
  }

  async expectOption(name: string, option: string, has: boolean, plugin?: string): Promise<void> {
    const row = await this.settings.requireRow(await this.showPageOf(name, plugin), name)
    await expect.poll(() => this.countOptions(row, option)).toBe(has ? 1 : 0)
  }

  async expectField(plugin: string, name: string, has: boolean): Promise<void> {
    const panel = await this.showPageOf(name, plugin)
    const field = this.settings.getRow(panel, name).or(new ConnectionRows(this.scenario.page).getSetting(panel, name))
    await expect(field).toHaveCount(has ? 1 : 0)
  }
}
