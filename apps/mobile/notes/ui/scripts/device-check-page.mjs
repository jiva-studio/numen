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
const AVATAR = 'button[aria-label$=", switch vault"]'

/** @param {string} id */
const byTestId = (id) => `[data-testid="${id}"]`

class WaitError extends Error {}

/** @returns {Promise<OpenedPage>} */
async function openPage() {
  try {
    const browser = await chromium.connectOverCDP(CDP_URL)
    const page = browser
      .contexts()
      .flatMap((context) => context.pages())
      .find((one) => one.url().startsWith(PAGE_ORIGIN))
    if (page === undefined)
      throw new WaitError(`no page of ${PAGE_ORIGIN} in the WebView at ${CDP_URL}`)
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

/**
 * @param {Page} page
 * @param {string} name
 */
const getScreen = (page, name) =>
  page.locator(`section.screen-switch__screen[aria-label="${name}"]`)

/**
 * @param {Page} page
 * @param {string} name
 */
async function isCurrent(page, name) {
  const screen = getScreen(page, name)
  return (await screen.count()) > 0 && (await screen.first().getAttribute('inert')) === null
}

// The Back button stays in the floating bar, sunk and inert, while no page is open.
/**
 * Leaves an open page and goes to the view named by the capsule.
 * @param {Page} page
 * @param {string} name
 */
async function openView(page, name) {
  if (await isCurrent(page, 'Page')) {
    await page.locator(byTestId('back')).click()
    await waitFor('the views', () => isCurrent(page, 'Views'))
  }
  await page.locator(`button[aria-label="${name}"]`).click()
  await waitFor(`the ${name} view`, () => isCurrent(page, name))
}

const SETTINGS = byTestId('settings-screen')

/**
 * Opens the settings from the vault sheet, then the page of the section.
 * @param {Page} page
 * @param {string} section
 */
async function openSettings(page, section) {
  await openView(page, 'Notes')
  await page.locator(AVATAR).click()
  await page.locator(`[role="dialog"] ${byTestId('open-settings')}`).click()
  await waitFor('the settings', () => isShown(page.locator(SETTINGS)))
  await page.locator(byTestId(`settings-${section}`)).click()
}

// Closed settings stay drawn, inert, while their screen slides away.
/** @param {Page} page */
async function closeSettings(page) {
  const back = page.locator(`${SETTINGS} button[aria-label="Back"]`).last()
  while (await isCurrent(page, 'Page')) {
    await back.click()
    await page.waitForTimeout(400)
  }
}

/**
 * @param {Page} page
 * @param {string} path
 */
const getRow = (page, path) =>
  page.locator(`${byTestId('note-list')} ${byTestId('file-row')}[data-path="${path}"]`)

// Starts the page again and waits for the Notes view to list the vault.
/** @param {Page} page */
async function reloadToNotes(page) {
  await page.reload()
  await waitFor('the application to start', () => isShown(page.locator(AVATAR)))
  await openView(page, 'Notes')
  await waitFor(
    'the files of the vault',
    async () =>
      (await page.locator(`${byTestId('note-list')}, ${byTestId('notes-empty')}`).count()) > 0,
  )
}

/**
 * @param {Page} page
 * @param {string} path
 * @param {(row: Locator) => Promise<boolean>} isWanted
 * @param {string} what
 */
async function waitForRow(page, path, isWanted, what) {
  await waitFor(what, async () => {
    await reloadToNotes(page)
    return isWanted(getRow(page, path))
  })
}

/** @param {Locator} row */
async function readMarker(row) {
  return (await row.locator(`[aria-label="${NOT_DOWNLOADED}"]`).count()) === 0
    ? 'none'
    : NOT_DOWNLOADED
}

/**
 * @param {Page} page
 * @param {string} path
 */
async function openFile(page, path) {
  await reloadToNotes(page)
  const row = getRow(page, path)
  if ((await row.count()) === 0) throw new WaitError(`${path} is not listed`)
  await row.click()
}

/**
 * @param {Page} page
 * @param {string} path
 */
async function waitForShown(page, path) {
  await waitFor(`${path} to be shown`, () =>
    isShown(page.locator(`${byTestId('note-page')}[data-path="${path}"]`)),
  )
}

/** @type {Partial<Record<string, Action>>} */
const actions = {
  async ready(page) {
    await waitFor('the application to start', () => isShown(page.locator(AVATAR)))
  },

  async restore(page, words) {
    await openSettings(page, 'account')
    await page.locator(byTestId('restore-from-words')).click()
    await page.locator(`${byTestId('restore-words')} textarea`).fill(words)
    await page.getByRole('button', { name: 'Restore', exact: true }).click()
    await waitFor('the restored identity', async () => {
      if (await isShown(page.locator(byTestId('invalid-words'))))
        throw new WaitError('the recovery words were refused')
      return !(await isShown(page.locator(byTestId('restore-words'))))
    })
    await closeSettings(page)
  },

  async connect(page, vault) {
    await openSettings(page, 'sync')
    const row = page.locator(`${byTestId('remote-vault')}[data-vault-name="${vault}"]`)
    await waitFor(`the vault ${vault} in the settings of Numen Sync`, () => isShown(row))
    await row.click()
    await page.getByRole('button', { name: 'Turn on sync', exact: true }).click()
    const status = page.locator(`${byTestId('phone-vault')}[data-vault-name="${vault}"]`)
    await waitFor(
      `the status Synced of ${vault}`,
      async () => (await isShown(status)) && (await status.first().innerText()).includes('Synced'),
    )
    await closeSettings(page)
    await page.locator(AVATAR).click()
    await page.locator('[role="dialog"] button', { hasText: vault }).first().click()
    await waitFor(`the vault ${vault} open`, async () =>
      ((await page.locator(AVATAR).getAttribute('aria-label')) ?? '').startsWith(vault),
    )
  },

  'expect-listed': (page, path) =>
    waitForRow(page, path, async (row) => (await row.count()) > 0, `${path} to be listed`),

  'expect-not-listed': (page, path) =>
    waitForRow(page, path, async (row) => (await row.count()) === 0, `${path} to leave the list`),

  'expect-marker': (page, path, text) =>
    waitForRow(
      page,
      path,
      async (row) => (await row.count()) > 0 && (await readMarker(row)) === text,
      `${path} marked ${text}`,
    ),

  async open(page, path) {
    await openFile(page, path)
    // A file that is not a note opens in another app, which the page does not see; device-check.sh reads its start
    // from the log of the phone.
    if (path.endsWith('.md')) await waitForShown(page, path)
  },

  'expect-shown': (page, path) => waitForShown(page, path),

  async 'remove-download'(page, path) {
    await reloadToNotes(page)
    await page.locator(`${byTestId('drop-download')}[data-path="${path}"]`).click()
    await waitFor(
      `${path} marked ${NOT_DOWNLOADED}`,
      async () => (await readMarker(getRow(page, path))) === NOT_DOWNLOADED,
    )
  },

  // Taps the file and waits for the error, which the phone puts away after six seconds.
  async 'expect-open-error'(page, path, text) {
    await openFile(page, path)
    const alert = page.locator(`${byTestId('error')}[role="alert"]`)
    await waitFor(
      `the error "${text}"`,
      async () => (await isShown(alert)) && (await alert.first().innerText()).includes(text),
    )
  },

  async 'edit-note'(page, path, text) {
    await waitForRow(
      page,
      path,
      async (row) => (await row.count()) > 0,
      `${path} in the Notes view`,
    )
    await getRow(page, path).click()
    await waitForShown(page, path)
    await page.locator(byTestId('edit')).click()
    const editor = page.locator(`${byTestId('note-page')} [contenteditable="true"]`)
    await waitFor(`${path} to be editable`, () => isShown(editor))
    await editor.fill(text)
    await page.locator(byTestId('edit')).click()
    // A save that succeeds leaves the editing; one that fails stays in it and shows the error.
    const alert = page.locator(`${byTestId('error')}[role="alert"]`)
    await waitFor(`${path} to be kept`, async () => {
      if (await isShown(alert))
        throw new WaitError(`${path} was not kept: ${(await alert.first().innerText()).trim()}`)
      return !(await isShown(editor))
    })
    await page.locator(byTestId('back')).click()
  },
}

const args = process.argv.slice(2)
const name = args.shift()
const action = name === undefined ? undefined : actions[name]
if (action === undefined) {
  process.stderr.write(
    `device-check-page: no action ${name ?? '(none)'}; actions: ${Object.keys(actions).join(', ')}\n`,
  )
  process.exit(2)
}
/** @type {OpenedPage | undefined} */
let opened
try {
  opened = await openPage()
  await action(opened.page, ...args)
} catch (error) {
  process.stderr.write(
    `device-check-page ${name}: ${error instanceof Error ? error.message : String(error)}\n`,
  )
  process.exitCode = 1
}
// A page reached over CDP is left open: the WebView belongs to the application, and the open socket would keep this
// process running.
await opened?.close?.()
process.exit(process.exitCode ?? 0)
