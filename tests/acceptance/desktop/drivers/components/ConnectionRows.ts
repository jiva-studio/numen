/** The rows of a setting of a plugin that holds connections: each row is a connection and the values of its fields, such as a model. */
import { expect, type Locator, type Page } from 'playwright/test'
import { escapeRegExp } from '../rules.js'

const SETTING = 'section.connection-rows'
const SETTING_NAME = '.island-card__title'
const ROW = 'li.connection-rows__row'
const CONNECTION = 'Connection'
/**
 * How long a field stays busy while its values are listed: the longest the core gives a read of them, which is
 * that of a provider that holds a grant and starts other plugins to answer (GrantedReadTimeout).
 */
const LISTING_LIMIT_MS = 70_000
/** The note in place of the rows when no value matches and the field takes no typed text. */
const NOTHING_FOUND = '.searchable-list__status'

export class ConnectionRows {
  constructor(private readonly page: Page) {}

  /** The block of the setting with the title, which holds its rows and the button that adds one. */
  getSetting(panel: Locator, title: string): Locator {
    const name = this.page.locator(SETTING_NAME, {
      hasText: new RegExp(`^${escapeRegExp(title)}$`),
    })
    return panel.locator(SETTING).filter({ has: name })
  }

  getRows(setting: Locator): Locator {
    return setting.locator(ROW)
  }

  /** The rows are shown once the connections are read; until then the setting has neither a row nor the button that adds one. */
  async waitUntilListed(setting: Locator): Promise<void> {
    await expect(this.getAddButton(setting).or(this.getRows(setting)).first()).toBeVisible()
  }

  private getAddButton(setting: Locator): Locator {
    return setting.getByRole('button', { name: 'Add connection' })
  }

  /** A setting of one row shows its row at once; a setting of more rows adds one with Add connection. */
  async add(setting: Locator): Promise<Locator> {
    const addButton = this.getAddButton(setting)
    await this.waitUntilListed(setting)
    if ((await addButton.count()) === 0) {
      await expect(this.getRows(setting)).toHaveCount(1)
      return this.getRows(setting).first()
    }
    const before = await this.getRows(setting).count()
    await addButton.click()
    await expect(this.getRows(setting)).toHaveCount(before + 1)
    return this.getRows(setting).nth(before)
  }

  async removeLast(setting: Locator): Promise<void> {
    const count = await this.getRows(setting).count()
    await setting.getByRole('button', { name: `Remove row ${count}`, exact: true }).click()
    await expect(this.getRows(setting)).toHaveCount(count - 1)
  }

  async chooseConnection(row: Locator, name: string): Promise<void> {
    await this.getField(row, CONNECTION).click()
    await this.page.getByRole('option', { name: new RegExp(`^${escapeRegExp(name)}`) }).click()
  }

  /**
   * A field is chosen from the list the service gives once the list has arrived and holds the value. A list that
   * missed values the service could not read is asked again when the field opens, so a value it lacks is looked
   * for in a second opening; a field of text then takes the value typed.
   */
  async chooseValue(row: Locator, field: string, value: string): Promise<void> {
    const button = this.getField(row, field)
    const search = this.page.getByRole('combobox', { name: `Search ${field.toLowerCase()}` })
    const listed = this.page
      .getByRole('option', { name: value, exact: true })
      .or(this.page.getByRole('option', { name: new RegExp(`^${escapeRegExp(value)}.*\\|`) }))
      .first()
    for (const opening of [1, 2]) {
      await button.click()
      const option = this.page.getByRole('menuitemradio', { name: value, exact: true })
      await expect(search.or(option).first()).toBeVisible()
      if ((await search.count()) === 0) {
        await option.click()
        return
      }
      await search.fill(value)
      await expect(button).not.toHaveAttribute('aria-busy', 'true', { timeout: LISTING_LIMIT_MS })
      const found = this.page.getByRole('option').filter({ hasText: value })
      await expect(found.or(this.page.locator(NOTHING_FOUND)).first()).toBeVisible()
      if (await listed.isVisible()) {
        await listed.click()
        return
      }
      if (opening === 1) {
        await search.press('Escape')
        await expect(search).toHaveCount(0)
      }
    }
    await search.press('Enter')
    await expect(
      button,
      `the field "${field}" lists no "${value}" and takes no typed value`,
    ).toContainText(value)
  }

  /** The button of a field of a row: Connection, or a field of the connection such as Model; it reads the value chosen. */
  getField(row: Locator, field: string): Locator {
    return row.getByRole('button', { name: field, exact: true })
  }

  /** Waits until any write of the setting in flight has been answered by the vault. */
  async waitUntilSaved(setting: Locator): Promise<void> {
    await expect(setting).not.toHaveAttribute('aria-busy', 'true')
  }
}
