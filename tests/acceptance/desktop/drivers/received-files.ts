/** The person at the files another computer sent: finding them in the file tree and reading the notes among them. */
import path from 'node:path'
import { expect } from 'playwright/test'
import { NoteText } from './components/NoteEditor.js'
import { isConflictCopy } from './conflict-copies.js'
import { FileTreeDriver } from './file-tree.js'
import type { Scenario } from './scenario.js'
import { TabDriver } from './tabs.js'

export class ReceivedFilesDriver {
  private readonly tabs: TabDriver
  private readonly tree: FileTreeDriver

  constructor(scenario: Scenario) {
    this.tabs = new TabDriver(scenario)
    this.tree = new FileTreeDriver(scenario)
  }

  async expectFile(filePath: string, timeout: number): Promise<void> {
    await this.tree.expectRow(filePath, Date.now() + timeout)
  }

  /** Expects the file tree to show the note, opens it from there and expects its tab to show the text and no other. */
  async expectNote(notePath: string, text: string, timeout: number): Promise<void> {
    const deadline = Date.now() + timeout
    await this.tree.expectRow(notePath, deadline)
    const shown = await this.openNote(notePath)
    await expect
      .poll(() => shown.readAsWritten(), { message: `the tab of the note "${notePath}" shows the text`, timeout: Math.max(1, deadline - Date.now()) })
      .toBe(text)
  }

  /** Expects the file tree to show a conflict copy of the note next to it, and the tab of that copy to show the text. */
  async expectConflictCopy(title: string, text: string, timeout: number): Promise<void> {
    await expect
      .poll(() => this.readConflictCopies(title), { message: `the window shows the conflict copies of the note "${title}"`, timeout })
      .toContain(text)
  }

  private async readConflictCopies(title: string): Promise<string[]> {
    const files = await this.tree.listShownRows(path.posix.dirname(`${title}.md`))
    const texts: string[] = []
    for (const copy of files.filter((one) => isConflictCopy(one, title))) {
      texts.push(await (await this.openNote(copy)).readAsWritten())
    }
    return texts
  }

  private async openNote(notePath: string): Promise<NoteText> {
    await this.tabs.openFile(notePath)
    return new NoteText(await this.tabs.getTabPanel('note', 'at', notePath))
  }
}
