import { test, expect, type Page } from '../../support/test.js'
import { TOOL_NOTE_PATH, TOOL_NOTE_TITLE, TOOL_PROMPT } from '../../../scripts/stand-ins.mjs'
import { openWorkspace } from '../../support/workspace.js'
import { destroyNote } from '../../support/vault.js'

const openAgentPanel = async (page: Page) => {
  await openWorkspace(page)
  await page.getByText('Agent').first().click()
  const input = page.getByRole('textbox', { name: 'Ask about the vault' }).first()
  await expect(input).toBeVisible()
  return input
}

test.describe('Agent Plugin and Interface', () => {
  test('saves a burst of typing once and restores the complete chat draft', async ({ page }) => {
    const input = await openAgentPanel(page)
    const prefix = 'Unsent'
    const question = prefix + ' question about these notes'
    let writes = 0
    page.on('request', (request) => {
      if (request.url().endsWith('/WriteOpenTabs') && request.postDataBuffer()?.includes(prefix)) {
        writes++
      }
    })
    const saved = page.waitForResponse(
      (response) =>
        response.ok() &&
        response.url().endsWith('/WriteOpenTabs') &&
        !!response.request().postDataBuffer()?.includes(question),
    )
    await input.pressSequentially(question, { delay: 50 })
    await saved
    expect(writes).toBe(1)

    await page.reload()
    await expect(input).toHaveValue(question)
  })

  test('shows the tool call in the turn', async ({ page, request }) => {
    try {
      const input = await openAgentPanel(page)
      await input.fill(TOOL_PROMPT)
      await page.getByRole('button', { name: 'Send' }).first().click()

      const call = page.locator('.thread__turn[data-state="settled"] .tool-call', {
        hasText: `Create Note${TOOL_NOTE_TITLE}`,
      })
      await expect(call).toBeVisible({ timeout: 20_000 })
    } finally {
      await destroyNote(request, TOOL_NOTE_PATH)
    }
  })
})
