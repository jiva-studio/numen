/** The person at the settings of the plugins: turning one off and, when the scenario ends, on again. */
import { expect, type Locator } from 'playwright/test'
import { getTroubleMessage } from './rules.js'
import { SettingsPage } from './components/SettingsPage.js'
import type { Scenario } from './scenario.js'

export class PluginDriver {
  private readonly disabled = new Set<string>()

  constructor(private readonly scenario: Scenario) {}

  async disable(name: string): Promise<void> {
    await this.scenario.ensureWorkspace()
    this.disabled.add(name)
    await this.setEnabled(name, false)
  }

  async enable(name: string): Promise<void> {
    await this.scenario.ensureWorkspace()
    await this.setEnabled(name, true)
    this.disabled.delete(name)
  }

  /** Each row names a plugin and its state, "enabled" or "disabled". */
  async setStates(rows: readonly Readonly<Record<string, string>>[]): Promise<void> {
    for (const row of rows) {
      const { plugin = '', state = '' } = row
      if (state !== 'enabled' && state !== 'disabled') throw new Error(`the state of the plugin "${plugin}" is "enabled" or "disabled", not "${state}"`)
      if (state === 'enabled') await this.enable(plugin)
      else await this.disable(plugin)
    }
  }

  async expectEnabled(name: string, isEnabled: boolean): Promise<void> {
    await this.scenario.ensureWorkspace()
    const toggle = await this.showToggle(name)
    await expect(toggle).toBeChecked({ checked: isEnabled })
  }

  async enableDisabled(): Promise<void> {
    const failures: string[] = []
    for (const name of [...this.disabled]) {
      try {
        await this.setEnabled(name, true)
        this.disabled.delete(name)
      } catch (error) {
        failures.push(`${name}: ${error instanceof Error ? error.message : String(error)}`)
      }
    }
    if (failures.length > 0) throw new Error(`could not enable again:\n${failures.join('\n')}`)
  }

  private async setEnabled(name: string, isEnabled: boolean): Promise<void> {
    const toggle = await this.showToggle(name)
    // The switch moves when the core has answered its write, so the click is not waited for to change it.
    if ((await toggle.isChecked()) !== isEnabled) await toggle.click()
    await expect(toggle).toBeChecked({ checked: isEnabled })
  }

  private async showToggle(name: string): Promise<Locator> {
    const { page } = this.scenario
    const field = page.getByRole('combobox', { name: 'Search the vault' })
    for (let press = 0; press < 2 && (await field.isVisible()); press += 1) await page.keyboard.press('Escape')
    await expect(field).toBeHidden()
    await page.keyboard.press('Control+p')
    await field.fill('Open settings')
    await page.getByRole('option', { name: /^Open settings$/ }).first().click()
    const settingsPage = new SettingsPage(page)
    const settings = settingsPage.getPanel()
    const toggle = settingsPage.getPluginSwitch(settings, name)
    const plugin = settingsPage.getPluginButton(settings, name)
    const alarm = settingsPage.getPluginAlarm(settings, name)
    // The settings open on the page of the plugin shown last, which may be another plugin.
    await expect(settings).toBeVisible()
    await expect(toggle.or(plugin).or(alarm).or(settingsPage.getBackButton()).first()).toBeVisible()
    if (!(await toggle.isVisible()) && !(await plugin.isVisible()) && !(await alarm.isVisible())) {
      await settingsPage.getBackButton().click()
      await expect(toggle.or(plugin).or(alarm).first()).toBeVisible()
    }
    if (await alarm.isVisible()) throw new Error(getTroubleMessage(name, await alarm.innerText()))
    if (!(await toggle.isVisible())) await plugin.click()
    await expect(toggle).toBeVisible()
    const notice = settingsPage.getPluginErrorNotice(settings)
    if (await notice.isVisible()) throw new Error(getTroubleMessage(name, await notice.innerText()))
    return toggle
  }
}
