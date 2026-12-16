// Drives the page of the phone for device-check.sh: one action per call, through the devtools socket of the WebView
// that device-check.sh forwards to CDP_PORT. Each call connects again, since the page is new after every start of
// the application. A wait that runs out exits 1 and names what it waited for.
//
// Usage: node device-check-page.mjs ACTION [ARGUMENTS]
import { _android as android, chromium } from 'playwright'

/** @typedef {import('playwright').Page} Page */
/** @typedef {import('playwright').Locator} Locator */
/** @typedef {{ page: Page, close?: () => Promise<void> }} OpenedPage */
/** @typedef {(page: Page, ...args: string[]) => Promise<void>} Action */

const CDP_URL = `http://127.0.0.1:${process.env.CDP_PORT ?? '9333'}`
const PACKAGE = process.env.PACKAGE ?? 'md.numen.notes'
const PAGE_ORIGIN = 'http://localhost'
const WAIT_MS = 60_000
const POLL_MS = 1_000
const NOT_DOWNLOADED = 'Not downloaded'

/** @param {string} id */
const byTestId = (id) => `[data-testid="${id}"]`

class WaitError extends Error {}

/** @returns {Promise<OpenedPage>} */
async function openPage() {
  try {
    const browser = await chromium.connectOverCDP(CDP_URL)
    const page = browser.contexts().flatMap((context) => context.pages()).find((one) => one.url().startsWith(PAGE_ORIGIN))
    if (page === undefined) throw new WaitError(`no page of ${PAGE_ORIGIN} in the WebView at ${CDP_URL}`)
    return { page }
  } catch (error) {
    if (error instanceof WaitError) throw error
    return openPageOfDevice()
  }
}

// The fallback when the WebView refuses connectOverCDP: playwright's own adb client.
/** @returns {Promise<OpenedPage>} */
async function openPageOfDevice() {
  const device = (await android.devices()).at(0)
  if (device === undefined) throw new WaitError('no device on adb')
  const webView = await device.webView({ pkg: PACKAGE }, { timeout: WAIT_MS })
  return { page: await webView.page(), close: () => device.close() }
}

/**
 * @param {string} what
 * @param {() => Promise<boolean>} check
 */
async function waitFor(what, check) {
  const deadline = Date.now() + WAIT_MS
  for (;;) {
    if (await check()) return
    if (Date.now() > deadline) throw new WaitError(`waited ${WAIT_MS / 1000} s for ${what}`)
    await new Promise((resolve) => setTimeout(resolve, POLL_MS))
  }
}

/** @param {Locator} locator */
const isShown = (locator) => locator.first().isVisible()

// The page opens the opening note of the vault in a sheet over everything else once it has read it.
/** @param {Page} page */
async function closeOpeningNote(page) {
  const editor = page.locator(byTestId('editor'))
  const isOpened = await editor.waitFor({ state: 'visible', timeout: 3_000 }).then(() => true, () => false)
  if (isOpened) await page.locator(byTestId('leave')).click()
}

/** @param {Page} page */
async function openSyncScreen(page) {
  const screen = page.locator(byTestId('sync-screen'))
  await closeOpeningNote(page)
  if (!(await isShown(screen))) await page.locator(byTestId('open-sync')).click()
  await waitFor('the Numen Sync screen', () => isShown(screen))
}

/** @param {Page} page */
async function closeSyncScreen(page) {
  await page.locator(byTestId('close-sync')).click()
  await waitFor('the Numen Sync screen to close', async () => !(await isShown(page.locator(byTestId('sync-screen')))))
}

