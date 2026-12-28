/** A text file edited in a tab of the window, and what its folder holds afterwards. */
import fs from 'node:fs'
import path from 'node:path'
import { test, expect, readSavedStates, type Locator, type Page } from '../../support/test.js'
import { getTab } from '../../support/layout.js'
import { openFromFiles } from '../../support/workspace.js'
import { callRPC, createUniqueTitle, getVaultPath, readVaultFile } from '../../support/vault.js'

const WRITE_TEXT = '**/numen.v1.FileService/WriteTextFile'
const WATCH_QUIT = '/numen.v1.WindowService/WatchWindowClose'
const QUIT_EVENT = 'e2e:quit'
const NOT_SAVED = 'Numen is not responding; the text was not saved.'
const REMOVED = 'Saving paused: the file was removed from the vault. Your text is kept.'

let folder = ''

const getDiskPath = (file: string): string => path.join(getVaultPath(), file)

const writeFile = (file: string, text: string): void => {
  fs.mkdirSync(path.dirname(getDiskPath(file)), { recursive: true })
  fs.writeFileSync(getDiskPath(file), text)
}

const listNames = (): string[] => fs.readdirSync(getDiskPath(folder)).sort()

const getPanel = (page: Page, name: string): Locator =>
  page.getByRole('tabpanel', { name: `${name} Close ${name}`, exact: true })

const getText = (page: Page, name: string): Locator =>
  getPanel(page, name).locator('.text-editor .cm-content')

const openTextFile = async (page: Page, file: string): Promise<Locator> => {
  await openFromFiles(page, [folder, file])
  const text = getText(page, path.posix.basename(file))
  await expect(text).toBeVisible()
  return text
}

const typeAtEnd = async (page: Page, text: Locator, typed: string): Promise<void> => {
  await text.click()
  await page.keyboard.press('ControlOrMeta+End')
  await page.keyboard.type(typed)
}

const pressCloseButton = (page: Page, name: string): Promise<void> =>
  getTab(page, name)
    .getByRole('button', { name: `Close ${name}` })
    .click()

const encodeFrame = (flags: number, message: object): Buffer => {
  const json = Buffer.from(JSON.stringify(message))
  const header = Buffer.alloc(5)
  header.writeUInt8(flags, 0)
  header.writeUInt32BE(json.length, 1)
  return Buffer.concat([header, json])
}

// The stream stays open after the request, as the one of the application does: the window drops the
// answer of a flush whose stream has ended, and a routed response ends at once.
const openQuitStream = async (page: Page): Promise<() => Promise<void>> => {
  const bytes = [
    ...encodeFrame(0, { token: 'quit-test' }),
    ...encodeFrame(0, { token: 'quit-test', isFlushRequired: true }),
  ]
  await page.addInitScript(
    ({ method, event, message }) => {
      const sendRequest = window.fetch.bind(window)
      window.fetch = (input, init) => {
        const url = input instanceof Request ? input.url : String(input)
        if (!url.endsWith(method)) return sendRequest(input, init)
        const body = new ReadableStream<Uint8Array>({
          start: (stream) =>
            window.addEventListener(event, () => stream.enqueue(new Uint8Array(message)), {
              once: true,
            }),
        })
        const headers = { 'Content-Type': 'application/connect+json' }
        return Promise.resolve(new Response(body, { headers }))
      }
    },
    { method: WATCH_QUIT, event: QUIT_EVENT, message: bytes },
  )
  return async () => {
    await page.evaluate((event) => window.dispatchEvent(new Event(event)), QUIT_EVENT)
  }
}

test.beforeEach(() => {
  folder = createUniqueTitle('lists')
})

test.afterEach(() => {
  fs.rmSync(getDiskPath(folder), { recursive: true, force: true })
})

test.describe('A text file typed in', () => {
  test('is written after a pause with the line breaks it had', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\r\nBread\r\n')
    const text = await openTextFile(page, file)

    await typeAtEnd(page, text, 'Eggs')

    await expect.poll(() => readVaultFile(request, file)).toBe('Milk\r\nBread\r\nEggs')
    expect(listNames()).toStrictEqual(['todo.txt'])
  })

  test('is written before its tab closes', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const text = await openTextFile(page, file)

    await typeAtEnd(page, text, 'Eggs')
    await pressCloseButton(page, 'todo.txt')

    await expect(getTab(page, 'todo.txt')).toHaveCount(0)
    expect(await readVaultFile(request, file)).toBe('Milk\nEggs')
  })

  test('takes typing and is written when it was empty', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, '')
    const text = await openTextFile(page, file)

    await typeAtEnd(page, text, 'Milk')

    await expect.poll(() => readVaultFile(request, file)).toBe('Milk')
  })
})

