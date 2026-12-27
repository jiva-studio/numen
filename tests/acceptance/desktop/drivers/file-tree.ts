/** The person at the file tree: finding a file or a folder in it, moving it, running a command on it. */
import { expect, type Locator } from 'playwright/test'
import { dragRowOnto } from '../../../e2e/desktop/tests/support/layout.js'
import { listFiles } from '../../../e2e/desktop/tests/support/vault.js'
import { FileTree } from './components/FileTree.js'
import { TaskList } from './components/TaskList.js'
import { assertEntry, getAncestors, getTableBody } from './rules.js'
import type { Scenario } from './scenario.js'

export class FileTreeDriver {
  constructor(private readonly scenario: Scenario) {}

  private get tree(): FileTree {
    return new FileTree(this.scenario.page)
  }

  private async showTree(): Promise<void> {
    await this.scenario.ensureWorkspace()
    await this.scenario.closePalette()
    await new TaskList(this.scenario.page).close()
    await this.tree.showTab()
  }

  private async getRow(entryPath: string, deadline?: number): Promise<Locator> {
    const getTimeout = (): number | undefined => (deadline === undefined ? undefined : Math.max(1, deadline - Date.now()))
    await this.showTree()
    for (const folder of getAncestors(entryPath)) await this.tree.expandFolder(folder, getTimeout())
    const row = this.tree.getRow(entryPath)
    await expect(row).toBeVisible({ timeout: getTimeout() })
    return row
  }

  /** Expects the tree to show the file or the folder before the deadline, a time in milliseconds. */
  async expectRow(entryPath: string, deadline: number): Promise<void> {
    await this.getRow(entryPath, deadline)
  }

  /** The paths of the rows the tree shows, with the folder unfolded; "." is the top of the vault. */
  async listShownRows(folder: string): Promise<string[]> {
    if (folder === '.') await this.showTree()
    else await this.tree.expand(await this.getRow(folder))
    return this.tree.listRows()
  }

  private async getEntryRow(entry: string, entryPath: string): Promise<Locator> {
    const row = await this.getRow(entryPath)
    const parent = entryPath.split('/').slice(0, -1).join('/')
    const found = (await listFiles(this.scenario.page.request, parent)).find(
      (one) => one.path === entryPath,
    )
    if (!found) throw new Error(`the vault has no file or folder at "${entryPath}"`)
    assertEntry(entry, entryPath, found.isFolder)
    return row
  }

  async open(entry: string, entryPath: string): Promise<void> {
    const row = await this.getEntryRow(entry, entryPath)
    // Enter folds a folder that is open already, as the folders above an opened file are.
    await this.tree.expand(row)
  }

  async move(filePath: string, folderPath: string): Promise<void> {
    const file = await this.getEntryRow('file', filePath)
    const folder = await this.getEntryRow('folder', folderPath)
    await dragRowOnto(this.scenario.page, file, folder)
  }

  /** Each file of the table shows its tags and no other: a file with an empty tag shows none. */
  async expectShowsFiles(rows: readonly (readonly string[])[]): Promise<void> {
    const wanted = new Map<string, string[]>()
    for (const [file = '', tag = ''] of getTableBody(rows, ['file', 'tag'])) {
      wanted.set(file, [...(wanted.get(file) ?? []), ...(tag === '' ? [] : [tag])])
    }
    const files = [...wanted].sort((a, b) => Number(b[1].length > 0) - Number(a[1].length > 0))
    for (const [file, tags] of files) {
      const row = await this.getEntryRow('file', file)
      await expect
        .poll(() => this.tree.readTags(row), {
          message: `the tags the file tree shows for "${file}"`,
        })
        .toStrictEqual([...tags].sort())
    }
  }

  async runCommandOn(label: string, entry: string, entryPath: string): Promise<void> {
    await this.tree.openMenu(await this.getEntryRow(entry, entryPath))
    const item = this.tree.getMenuItem(label)
    await expect(this.tree.getFirstMenuItem()).toBeVisible()
    if ((await item.count()) === 0) {
      const group = this.tree.getSubmenuItem()
      await expect(group).toHaveCount(1)
      await group.focus()
      await group.press('ArrowRight')
    }
    await item.first().click()
  }
}
