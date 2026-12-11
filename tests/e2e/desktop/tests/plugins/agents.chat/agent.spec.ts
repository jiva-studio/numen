import { test, expect, type Page } from '../../support/test.js'
import { TOOL_NOTE_PATH, TOOL_PROMPT } from '../../../scripts/stand-ins.mjs'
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
      // The step is taken down when the model is asked again, so every text it takes is recorded.
      await page.evaluate(() => {
        const texts = new Set<string>()
        window.toolCallTexts = texts
        const read = () =>
          document.querySelectorAll('.tool-call').forEach((one) => texts.add(one.textContent ?? ''))
        new MutationObserver(read).observe(document.body, {
          subtree: true,
          childList: true,
          characterData: true,
        })
      })
      await page.getByRole('button', { name: 'Send' }).first().click()

      await expect
        .poll(() => page.evaluate(() => [...(window.toolCallTexts ?? [])]), { timeout: 20_000 })
        .toContain(`Write Note${TOOL_NOTE_PATH}`)
      await expect(page.locator('.tool-call')).toHaveCount(0)
    } finally {
      await destroyNote(request, TOOL_NOTE_PATH)
    }
  })
})

declare global {
  interface Window {
    toolCallTexts?: Set<string>
  }
}
