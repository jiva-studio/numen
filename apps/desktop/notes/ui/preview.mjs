import { createServer } from 'vite'
import { chromium } from 'playwright'
const server = await createServer({ server: { host: '127.0.0.1', port: 5173, strictPort: true } })
await server.listen()
const browser = await chromium.launch()
try {
  for (const colorScheme of ['dark', 'light']) {
    const page = await browser.newPage({ viewport: { width: 920, height: 600 }, colorScheme })
    page.on('pageerror', console.error)
    page.on('console', (message) => { if (message.type() === 'error') console.error(message.text()) })
    await page.goto('http://127.0.0.1:5173/preview.html')
    await page.getByRole('button', { name: /Переименовать/ }).waitFor({ timeout: 30000 })
    await page.evaluate(() => document.fonts.ready)
    const save = (name) => page.screenshot({ path: 'preview/' + colorScheme + '-' + name + '.png' })
    await save('page')
    await page.getByRole('button', { name: /Открыть чат/ }).click()
    await page.getByRole('dialog').waitFor()
    await save('edit')
    await page.getByRole('textbox', { name: 'Сочетание клавиш' }).press('Control+Shift+e')
    await page.getByRole('button', { name: 'Переназначить' }).waitFor()
    await save('conflict')
    await page.getByRole('button', { name: 'Переназначить' }).click()
    await page.getByRole('dialog').waitFor({ state: 'hidden' })
    await page.getByRole('button', { name: /Открыть чат/ }).click()
    await page.getByRole('button', { name: 'Сбросить' }).waitFor()
    await save('reset')
    await page.getByRole('button', { name: 'Сбросить' }).click()
    await page.getByRole('dialog').waitFor({ state: 'hidden' })
    await page.getByRole('searchbox').fill('Ctrl+Shift+E')
    await page.getByRole('button', { name: /Открыть дерево файлов/ }).waitFor()
    await save('search')
    await page.close()
  }
} finally {
  await browser.close()
  await server.close()
}