test.describe('A text file whose save fails', () => {
  test('keeps its tab open at two closes, and closes once the save works', async ({
    page,
    request,
  }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const text = await openTextFile(page, file)
    await page.route(WRITE_TEXT, (route) => route.abort())

    await typeAtEnd(page, text, 'Eggs')
    const strip = getPanel(page, 'todo.txt').getByRole('alert')
    await expect(strip).toContainText(NOT_SAVED)

    for (let close = 0; close < 2; close++) {
      const isTried = page.waitForRequest(WRITE_TEXT)
      await pressCloseButton(page, 'todo.txt')
      await isTried
      await expect(strip).toContainText(NOT_SAVED)
      await expect(text).toContainText('Eggs')
    }
    expect(await readVaultFile(request, file)).toBe('Milk\n')

    await page.unroute(WRITE_TEXT)
    await pressCloseButton(page, 'todo.txt')
    await expect(getTab(page, 'todo.txt')).toHaveCount(0)
    expect(await readVaultFile(request, file)).toBe('Milk\nEggs')
  })

  test('shows the version on disk when the person takes it', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const text = await openTextFile(page, file)
    await page.route(WRITE_TEXT, (route) => route.abort())
    await typeAtEnd(page, text, 'Eggs')

    const strip = getPanel(page, 'todo.txt').getByRole('alert')
    await strip.getByRole('button', { name: 'Use disk version' }).click()

    await expect(strip).toHaveCount(0)
    await expect(text).not.toContainText('Eggs')
    await expect(text).toContainText('Milk')
    expect(await readVaultFile(request, file)).toBe('Milk\n')
  })

  test('shows a prompt at the quit, and is written when the person keeps it', async ({
    page,
    request,
  }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const requestQuit = await openQuitStream(page)
    const text = await openTextFile(page, file)
    await page.route(WRITE_TEXT, (route) => route.abort())
    await typeAtEnd(page, text, 'Eggs')
    await expect(getPanel(page, 'todo.txt').getByRole('alert')).toContainText(NOT_SAVED)

    await requestQuit()
    const prompt = page.getByRole('alertdialog')
    await expect(prompt).toContainText(file)

    await page.unroute(WRITE_TEXT)
    await prompt.getByRole('button', { name: 'Keep my version' }).click()
    await expect.poll(() => readVaultFile(request, file)).toBe('Milk\nEggs')
    await expect(prompt).toHaveCount(0)
  })
})

test.describe('A text file changed on disk', () => {
  test('is shown as it is on disk while nothing is unsaved', async ({ page }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const text = await openTextFile(page, file)

    writeFile(file, 'Tea\n')

    await expect(text).toContainText('Tea', { timeout: 20_000 })
    await expect(text).not.toContainText('Milk')
    expect(listNames()).toStrictEqual(['todo.txt'])
  })

  test('is kept in a conflict copy when the unsaved text is written', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\n')
    const text = await openTextFile(page, file)
    await page.route(WRITE_TEXT, (route) => route.abort())
    await typeAtEnd(page, text, 'Eggs')
    await expect(getPanel(page, 'todo.txt').getByRole('alert')).toContainText(NOT_SAVED)

    writeFile(file, 'Tea\n')
    await page.unroute(WRITE_TEXT)
    await typeAtEnd(page, text, ' and salt')

    await expect.poll(() => readVaultFile(request, file)).toBe('Milk\nEggs and salt')
    const names = listNames()
    expect(names).toHaveLength(2)
    const copy = names.find((one) => one !== 'todo.txt')
    expect(copy).toMatch(/^todo \(conflict .+\)\.txt$/)
    expect(await readVaultFile(request, `${folder}/${copy}`)).toBe('Tea\n')
  })

  test('is made again with the text on screen after it was removed', async ({ page, request }) => {
    const file = `${folder}/todo.txt`
    writeFile(file, 'Milk\r\n')
    const text = await openTextFile(page, file)

    fs.rmSync(getDiskPath(file))
    const strip = getPanel(page, 'todo.txt').getByRole('alert')
    await expect(strip).toContainText(REMOVED, { timeout: 20_000 })
    await expect(text).toContainText('Milk')
    await strip.getByRole('button', { name: 'Recreate it' }).click()

    await expect(strip).toHaveCount(0)
    await expect.poll(() => fs.existsSync(getDiskPath(file))).toBe(true)
    expect(await readVaultFile(request, file)).toBe('Milk\r\n')
  })
})

test.describe('A text file renamed while its tab is open', () => {
  test('is shown by its new name, written at its new path and found there again', async ({
    page,
    request,
  }) => {
    const file = `${folder}/todo.txt`
    const renamed = `${folder}/shopping.txt`
    writeFile(file, 'Milk\n')
    await openTextFile(page, file)

    await callRPC(request, 'FileService/MoveFile', { from: file, to: renamed })

    await expect(getTab(page, 'shopping.txt')).toBeVisible()
    await expect(getTab(page, 'todo.txt')).toHaveCount(0)
    await typeAtEnd(page, getText(page, 'shopping.txt'), 'Eggs')
    await expect.poll(() => readVaultFile(request, renamed)).toBe('Milk\nEggs')
    expect(listNames()).toStrictEqual(['shopping.txt'])

    await getTab(page, 'Files').click()
    await page.locator(`[data-tree-row="${renamed}"]`).press('Enter')
    await expect(getText(page, 'shopping.txt')).toBeVisible()
    await expect(getTab(page, 'shopping.txt')).toHaveCount(1)

    await expect
      .poll(async () => [...(await readSavedStates(request)).keys()])
      .toContain(renamed)
    await page.reload()
    await expect(getTab(page, 'shopping.txt')).toBeVisible()
    await getTab(page, 'shopping.txt').click()
    await expect(getText(page, 'shopping.txt')).toContainText('Eggs')
  })

  test('is written at its new path when a folder above it was renamed', async ({
    page,
    request,
  }) => {
    const file = `${folder}/old/todo.txt`
    writeFile(file, 'Milk\n')
    await openFromFiles(page, [folder, `${folder}/old`, file])
    const text = getText(page, 'todo.txt')
    await expect(text).toBeVisible()

    await callRPC(request, 'FileService/MoveFile', { from: `${folder}/old`, to: `${folder}/new` })
    await expect
      .poll(async () => [...(await readSavedStates(request)).keys()])
      .toContain(`${folder}/new/todo.txt`)
    await typeAtEnd(page, text, 'Eggs')

    await expect.poll(() => readVaultFile(request, `${folder}/new/todo.txt`)).toBe('Milk\nEggs')
    expect(listNames()).toStrictEqual(['new'])
  })
})