/** @param {string} text */
const toExactPattern = (text) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`)

/**
 * @param {Page} page
 * @param {string} name
 */
function getRow(page, name) {
  const label = page.locator(`${byTestId('row-tap')} > span:first-child`, { hasText: toExactPattern(name) })
  return page.locator(byTestId('file-row')).filter({ has: label })
}

// Starts the page again and waits for the Notes tab to list the vault.
/** @param {Page} page */
async function reloadToNotes(page) {
  await page.reload()
  await waitFor('the notes of the vault', () => isShown(page.locator(`${byTestId('note-list')}, ${byTestId('notes-empty')}`)))
  await closeOpeningNote(page)
}

/** @param {Page} page */
async function openFilesTab(page) {
  await page.locator(byTestId('tab-files')).click()
  await waitFor('the file tree', () => isShown(page.locator(byTestId('file-row'))))
}

// Lists the root again in the Files tab and opens each folder of the path; returns the row of the last part, which
// may be absent.
/**
 * @param {Page} page
 * @param {string} path
 */
async function walkTo(page, path) {
  await reloadToNotes(page)
  await openFilesTab(page)
  const parts = path.split('/')
  for (const folder of parts.slice(0, -1)) {
    const row = getRow(page, folder)
    if ((await row.count()) === 0) return row
    await row.locator(byTestId('row-tap')).click()
    await waitFor(`the rows of the folder ${folder}`, async () => (await getRow(page, folder).count()) === 0)
  }
  return getRow(page, parts.at(-1) ?? path)
}

/**
 * @param {Page} page
 * @param {string} path
 * @param {(row: Locator) => Promise<boolean>} isWanted
 * @param {string} what
 */
async function waitForRow(page, path, isWanted, what) {
  await waitFor(what, async () => isWanted(await walkTo(page, path)))
}

/** @param {Locator} row */
async function readMarker(row) {
  const marker = row.locator(`${byTestId('row-tap')} > span:nth-child(2)`)
  return (await marker.count()) === 0 ? 'none' : (await marker.innerText()).trim()
}

/**
 * @param {Page} page
 * @param {string} path
 */
async function openFile(page, path) {
  const row = await walkTo(page, path)
  if ((await row.count()) === 0) throw new WaitError(`${path} is not listed`)
  await row.locator(byTestId('row-tap')).click()
}

/**
 * @param {Page} page
 * @param {string} path
 */
async function waitForSheet(page, path) {
  await waitFor(`the note sheet of ${path}`, () => isShown(page.locator(byTestId('editor'))))
}

/** @type {Partial<Record<string, Action>>} */
const actions = {
  async ready(page) {
    await waitFor('the application to start', () => isShown(page.locator(byTestId('open-sync'))))
  },

  async restore(page, words) {
    await openSyncScreen(page)
    await page.locator(byTestId('restore-from-words')).click()
    await page.locator(byTestId('recovery-words')).fill(words)
    await page.locator(byTestId('restore')).click()
    await waitFor('the vaults of the restored identity', async () => {
      if (await isShown(page.locator(byTestId('invalid-words')))) throw new WaitError('the recovery words were refused')
      return isShown(page.locator(byTestId('remote-vault')))
    })
    await closeSyncScreen(page)
  },

  async connect(page, vault) {
    await openSyncScreen(page)
    const row = page.locator(`${byTestId('remote-vault')}[data-vault-name="${vault}"]`)
    await waitFor(`the vault ${vault} on the Numen Sync screen`, () => isShown(row))
    await row.locator(byTestId('connect-vault')).click()
    const confirm = page.locator(byTestId('confirm-connect'))
    if (await confirm.isVisible({ timeout: 2_000 }).catch(() => false)) await confirm.click()
    const status = page.locator(byTestId('vault-status'))
    await waitFor(`the status Synced of ${vault}`, async () => (await isShown(status)) && (await status.first().innerText()).includes('Synced'))
    await closeSyncScreen(page)
  },

  'expect-listed': (page, path) => waitForRow(page, path, async (row) => (await row.count()) > 0, `${path} to be listed`),

  'expect-not-listed': (page, path) => waitForRow(page, path, async (row) => (await row.count()) === 0, `${path} to leave the list`),

  'expect-marker': (page, path, text) =>
    waitForRow(page, path, async (row) => (await row.count()) > 0 && (await readMarker(row)) === text, `${path} marked ${text}`),

  async open(page, path) {
    await openFile(page, path)
    await waitForSheet(page, path)
  },

  'expect-sheet': (page, path) => waitForSheet(page, path),

  async 'close-sheet'(page) {
    await page.locator(byTestId('leave')).click()
    await waitFor('the note sheet to close', async () => !(await isShown(page.locator(byTestId('editor')))))
  },

  async 'remove-download'(page, path) {
    const row = await walkTo(page, path)
    await row.locator(byTestId('drop-download')).click()
    await waitFor(`${path} marked ${NOT_DOWNLOADED}`, async () => (await readMarker(row)) === NOT_DOWNLOADED)
  },

  async 'expect-error'(page, text) {
    const alert = page.locator(`${byTestId('error')}[role="alert"]`)
    await waitFor(`the error "${text}"`, async () => (await isShown(alert)) && (await alert.first().innerText()).includes(text))
  },

  // Taps the file without waiting for its sheet: a file that cannot be downloaded opens none.
  tap: (page, path) => openFile(page, path),

  async 'edit-note'(page, path, text) {
    await reloadToNotes(page)
    const row = page.locator(`${byTestId('note-row')}[data-path="${path}"]`)
    await waitFor(`${path} in the Notes tab`, () => isShown(row))
    await row.click()
    await waitForSheet(page, path)
    const editor = page.locator(byTestId('editor'))
    await waitFor(`${path} to be editable`, async () => (await editor.getAttribute('readonly')) === null)
    await editor.fill(text)
    await page.locator(byTestId('keep')).click()
    // A save that succeeds closes the sheet; one that fails leaves it open and shows the error.
    const alert = page.locator(`${byTestId('error')}[role="alert"]`)
    await waitFor(`${path} to be kept`, async () => {
      if (await isShown(alert)) throw new WaitError(`${path} was not kept: ${(await alert.first().innerText()).trim()}`)
      return !(await isShown(editor))
    })
  },
}

const args = process.argv.slice(2)
const name = args.shift()
const action = name === undefined ? undefined : actions[name]
if (action === undefined) {
  process.stderr.write(`device-check-page: no action ${name ?? '(none)'}; actions: ${Object.keys(actions).join(', ')}\n`)
  process.exit(2)
}
/** @type {OpenedPage | undefined} */
let opened
try {
  opened = await openPage()
  await action(opened.page, ...args)
} catch (error) {
  process.stderr.write(`device-check-page ${name}: ${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
// A page reached over CDP is left open: the WebView belongs to the application, and the open socket would keep this
// process running.
await opened?.close?.()
process.exit(process.exitCode ?? 0)
