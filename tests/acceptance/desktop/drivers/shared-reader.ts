/**
 * The readers of a share: each is another application of its own, with a home folder, a vault and a new identity, that
 * reaches the same sync server. A reader needs no subscription.
 */
import fs from 'node:fs'
import path from 'node:path'
import { expect, type Locator, type ViewportSize } from 'playwright/test'
import { callRPC, listVaults, openVault } from '../../../e2e/desktop/tests/support/vault.js'
import { waitForWindow } from '../../../e2e/desktop/tests/support/workspace.js'
import { ApplicationDriver } from './application.js'
import type { Applications } from './applications.js'
import { FileTreeDriver } from './file-tree.js'
import { IdentityDriver } from './identity.js'
import { PaletteDriver } from './palette.js'
import { ReceivedFilesDriver } from './received-files.js'
import { SubscriptionDriver } from './subscription.js'
import { Scenario } from './scenario.js'
import { SettingsDriver } from './settings.js'
import { getShortFingerprint, ShareDriver } from './share.js'
import type { SyncDriver } from './sync.js'
import { SyncVaultsDriver } from './sync-vaults.js'
import { WindowDriver } from './window.js'

const SYNC_PLUGIN = 'md.numen.sync'
const PLUGIN_NAME = 'Numen Sync'
const SYNC_TAB = 'Sync'
const ABOUT_TAB = 'About'
const ACCEPT = 'Accept a shared folder...'
const LINK = 'Invitation link'
const SHARED_FOLDERS = 'Shared folders'
/** The code the dialog shows while it waits for the owner: six digits in two groups. */
const CODE = /^\d{3} \d{3}$/
/** The own vault of a reader: the application needs one to start. */
const HOME_VAULT = 'Reader'
/** The folder of a reader the shared vaults are made in, outside every vault. */
const RECEIVED_FOLDER = 'shared'
/** A share arrives within a few passes of the plugin on both computers. */
const ARRIVAL_LIMIT_MS = 30_000

export type ReaderName = 'reader' | 'second reader'

export const parseReader = (text: string): ReaderName => {
  if (text === 'the reader') return 'reader'
  if (text === 'the second reader') return 'second reader'
  throw new Error(`"${text}" does not name a reader: use the reader or the second reader`)
}

/** The path of a note a scenario names by its title. */
export const getSharedNotePath = (title: string): string => `${title}.md`

interface Reader {
  readonly scenario: Scenario
  readonly identity: IdentityDriver
  readonly subscription: SubscriptionDriver
  readonly settings: SettingsDriver
  readonly vaults: SyncVaultsDriver
  readonly share: ShareDriver
  readonly application: ApplicationDriver
  lastError: string | undefined
}

interface ReaderParts {
  readonly first: Scenario
  readonly viewport: ViewportSize | null
  readonly sync: SyncDriver
  readonly applications: Applications
}

export class SharedReaderDriver {
  private readonly left = new Map<string, string>()
  private readonly readers = new Map<ReaderName, Reader>()

  constructor(private readonly parts: ReaderParts) {}

  private require(name: ReaderName): Reader {
    const reader = this.readers.get(name)
    if (reader === undefined) throw new Error(`there is no ${name}: begin with ${name === 'reader' ? 'a' : 'a second'} reader creates an identity`)
    return reader
  }

  /** Starts an application over a vault of its own and makes a new identity in it. */
  async createIdentity(name: ReaderName): Promise<void> {
    if (this.readers.has(name)) throw new Error(`the ${name} has an identity already`)
    const scenario = new Scenario(this.parts.first.page, this.parts.viewport)
    this.parts.applications.add(name, scenario)
    scenario.createVault(HOME_VAULT)
    scenario.setPluginSetting(SYNC_PLUGIN, 'receivedFolder', path.join(scenario.getWorld().root, RECEIVED_FOLDER))
    this.parts.sync.setPlugin(scenario)
    const application = new ApplicationDriver(scenario)
    const settings = new SettingsDriver(scenario, application)
    const identity = new IdentityDriver(scenario, settings)
    const subscription = new SubscriptionDriver(scenario, settings)
    await application.startApplication('editor')
    await identity.create()
    this.readers.set(name, {
      scenario,
      identity,
      subscription,
      settings,
      vaults: new SyncVaultsDriver(scenario, settings, application),
      share: new ShareDriver(scenario, new FileTreeDriver(scenario), application, settings),
      application,
      lastError: undefined,
    })
  }

