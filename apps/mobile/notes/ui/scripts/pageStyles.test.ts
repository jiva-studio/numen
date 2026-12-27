// @vitest-environment node
/**
 * The stylesheets of the page: a real build of a small page with the CSS options of the phone's build.
 */
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, expect, it } from 'vitest'
import { build } from 'vite'
import config from '../vite.config'

const folders: string[] = []

afterEach(() => {
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true })
})

it('keeps light-dark() in a stylesheet, so the color scheme of the page chooses the palette', async () => {
  const root = mkdtempSync(join(tmpdir(), 'numen-page-'))
  folders.push(root)
  writeFileSync(join(root, 'index.html'), '<link rel="stylesheet" href="./page.css" />')
  writeFileSync(join(root, 'page.css'), 'body { background: light-dark(#fff, #000); }')

  await build({ configFile: false, root, logLevel: 'silent', css: config.css })

  const assets = join(root, 'dist', 'assets')
  const [sheet] = readdirSync(assets).filter((name) => name.endsWith('.css'))
  expect(readFileSync(join(assets, sheet), 'utf8')).toContain('light-dark(')
})
