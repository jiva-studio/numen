/**
 * The person at the settings of the plugins: turning one off and, when the scenario ends, on again,
 * the plugin versions the plugin registry revokes, and the code audits it publishes.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, type Locator } from 'playwright/test'
import { getTroubleMessage } from './rules.js'
import { SettingsPage } from './components/SettingsPage.js'
import type { Scenario } from './scenario.js'

const PLUGINS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../plugins')

interface PluginFolder {
  readonly folder: string
  readonly manifest: { readonly id?: string; readonly name?: string; readonly version?: string }
}

const listPluginFolders = (): PluginFolder[] =>
  fs
    .readdirSync(PLUGINS)
    .map((name) => path.join(PLUGINS, name))
    .filter((folder) => fs.existsSync(path.join(folder, 'manifest.json')))
    .map((folder) => ({
      folder,
      manifest: JSON.parse(fs.readFileSync(path.join(folder, 'manifest.json'), 'utf8')) as PluginFolder['manifest'],
    }))

const findPluginManifest = (name: string): { id: string; version: string } => {
  const found = listPluginFolders().find((one) => one.manifest.name === name && one.manifest.id)?.manifest
  if (!found?.id) throw new Error(`no plugin of the repository is named "${name}"`)
  return { id: found.id, version: found.version ?? '' }
}

/** The English sentence of a key of the plugin; a text that is not a key is returned unchanged. */
export const getEnglishText = (pluginId: string, text: string): string => {
  const folder = listPluginFolders().find((one) => one.manifest.id === pluginId)?.folder
  const file = folder === undefined ? '' : path.join(folder, 'locales', 'en.json')
  if (!fs.existsSync(file)) return text
  const texts = JSON.parse(fs.readFileSync(file, 'utf8')) as Record<string, string>
  return texts[text] ?? text
}

const findPluginId = (name: string): string => findPluginManifest(name).id

/** The results of an audit by the word the plugin page shows for each. */
const AUDIT_STATUSES: ReadonlyMap<string, string> = new Map([
  ['Passed', 'pass'],
  ['Warning', 'warn'],
  ['Failed', 'fail'],
])

interface AuditedPlugin {
  readonly id: string
  readonly version: string
  readonly audit: { version: string; status: string; records: Record<string, string>[] }
}

export class PluginDriver {
  private readonly disabled = new Set<string>()
  private readonly revoked: { id: string; version: string; reason: string }[] = []
  private readonly audited: AuditedPlugin[] = []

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

  /**
   * Makes the plugin registry list the plugin at the version, "installed" for the version the
   * application has, with an audit of that version: its result is the word the plugin page shows.
   */
  async audit(name: string, version: string, result: string, summary: string): Promise<void> {
    const status = AUDIT_STATUSES.get(result)
    if (status === undefined)
      throw new Error(`"${result}" is not a result of an audit: use ${[...AUDIT_STATUSES.keys()].join(', ')}`)
    const plugin = findPluginManifest(name)
    const audited = this.resolveVersion(name, version)
    const record = { version: audited, commit: '4f0c2a9e1b', auditedAt: '2026-12-05T10:00:00Z', status, summary }
    this.audited.push({ id: plugin.id, version: audited, audit: { version: audited, status, records: [record] } })
    await this.scenario.setEnvironment([
      { name: 'audited plugins', state: JSON.stringify(this.audited) },
    ])
  }

  /** The Code audit tab of the plugin shows the result, the version and the summary of an audit. */
  async expectAudit(name: string, result: string, version: string, summary: string): Promise<void> {
    const panel = await this.showAudit(name)
    const latest = panel.locator('section', {
      has: this.scenario.page.getByRole('heading', { level: 3, name: 'Latest audit', exact: true }),
    })
    await expect(latest.locator('header')).toContainText(result)
    await expect(latest.getByText(this.resolveVersion(name, version), { exact: true })).toBeVisible()
    await expect(panel.getByText(summary)).toBeVisible()
  }

  /** The Code audit tab of the plugin says the version the application has is not audited yet. */
  async expectNotAuditedYet(name: string): Promise<void> {
    const panel = await this.showAudit(name)
    const version = findPluginManifest(name).version
    await expect(panel.getByText(`Version ${version} is not audited yet.`, { exact: false })).toBeVisible()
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

  private resolveVersion(name: string, version: string): string {
    return version === 'installed' ? findPluginManifest(name).version : version
  }

  private async showAudit(name: string): Promise<Locator> {
    await this.scenario.ensureWorkspace()
    await this.showToggle(name)
    const settings = new SettingsPage(this.scenario.page).getPanel()
    await settings.getByRole('tab', { name: 'Code audit', exact: true }).click()
    return settings.getByRole('tabpanel', { name: 'Code audit', exact: true })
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