  getFingerprint(name: ReaderName): string {
    return this.require(name).identity.getAccountFingerprint()
  }

  private async showShares(reader: Reader): Promise<Locator> {
    return reader.settings.showPluginSection(PLUGIN_NAME, SYNC_TAB)
  }

  private async reopenShares(reader: Reader): Promise<Locator> {
    const page = await reader.settings.showPage(PLUGIN_NAME)
    await page.getByRole('tab', { name: ABOUT_TAB, exact: true }).click()
    return this.showShares(reader)
  }

  /** Opens the settings "Sync" of the reader, with its card "Shared folders", and waits until the server knows the reader. */
  async openSyncSettings(name: ReaderName): Promise<void> {
    const reader = this.require(name)
    const panel = await this.showShares(reader)
    await expect(panel.getByText(SHARED_FOLDERS, { exact: true }).first()).toBeVisible()
    await this.parts.sync.expectAccountOfWords(reader.identity.getWords())
  }

  private async openAccept(reader: Reader): Promise<Locator> {
    await reader.application.runCommand(ACCEPT)
    const dialog = reader.scenario.page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    return dialog
  }

  /**
   * Pastes the link, compares the owner the dialog shows with the identity of the person who shared (the two people
   * compare it by voice), asks for the folder and returns the code the dialog shows while it waits for the owner.
   */
  async ask(name: ReaderName, link: string, ownerFingerprint: string): Promise<string> {
    const dialog = await this.openAccept(this.require(name))
    await dialog.getByRole('textbox', { name: LINK }).fill(link)
    await expect(dialog.getByText(getShortFingerprint(ownerFingerprint), { exact: false })).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
    await dialog.getByRole('button', { name: 'Accept', exact: true }).click()
    const code = dialog.getByText(CODE)
    await expect(code).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
    return (await code.innerText()).trim()
  }

