import { test, expect, type Page } from '../../support/test.js'
import { openWorkspace } from '../../support/workspace.js'
import { writeSetting } from '../../support/vault.js'

/** `--numen-surface` in the Dracula theme of the preset themes plugin. */
const DRACULA_SURFACE = '#21222c'
const PRESET_THEMES_ID = 'md.numen.themes.presets'
const DRACULA_THEME = `plugin:${PRESET_THEMES_ID}/dracula`
const DEFAULT_THEME = 'preset:numen'

const getThemeStyle = (page: Page): Promise<string> =>
  page.evaluate(
    () => document.head.querySelector('style[data-appearance="theme"]')?.textContent ?? '',
  )

const getServedThemeStyle = async (page: Page): Promise<string> => {
  const html = await (await page.request.get('/')).text()
  return /<style data-appearance="theme">([^<]*)<\/style>/.exec(html)?.[1] ?? ''
}

const reloadWindow = async (page: Page): Promise<void> => {
  await page.reload()
  await expect(page.getByRole('tabpanel').first()).toBeVisible()
}

test.describe('A theme of the preset themes plugin', () => {
  test.describe.configure({ timeout: 120_000 })

  test('is painted in the window and in the served HTML, and falls back when its plugin is disabled', async ({
    page,
    request,
  }) => {
    await openWorkspace(page)
    try {
      await writeSetting(request, ['app', 'appearance', 'theme'], DRACULA_THEME)
      await expect.poll(() => getThemeStyle(page)).toContain(DRACULA_SURFACE)

      // The server writes the theme into the page it sends, so the first frame is already drawn in it.
      await expect.poll(() => getServedThemeStyle(page)).toContain(DRACULA_SURFACE)
      await reloadWindow(page)
      await expect.poll(() => getThemeStyle(page)).toContain(DRACULA_SURFACE)

      await writeSetting(request, [PRESET_THEMES_ID, 'enabled'], false)
      await expect.poll(() => getServedThemeStyle(page)).not.toContain(DRACULA_SURFACE)
      await reloadWindow(page)
      await expect.poll(() => getThemeStyle(page)).not.toContain(DRACULA_SURFACE)
    } finally {
      await writeSetting(request, [PRESET_THEMES_ID, 'enabled'], true)
      await writeSetting(request, ['app', 'appearance', 'theme'], DEFAULT_THEME)
    }
  })
})
