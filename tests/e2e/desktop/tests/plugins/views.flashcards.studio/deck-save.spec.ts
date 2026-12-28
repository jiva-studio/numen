/** The saving of a deck open in a tab: the window saves the text, and the plugin reads and writes the file. */
import fs from 'node:fs'
import path from 'node:path'
import {
  test,
  expect,
  type APIRequestContext,
  type Locator,
  type Page,
  type Request,
} from '../../support/test.js'
import { getGraph, openWorkspace } from '../../support/workspace.js'
import { destroyNotes, getRow, getTab, showInFiles } from '../../support/layout.js'
import {
  callRPC,
  createUniqueTitle,
  getVaultPath,
  listFilePaths,
  readVaultFile,
  revealTreeRow,
} from '../../support/vault.js'

const FOLDER = 'cards'
const WRITE_DECK = '**/md.numen.views.flashcards.studio/WriteDeck'
const DISK_VERSION = 'Use disk version'

const createDeckText = (title: string, height: string): string => `---
type: deck
title: ${title}
---

## Heron ^h4k7m2xq9f

[[Animal]]

### Name

Heron

### Height

${height}
`

const writeDeckFile = (deck: string, height: string): void =>
  fs.writeFileSync(
    path.join(getVaultPath(), deck),
    createDeckText(path.posix.basename(deck, '.md'), height),
  )

const getTitle = (deck: string): string => path.posix.basename(deck, '.md')

const getPanel = (page: Page, deck: string): Locator =>
  page.getByRole('tabpanel', { name: `${getTitle(deck)} Close ${getTitle(deck)}`, exact: true })

const getField = (page: Page, deck: string, field = 'Height', card = 'Card 1'): Locator =>
  getPanel(page, deck)
    .getByRole('article', { name: card, exact: true })
    .getByRole('textbox', { name: field, exact: true })

const openDeck = async (page: Page, deck: string): Promise<void> => {
  await (await revealTreeRow(page, deck)).press('Enter')
  await expect(getField(page, deck)).toBeEnabled()
}

const closeTab = (page: Page, deck: string): Promise<void> =>
  page.getByRole('button', { name: `Close ${getTitle(deck)}`, exact: true }).click()

const expectOnDisk = async (
  request: APIRequestContext,
  deck: string,
  text: string,
): Promise<void> => {
  await expect.poll(() => readVaultFile(request, deck)).toContain(text)
}

const refuseWrites = async (page: Page): Promise<() => Promise<void>> => {
  await page.route(WRITE_DECK, (route) => route.fulfill({ json: { error: 'body_unwritable' } }))
  return () => page.unroute(WRITE_DECK)
}

const holdQuit = async (page: Page): Promise<() => Promise<void>> => {
  await page.addInitScript(() => {
    const send = globalThis.fetch
    const encode = (message: object): Uint8Array => {
      const json = new TextEncoder().encode(JSON.stringify(message))
      const frame = new Uint8Array(json.length + 5)
      new DataView(frame.buffer).setUint32(1, json.length)
      frame.set(json, 5)
      return frame
    }
    globalThis.fetch = (input, init) => {
      const url = input instanceof globalThis.Request ? input.url : String(input)
      if (!url.endsWith('/WatchWindowClose')) return send(input, init)
      const body = new ReadableStream<Uint8Array>({
        start: (stream) => {
          stream.enqueue(encode({ token: 'quit-test' }))
          document.addEventListener('numen-test-quit', () =>
            stream.enqueue(encode({ token: 'quit-test', isFlushRequired: true })),
          )
        },
      })
      return Promise.resolve(
        new Response(body, { headers: { 'Content-Type': 'application/connect+json' } }),
      )
    }
  })
  return () =>
    page.evaluate(() => {
      document.dispatchEvent(new Event('numen-test-quit'))
    })
}