  /** Expects the open dialog to tell that the folder arrived, and closes it. */
  async expectReceived(name: ReaderName): Promise<void> {
    const { page } = this.require(name).scenario
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByText('The folder is shared with you')).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
    await dialog.getByRole('button', { name: 'Done', exact: true }).click()
    await expect(dialog).toHaveCount(0)
  }

  /** Pastes a link and presses Accept; the dialog shows why when the link does not work. */
  async tryAccept(name: ReaderName, link: string): Promise<void> {
    const reader = this.require(name)
    const dialog = await this.openAccept(reader)
    await dialog.getByRole('textbox', { name: LINK }).fill(link)
    const accept = dialog.getByRole('button', { name: 'Accept', exact: true })
    const alert = dialog.getByRole('alert')
    await expect(accept.or(alert)).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
    if (await accept.isVisible()) await accept.click()
    const done = dialog.getByRole('button', { name: 'Done', exact: true })
    await expect(done.or(alert)).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
    reader.lastError = await (await alert.isVisible() ? alert : dialog.getByRole('status').last()).innerText()
  }

  private async findVaultFolder(reader: Reader, vault: string): Promise<string | undefined> {
    return (await listVaults(reader.scenario.page.request)).find((one) => one.name === vault)?.path
  }

  /** Expects the window of the reader to show the shared vault with the note in its file tree, and the tab of the note to show the text. */
  async expectNote(name: ReaderName, vault: string, title: string, text: string): Promise<void> {
    const reader = this.require(name)
    const deadline = Date.now() + ARRIVAL_LIMIT_MS
    await expect
      .poll(() => this.findVaultFolder(reader, vault), { message: `the ${name} has the vault "${vault}"`, timeout: ARRIVAL_LIMIT_MS })
      .toBeDefined()
    await this.showVault(name, vault)
    const received = new ReceivedFilesDriver(reader.scenario, vault)
    await received.expectNote(getSharedNotePath(title), text, Math.max(1, deadline - Date.now()))
  }

  async expectNoFile(name: ReaderName, vault: string, filePath: string): Promise<void> {
    const reader = this.require(name)
    await expect
      .poll(
        async () => {
          const folder = await this.findVaultFolder(reader, vault)
          return folder === undefined ? undefined : readNote(folder, filePath)
        },
        { timeout: ARRIVAL_LIMIT_MS },
      )
      .toBeUndefined()
  }

  /**
   * Opens the own vault of the reader, because the application does not remove the vault its window shows, leaves the
   * shared folder from the row menu of the page "Shared folders" and remembers where its folder was. The page reads the
   * shares when it is shown, so it is shown again from another tab: a share accepted while it was open appears.
   */
  async leaveShare(name: ReaderName, vault: string): Promise<void> {
    const reader = this.require(name)
    const folder = await this.findVaultFolder(reader, vault)
    if (folder !== undefined) this.left.set(`${name}/${vault}`, folder)
    await this.showVault(name, HOME_VAULT)
    const panel = await this.reopenShares(reader)
    const actions = panel.getByRole('button', { name: `Actions for ${vault}`, exact: true })
    await actions.click()
    await reader.scenario.page.getByRole('menuitem', { name: 'Leave', exact: true }).click()
    await reader.scenario.page.getByRole('alertdialog').getByRole('button', { name: 'Leave', exact: true }).click()
    await expect(actions).toHaveCount(0, { timeout: ARRIVAL_LIMIT_MS })
  }

  expectFolderKept(name: ReaderName, vault: string, filePath: string, text: string): void {
    const folder = this.left.get(`${name}/${vault}`)
    expect(folder, `the ${name} left no shared vault "${vault}"`).toBeDefined()
    expect(readNote(folder as string, filePath)).toBe(text)
  }

  async expectNoVault(name: ReaderName, vault: string): Promise<void> {
    const vaultNames = (await listVaults(this.require(name).scenario.page.request)).map((one) => one.name)
    expect(vaultNames).not.toContain(vault)
  }

  private async showVault(name: ReaderName, vault: string): Promise<Reader> {
    const reader = this.require(name)
    const { page } = reader.scenario
    const found = (await listVaults(page.request)).find((one) => one.name === vault)
    if (found === undefined) throw new Error(`the ${name} has no vault "${vault}"`)
    const current = await callRPC(page.request, 'WindowService/GetCurrentVault', { windowId: 'editor' })
    if (current['vaultId'] !== found.id) {
      await Promise.all([
        page.waitForEvent('framenavigated', (frame) => frame === page.mainFrame()),
        openVault(page.request, found.id),
      ])
    }
    await waitForWindow(page)
    await expect(page.locator('[data-title]')).toContainText(vault)
    reader.lastError = undefined
    return reader
  }

  async createNote(name: ReaderName, vault: string, title: string): Promise<void> {
    const reader = await this.showVault(name, vault)
    await reader.application.runCommand('Create note')
    await new PaletteDriver(reader.scenario).answer([['Name', title]])
  }

  /** Tries to share the shared vault with another reader; the dialog or the page tells why it cannot. */
  async shareVault(name: ReaderName, vault: string): Promise<void> {
    const reader = await this.showVault(name, vault)
    const started = await reader.share.start('')
    reader.lastError = 'refusal' in started ? started.refusal : undefined
    await reader.share.close()
  }

  async connectVault(name: ReaderName, vault: string): Promise<void> {
    const reader = await this.showVault(name, vault)
    await reader.vaults.connectNew(vault)
  }

  async expectNoSubscription(name: ReaderName, vault: string): Promise<void> {
    const reader = await this.showVault(name, vault)
    await reader.subscription.expectSubscription(
      'Your notes, files and settings on every device, with the Numen agent. Change the plan any time.',
    )
  }

  /** Expects the words the reader sees. A message for a vault shows on the page of Numen Sync, and the vault must still be listed. */
  async expectTold(name: ReaderName, text: string, vault?: string): Promise<void> {
    const reader = this.require(name)
    const { scenario } = reader
    if (vault !== undefined) {
      const page = await reader.settings.showPage(PLUGIN_NAME)
      const notice = page.getByRole('status').or(page.getByRole('alert')).filter({ hasText: text })
      await expect(notice.first()).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
      expect(await this.findVaultFolder(reader, vault)).toBeDefined()
      return
    }
    if (reader.lastError !== undefined) {
      expect(reader.lastError).toContain(text)
      return
    }
    const dialog = scenario.page.getByRole('dialog')
    if (await dialog.isVisible()) {
      await expect(dialog.getByText(text, { exact: true })).toBeVisible({ timeout: ARRIVAL_LIMIT_MS })
      return
    }
    await new WindowDriver(scenario).expectMessage(text)
  }

  async remove(): Promise<void> {
    const readers = [...this.readers.values()]
    this.readers.clear()
    for (const reader of readers) await reader.scenario.removeWorld()
  }
}

const readNote = (folder: string, filePath: string): string | undefined => {
  const target = path.join(folder, filePath)
  return fs.existsSync(target) ? fs.readFileSync(target, 'utf8').trimEnd() : undefined
}
