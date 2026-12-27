/** The text of a note in its panel: typing at the end, replacing words, links and the banner. */
import { expect, type Locator } from 'playwright/test'
import { escapeRegExp } from '../rules.js'
import type { Host } from './host.js'
import { TabPanels } from './TabPanel.js'

/** The text of a note in the panel of its tab. */
export class NoteText {
  readonly content: Locator

  constructor(panel: Locator) {
    this.content = panel.locator('.note__text .cm-content')
  }

  /** The text on the screen with the marks of its links: the editor shows them where the text is selected. */
  async readAsWritten(): Promise<string> {
    await this.content.press('ControlOrMeta+a')
    return (await this.content.innerText()).trimEnd()
  }
}

export class NoteEditor {
  private readonly panels: TabPanels

  constructor(
    private readonly host: Host,
    private readonly title: string,
  ) {
    this.panels = new TabPanels(host)
  }

  getPanel(): Locator {
    return this.panels.getByNote(this.title)
  }

  getText(): Locator {
    return new NoteText(this.getPanel()).content
  }

  /** The text of the line that holds the cursor, or null while the editor draws no cursor: the cursor is read where the editor draws it. */
  async readCursorLine(): Promise<string | null> {
    return this.getText().evaluate((content) => {
      const cursor = content.closest('.cm-editor')?.querySelector('.cm-cursor-primary, .cm-cursor')
      if (!cursor) return null
      const box = cursor.getBoundingClientRect()
      const middle = box.top + box.height / 2
      for (const line of content.querySelectorAll('.cm-line')) {
        const rect = line.getBoundingClientRect()
        if (rect.top <= middle && middle <= rect.bottom) return line.textContent
      }
      return null
    })
  }

  /** The alert the note shows above its text. */
  getBanner(): Locator {
    return this.getPanel().getByRole('alert')
  }

  /** The first place in the text that has the words of a link. */
  link(name: string): Locator {
    return this.getText().getByText(name, { exact: false }).first()
  }

  /** The person selects the whole text of the note and types another. */
  async enterText(typed: string): Promise<void> {
    await this.getText().click()
    await this.host.page.keyboard.press('ControlOrMeta+a')
    await this.host.page.keyboard.type(typed)
  }

  /** The person selects the whole text of the note and types it again with the words replaced. */
  async replace(from: string, to: string): Promise<void> {
    const getText = this.getText()
    await getText.click()
    const current = (await getText.innerText()).replace(/\n$/, '')
    if (!current.includes(from)) throw new Error(`the note has no "${from}" to replace: it reads "${current}"`)
    await this.host.page.keyboard.press('ControlOrMeta+a')
    await this.host.page.keyboard.type(current.replace(from, to))
  }

  /** The first completion of the open list that begins with the label, once it shows. */
  async getCompletion(label: string): Promise<Locator> {
    const option = this.host.page
      .locator('.cm-tooltip-autocomplete')
      .getByRole('option', { name: new RegExp(`^${escapeRegExp(label)}`) })
      .first()
    await expect(option).toBeVisible()
    return option
  }
}