const waitForQuitReport = (page: Page, result: string): Promise<Request> =>
  page.waitForRequest(
    (request) =>
      request.url().endsWith('/ReportPendingWork') && (request.postData() ?? '').includes(result),
  )

test.describe('The saving of a deck', () => {
  let deck = ''

  test.beforeEach(() => {
    deck = `${FOLDER}/${createUniqueTitle('Shore birds')}.md`
    writeDeckFile(deck, 'about 1 m')
  })

  test.afterEach(async ({ request }) => {
    const stem = getTitle(deck).slice('Shore birds '.length)
    const made = (await listFilePaths(request, FOLDER)).filter((one) => one.includes(stem))
    await destroyNotes(request, made)
  })

  test('writes a value after a pause in the typing', async ({ page, request }) => {
    await openWorkspace(page)
    await openDeck(page, deck)

    await getField(page, deck).fill('1.2 m')

    await expectOnDisk(request, deck, '1.2 m')
    await expect(getField(page, deck)).toHaveValue('1.2 m')
  })

  test('gives a card made in the tab one card id, which the next save keeps', async ({
    page,
    request,
  }) => {
    await openWorkspace(page)
    await openDeck(page, deck)
    await getPanel(page, deck).getByRole('button', { name: 'Add a card' }).click()
    await getPanel(page, deck).getByRole('button', { name: 'Animal', exact: true }).click()
    const readCardIds = async (): Promise<string[]> =>
      [...(await readVaultFile(request, deck)).matchAll(/^## .*\^(\w+)$/gm)].map(
        ([, cardId]) => cardId ?? '',
      )

    await getField(page, deck, 'Name', 'Card 2').fill('Otter')
    await expectOnDisk(request, deck, '## Otter ^')
    const cardIds = await readCardIds()
    await getField(page, deck, 'Name', 'Card 2').fill('Sea otter')
    await expectOnDisk(request, deck, '## Sea otter ^')

    expect(cardIds).toHaveLength(2)
    expect(await readCardIds()).toStrictEqual(cardIds)
  })

  test('keeps the tab open at each close while the text cannot be saved', async ({
    page,
    request,
  }) => {
    await openWorkspace(page)
    await openDeck(page, deck)
    const acceptWrites = await refuseWrites(page)
    await getField(page, deck).fill('1.2 m')
    const alert = getPanel(page, deck).getByRole('alert')
    await expect(alert).toContainText('File not saved.')

    const attemptClose = async (): Promise<void> => {
      const refused = page.waitForResponse(WRITE_DECK)
      await closeTab(page, deck)
      await refused
      await expect(alert).toContainText('File not saved.')
      await expect(getField(page, deck)).toHaveValue('1.2 m')
    }
    await attemptClose()
    await attemptClose()

    await acceptWrites()
    await alert.getByRole('button', { name: DISK_VERSION }).click()
    await expect(getField(page, deck)).toHaveValue('about 1 m')
    await closeTab(page, deck)
    await expect(getTab(page, getTitle(deck))).toHaveCount(0)
    expect(await readVaultFile(request, deck)).toContain('about 1 m')
  })

  test('shows the version another program wrote while nothing is unsaved', async ({
    page,
    request,
  }) => {
    await openWorkspace(page)
    await openDeck(page, deck)

    writeDeckFile(deck, 'about 90 cm')

    await expect(getField(page, deck)).toHaveValue('about 90 cm')
    await getField(page, deck).fill('1.2 m')
    await expectOnDisk(request, deck, '1.2 m')
    expect(await listFilePaths(request, FOLDER)).not.toContainEqual(
      expect.stringContaining('conflict'),
    )
  })

  test('keeps the version of another program in a conflict copy while text is unsaved', async ({
    page,
    request,
  }) => {
    await openWorkspace(page)
    await openDeck(page, deck)
    const acceptWrites = await refuseWrites(page)
    await getField(page, deck).fill('1.2 m')
    await expect(getPanel(page, deck).getByRole('alert')).toContainText('File not saved.')

    writeDeckFile(deck, 'about 90 cm')
    await expect(getField(page, deck)).toHaveValue('1.2 m')
    await acceptWrites()
    await getField(page, deck).fill('1.3 m')

    await expectOnDisk(request, deck, '1.3 m')
    const stem = getTitle(deck)
    const copies = (await listFilePaths(request, FOLDER)).filter(
      (one) => one.includes(stem) && one !== deck,
    )
    expect(copies).toHaveLength(1)
    expect(await readVaultFile(request, copies[0] ?? '')).toContain('about 90 cm')
  })

  test('goes on at the new path after a rename', async ({ page, request }) => {
    await openWorkspace(page)
    await openDeck(page, deck)
    const renamed = deck.replace('Shore birds', 'Shore waders')
    const from = deck

    const answer = await callRPC(request, 'FileService/MoveFile', { from, to: renamed })
    expect(answer['error']).toBeUndefined()
    await expect(getTab(page, getTitle(renamed))).toBeVisible()
    await getField(page, renamed).fill('1.2 m')

    await expectOnDisk(request, renamed, '1.2 m')
    expect(await listFilePaths(request, FOLDER)).not.toContain(from)
    deck = renamed
  })

  test('holds the quit until the person settles the text that cannot be saved', async ({
    page,
    request,
  }) => {
    const requestQuit = await holdQuit(page)
    await openWorkspace(page)
    await openDeck(page, deck)
    const acceptWrites = await refuseWrites(page)
    await getField(page, deck).fill('1.2 m')
    await expect(getPanel(page, deck).getByRole('alert')).toContainText('File not saved.')

    const held = waitForQuitReport(page, 'FLUSH_RESULT_UNSAVED')
    await requestQuit()
    await held
    const prompt = page.getByRole('alertdialog')
    await expect(prompt).toContainText(getTitle(deck))

    await acceptWrites()
    const written = waitForQuitReport(page, 'FLUSH_RESULT_WRITTEN')
    await prompt.getByRole('button', { name: 'Keep my version' }).click()
    await written
    await expect(prompt).toHaveCount(0)
    await expectOnDisk(request, deck, '1.2 m')
  })

  test('is done before the tab moves to another window, where the deck is edited on', async ({
    page,
    context,
    request,
  }) => {
    await openWorkspace(page)
    const other = await context.newPage()
    await other.goto('/')
    await expect(getGraph(other)).toBeVisible()
    await showInFiles(other, [FOLDER])
    await getRow(other, `${FOLDER}/Animals.md`).press('Enter')
    await expect(getTab(other, 'Animals')).toBeVisible()
    await openDeck(page, deck)
    await getField(page, deck).fill('1.2 m')

    const target = page.getByRole('menuitem', { name: /^Animals/ })
    await expect(async () => {
      await getTab(page, getTitle(deck)).click({ button: 'right' })
      const moveItem = page.getByRole('menuitem', { name: 'Move to window', exact: true })
      await expect(moveItem).toBeVisible({ timeout: 1000 })
      await moveItem.focus()
      await moveItem.press('ArrowRight')
      await expect(target).toBeVisible({ timeout: 1000 })
    }).toPass()
    await target.click()

    await expect(getTab(page, getTitle(deck))).toHaveCount(0)
    await getTab(other, getTitle(deck)).click()
    await expect(getField(other, deck)).toHaveValue('1.2 m')
    await getField(other, deck).fill('1.3 m')
    await expectOnDisk(request, deck, '1.3 m')
  })

  test('shows a value saved in one window in the tab another window has of the deck', async ({
    page,
    context,
  }) => {
    await openWorkspace(page)
    await openDeck(page, deck)
    const other = await context.newPage()
    await other.goto('/')
    await expect(getGraph(other)).toBeVisible()
    await openDeck(other, deck)

    await getField(page, deck).fill('1.2 m')

    await expect(getField(other, deck)).toHaveValue('1.2 m')
  })
})
