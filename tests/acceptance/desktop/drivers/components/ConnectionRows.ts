/** The rows of a setting of a plugin that holds connections: each row is a connection and the values of its fields, such as a model. */
import { expect, type Locator, type Page } from 'playwright/test'
import { escapeRegExp } from '../rules.js'

const SETTING = 'section.connection-rows'
const SETTING_NAME = '.island-card__title'
const ROW = 'li.connection-rows__row'
const CONNECTION = 'Connection'
/**
 * How long the service may take to list the values of a field; the field is busy until it has. A list can start
 * the plugins that give it and then wait on a request to the service, which may take up to 60 seconds.
 */
const LISTING_LIMIT_MS = 60_000
/** How long a list that has arrived may take to show the value searched for. */
const SHOWING_LIMIT_MS = 1_000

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

  /** A setting of one row shows its row at once; a setting of more rows adds one with Add connection. */
  async add(setting: Locator): Promise<Locator> {
    const addButton = setting.getByRole('button', { name: 'Add connection' })
    await expect(addButton.or(this.getRows(setting)).first()).toBeVisible()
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
      if (
        await listed.waitFor({ timeout: SHOWING_LIMIT_MS }).then(
          () => true,
          () => false,
        )
      ) {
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
