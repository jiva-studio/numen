/**
 * The person at the settings of the plugins: turning one off and, when the scenario ends, on again,
 * and the plugin versions the plugin registry revokes.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, type Locator } from 'playwright/test'
import { getTroubleMessage } from './rules.js'
import { SettingsPage } from './components/SettingsPage.js'
import type { Scenario } from './scenario.js'

const PLUGINS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../plugins')

/** The id of the plugin of this repository whose manifest has the name. */
const findPluginId = (name: string): string => {
  for (const folder of fs.readdirSync(PLUGINS)) {
    const file = path.join(PLUGINS, folder, 'manifest.json')
    if (!fs.existsSync(file)) continue
    const manifest = JSON.parse(fs.readFileSync(file, 'utf8')) as { id?: string; name?: string }
    if (manifest.name === name && manifest.id) return manifest.id
  }
  throw new Error(`no plugin of the repository is named "${name}"`)
}

export class PluginDriver {
  private readonly disabled = new Set<string>()
  private readonly revoked: { id: string; version: string; reason: string }[] = []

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
      if (state !== 'enabled' && state !== 'disabled')
        throw new Error(
          `the state of the plugin "${plugin}" is "enabled" or "disabled", not "${state}"`,
        )
      if (state === 'enabled') await this.enable(plugin)
      else await this.disable(plugin)
    }
  }

  /** Makes the plugin registry revoke the version of the plugin, every version where it is "any". */
  async revoke(name: string, version: string, reason: string): Promise<void> {
    this.revoked.push({
      id: findPluginId(name),
      version: version === 'any' ? '*' : version,
      reason,
    })
    await this.scenario.setEnvironment([
      { name: 'revoked plugins', state: JSON.stringify(this.revoked) },
    ])
  }

  async expectRevoked(name: string, reason: string): Promise<void> {
    await this.scenario.ensureWorkspace()
    await this.showToggle(name)
    const settings = new SettingsPage(this.scenario.page).getPanel()
    await expect(settings.getByRole('alert').filter({ hasText: reason })).toBeVisible()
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
    for (let press = 0; press < 2 && (await field.isVisible()); press += 1)
      await page.keyboard.press('Escape')
    await expect(field).toBeHidden()
    await page.keyboard.press('Control+p')
    await field.fill('Open settings')
    await page
      .getByRole('option', { name: /^Open settings$/ })
      .first()
      .click()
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
