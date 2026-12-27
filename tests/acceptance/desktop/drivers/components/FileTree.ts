/** The file tree of the Files tab: its rows, their folding and the menu of a row. */
import { expect, type Locator, type Page } from 'playwright/test'

export class FileTree {
  constructor(private readonly page: Page) {}

  async showTab(): Promise<void> {
    await this.page.getByRole('tab', { name: /^(Linked tab )?Files/ }).click()
  }

  getRow(entryPath: string): Locator {
    return this.page.locator(`[data-tree-row="${entryPath}"]`)
  }

  /** The paths of the rows on the screen. */
  async listRows(): Promise<string[]> {
    const rows = this.page.locator('[data-tree-row]').filter({ visible: true })
    return rows.evaluateAll((all) => all.map((row) => row.getAttribute('data-tree-row') ?? ''))
  }

  /** The tags a row shows, read from the list its tag dots hold; none when the row has no dots. */
  async readTags(row: Locator): Promise<string[]> {
    const dots = row.locator('[data-tag-dots]')
    if ((await dots.count()) === 0) return []
    const held = (await dots.first().getAttribute('data-tags')) ?? '[]'
    return (JSON.parse(held) as string[]).sort()
  }

  /** Unfolds the folder row, which Enter folds when it is open already. */
  async expand(row: Locator): Promise<void> {
    if ((await row.getAttribute('aria-expanded')) !== 'true') await row.press('Enter')
    await expect(row).toHaveAttribute('aria-expanded', 'true')
  }

  /** Unfolds the folder at the path once its row is shown. */
  async expandFolder(folderPath: string, timeout?: number): Promise<void> {
    const parent = this.getRow(folderPath)
    await expect(parent).toBeVisible({ timeout })
    await this.expand(parent)
  }

  async openMenu(row: Locator): Promise<void> {
    await row.click({ button: 'right' })
  }

  getMenuItem(label: string): Locator {
    return this.page.getByRole('menuitem', { name: label, exact: true })
  }

  getFirstMenuItem(): Locator {
    return this.page.getByRole('menuitem').first()
  }

  /** The menu item that opens a submenu. */
  getSubmenuItem(): Locator {
    return this.page.getByRole('menuitem').and(this.page.locator('[aria-haspopup="menu"]'))
  }
}
