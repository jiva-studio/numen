import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test, expect, type Locator } from '../../support/test.js'
import { createNoteWithBody } from '../../support/layout.js'
import { openFromFiles } from '../../support/workspace.js'
import {
  createUniqueTitle,
  destroyNote,
  getNotePanel,
  getVaultPath,
  readNote,
  waitForSavedBody,
} from '../../support/vault.js'

const fixture = new URL('../../../../../../tools/plugin-stories/src/fixtures/', import.meta.url)
const survey = readFileSync(new URL('Lake survey.md', fixture), 'utf8')
const log = readFileSync(new URL('Survey log.md', fixture), 'utf8')
const picture = readFileSync(new URL('lake.png', fixture))

async function pastePicture(editor: Locator, name: string): Promise<void> {
  await editor.press('ControlOrMeta+Home')
  await editor.press('End')
  await editor.evaluate(
    (element, { name, bytes }) => {
      const transfer = new DataTransfer()
      transfer.items.add(new File([new Uint8Array(bytes)], name, { type: 'image/png' }))
      element.dispatchEvent(
        new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: transfer }),
      )
    },
    { name, bytes: [...picture] },
  )
}

test(
  'edits the survey with all six plugins and saves its picture and linked section',
  { tag: '@smoke' },
  async ({ page, request }) => {
    const title = createUniqueTitle('Lake survey')
    const target = createUniqueTitle('Survey log')
    const image = `${title}.png`
    const path = await createNoteWithBody(
      request,
      title,
      'notes',
      survey.replace('Survey log', target).replace('![The lake at sunrise](lake.png)', ''),
    )
    const linked = await createNoteWithBody(request, target, 'notes', log)
    try {
      await openFromFiles(page, ['notes', path])
      const pane = getNotePanel(page, path)
      const cell = pane.locator('.cm-table td').first()
      const section = pane.locator('.cm-embed .cm-content')
      await expect(cell).toHaveText('North shore')
      await expect(pane.locator('.cm-callout-title')).toHaveAttribute('aria-expanded', 'false')
      await expect(pane.locator('svg[id^="numen-mermaid-"]')).toBeVisible()
      await expect(pane.locator('.katex')).toHaveCount(2)
      await expect(section).toContainText('wind picked up')
      await cell.press('End')
      await page.keyboard.type('x')
      await waitForSavedBody(request, path, '| North shorex | 1.2 | 08:00 |')
      await section.getByText('The wind picked up at the pier.').click()
      await page.keyboard.press('End')
      await page.keyboard.type('x')
      await waitForSavedBody(request, linked, 'The wind picked up at the pier.x')
      expect((await readNote(request, linked)).body).toContain('The depth gauge is in the boat.')
      await pastePicture(pane.locator('.cm-content').first(), image)
      await waitForSavedBody(request, path, `![${image}](${encodeURIComponent(image)})`)
      expect(readFileSync(join(getVaultPath(), 'notes', image))).toEqual(picture)
      await page.keyboard.press('ArrowDown')
      await expect(pane.locator('.cm-picture img')).toHaveJSProperty('naturalWidth', 480)
    } finally {
      await page.close()
      await destroyNote(request, path)
      await destroyNote(request, linked)
      await destroyNote(request, `notes/${image}`)
    }
  },
)
