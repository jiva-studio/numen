/** The Settings tab: the pages of the window and of each plugin, their rows, choices, texts and switches. */
import { expect, type Locator, type Page } from 'playwright/test'
import { escapeRegExp, getPluginNamePattern, getPluginRowPattern, getPluginSwitchPattern } from '../rules.js'

/** The pages of the window: Appearance holds how it looks, System the rest. */
export type WindowPage = 'System' | 'Appearance'
/** The first crumb of the path, Settings, opens the list of the pages. */
const HOME_CRUMB = /^Settings$/
const ALARM = 'button.plugins-list__alarm'
/** The buttons outside the path of the toolbar: a segment of the path carries the name of a page or a category. */
const OUTSIDE_PATH = 'button:not(nav *)'

export class SettingsPage {
  constructor(private readonly page: Page) {}

  getTab(): Locator {
    return this.page.getByRole('tab', { name: /^(Linked tab )?Settings Close Settings$/ })
  }

  getPanel(): Locator {
    return this.page.getByRole('tabpanel', { name: /^(Linked tab )?Settings Close Settings$/ })
  }

  /** A button of the page by its name that is not a segment of the path. */
  getPageButton(panel: Locator, name: RegExp): Locator {
    return panel.getByRole('button', { name }).and(panel.locator(OUTSIDE_PATH))
  }

  getBackButton(): Locator {
    return this.getPanel().getByRole('navigation', { name: 'Path', exact: true }).getByRole('button', { name: HOME_CRUMB })
  }

  /** Opens the page anew from the list of the pages, as the person does: a page reads what it shows when it opens. */
  async openPage(plugin?: string, windowPage: WindowPage = 'System'): Promise<Locator> {
    const panel = this.getPanel()
    await expect(panel).toBeVisible()
    const back = this.getBackButton()
    if (await back.isVisible()) await back.click()
    return this.showPage(plugin, windowPage)
  }

  /** The panel on the page of the plugin, or on the page of the window when no plugin is named; the tab is open already. */
  async showPage(plugin?: string, windowPage: WindowPage = 'System'): Promise<Locator> {
    const panel = this.getPanel()
    await expect(panel).toBeVisible()
    const entry = plugin === undefined ? new RegExp(`^${windowPage}`) : new RegExp(escapeRegExp(plugin), 'i')
    const current = panel.getByRole('navigation', { name: 'Path', exact: true }).locator('[aria-current="page"]')
    if (await current.filter({ hasText: entry }).isVisible()) return panel
    const button = this.getPageButton(panel, entry).first()
    // A page of one plugin hides the list of the pages: the way to another is back to the list.
    if (!(await button.isVisible())) await this.getBackButton().click()
    await button.click()
    return panel
  }

  /** The row of a setting: a line with its value. */
  getRow(panel: Locator, name: string): Locator {
    const title = this.page.locator('.settings__name', { hasText: new RegExp(`^${escapeRegExp(name)}$`) })
    return panel.locator('.settings__row').filter({ has: title })
  }

  async requireRow(panel: Locator, name: string): Promise<Locator> {
    const row = this.getRow(panel, name)
    await expect(row, `the page has no setting "${name}"`).toHaveCount(1)
    return row
  }

  getChoice(row: Locator): Locator {
    return row.locator('.settings__choice')
  }

  getSwitch(row: Locator): Locator {
    return row.getByRole('switch')
  }

  getValueInput(row: Locator): Locator {
    return row.locator('.settings__text-input').or(row.getByRole('spinbutton'))
  }

  getFixedValue(row: Locator): Locator {
    return row.locator('.settings__fixed')
  }

  /** The option of an open menu whose name starts with the value. */
  getOption(value: string): Locator {
    return this.page.getByRole('menuitemradio', { name: new RegExp(`^${escapeRegExp(value)}`) }).first()
  }

  getAnyOption(): Locator {
    return this.page.getByRole('menuitemradio').first()
  }

  getOptions(pattern: RegExp): Locator {
    return this.page.getByRole('menuitemradio', { name: pattern })
  }

  getPluginSwitch(panel: Locator, plugin: string): Locator {
    return panel.getByRole('switch', { name: getPluginSwitchPattern(plugin) })
  }

  /** The row of the plugin in the list: not the alarm card of a plugin in trouble, which has the name of the plugin too. */
  getPluginButton(panel: Locator, plugin: string): Locator {
    return this.getPageButton(panel, getPluginRowPattern(plugin)).and(panel.locator(`:not(${ALARM})`))
  }

  /** The reason in the bar of the page of a plugin that tells of a warning or an error of the plugin. */
  getPluginNotice(panel: Locator, reason: string): Locator {
    return panel.locator('.plugin-notice').getByText(reason, { exact: true })
  }

  /** Waits until the bar shows the reason and looks at every frame, as the bar may show it for less than a second. */
  async waitForPluginNotice(reason: string, timeout: number): Promise<void> {
    await this.page.waitForFunction(
      (text) => [...document.querySelectorAll('.plugin-notice__reason')].some((one) => one.textContent.trim() === text && one.checkVisibility()),
      reason,
      { timeout, polling: 'raf' },
    )
  }

  /** The bar of the page of a plugin that tells of an error of the plugin. */
  getPluginErrorNotice(panel: Locator): Locator {
    return panel.locator('.plugin-notice--error')
  }

  /** The alarm card of a plugin in trouble: the name of the plugin and the reason. */
  getPluginAlarm(panel: Locator, plugin: string): Locator {
    const name = this.page.locator('.plugins-list__alarm-name', { hasText: getPluginNamePattern(plugin) })
    return panel.locator(ALARM).filter({ has: name })
  }
}
