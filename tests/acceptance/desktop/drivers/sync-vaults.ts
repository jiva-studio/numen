/** The person at the card "Synced vaults" of the settings of the plugin "Numen Sync" and at the command "Sync this vault": syncs vaults and reads their state. */
import fs from 'node:fs'
import path from 'node:path'
import { expect, type Locator } from 'playwright/test'
import type { JsonObject } from '../../../e2e/desktop/tests/support/json.js'
import { callRPC, listVaults } from '../../../e2e/desktop/tests/support/vault.js'
import type { ApplicationDriver } from './application.js'
import type { Scenario } from './scenario.js'
import type { SettingsDriver } from './settings.js'

const PLUGIN_NAME = 'Numen Sync'
const SYNC_TAB = 'Sync'
const SECTION = 'Synced vaults'
const SYNC = 'Sync this vault'
const STOP_SYNCING = 'Stop syncing'
const KEEP_CLOUD_COPY = 'Keep the cloud copy'
const NOT_SYNCING = 'Not syncing'
const FROM_CLOUD = 'Get a vault from the cloud'
const CLOUD_VAULT = 'Vault in the cloud'
const DEVICE_VAULT = 'Vault on this device'
const GET = 'Get vault'
const START_SYNCING = 'Click to start syncing'
const NO_IDENTITY = 'No identity on this device'
/** The plugin reads the vaults when the card opens and asks the server every second: a vault is synced within this time. */
const SYNC_LIMIT_MS = 20_000

export class SyncVaultsDriver {
  constructor(
    private readonly scenario: Scenario,
    private readonly settings: SettingsDriver,
    private readonly application: ApplicationDriver,
  ) {}

  private async show(): Promise<Locator> {
    const panel = await this.settings.showPluginSection(PLUGIN_NAME, SYNC_TAB)
    await expect(panel.getByText(SECTION, { exact: true }).first()).toBeVisible()
    return panel
  }

  private async showSyncTab(): Promise<Locator> {
    const panel = await this.settings.showPluginSection(PLUGIN_NAME, SYNC_TAB)
    // A device with no identity draws no card "Synced vaults".
    const noIdentity = panel.getByRole('heading', { name: NO_IDENTITY, exact: true })
    await expect(panel.getByText(SECTION, { exact: true }).or(noIdentity).first()).toBeVisible()
    return panel
  }

  private getRow(panel: Locator, vault: string): Locator {
    return panel.getByRole('listitem').filter({ hasText: vault })
  }

  /** Runs the command "Sync this vault" on the top folder of the vault that is open. */
  /** Chooses "Stop syncing" in the menu of the row of the vault and answers the question with "Keep the cloud copy". */
  async stopSyncingVault(vault: string): Promise<void> {
    const row = this.getRow(await this.show(), vault)
    await row.getByRole('button', { name: `Actions for ${vault}` }).click()
    await this.scenario.page.getByRole('menuitem', { name: STOP_SYNCING, exact: true }).click()
    await this.scenario.page.getByRole('alertdialog').getByRole('button', { name: KEEP_CLOUD_COPY, exact: true }).click()
  }

  async connectNew(_vault: string): Promise<void> {
    await this.application.runCommand(SYNC)
  }

  private async openCloud(): Promise<Locator> {
    await this.application.runCommand(FROM_CLOUD + '...')
    return this.scenario.page.getByRole('dialog', { name: FROM_CLOUD, exact: true })
  }

  private async getVaultChoice(dialog: Locator, field: string, vault: string): Promise<Locator> {
    await dialog.getByRole('button', { name: field, exact: true }).click({ timeout: SYNC_LIMIT_MS })
    return this.scenario.page
      .getByRole('listbox', { name: field, exact: true })
      .getByRole('option', { name: vault, exact: true })
  }

  private async waitForCloudVault(synced: string): Promise<void> {
    // The dialog reads the catalog once when it opens.
    await expect
      .poll(
        async () => {
          const response = await this.scenario.page.request.post('/md.numen.tools.sync/ListRemoteVaults', {
            data: {},
            timeout: SYNC_LIMIT_MS,
          })
          return response.ok() ? ((await response.json()) as JsonObject) : { failure: await response.text() }
        },
        { message: `the cloud catalog lists the vault "${synced}" for this computer`, timeout: SYNC_LIMIT_MS },
      )
      .toMatchObject({
        vaults: expect.arrayContaining([expect.objectContaining({ name: synced, isConnected: false })]),
      })
  }

  /** Opens the dialog "Get a vault from the cloud" and expects the vault of the identity in it, then closes it. */
  async expectCanConnectTo(vault: string, synced: string): Promise<void> {
    await this.waitForCloudVault(synced)
    const dialog = await this.openCloud()
    await (await this.getVaultChoice(dialog, CLOUD_VAULT, synced)).click({ timeout: SYNC_LIMIT_MS })
    await (await this.getVaultChoice(dialog, DEVICE_VAULT, vault)).click()
    await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
  }

  async connectExisting(vault: string, synced: string): Promise<void> {
    await this.waitForCloudVault(synced)
    const dialog = await this.openCloud()
    await (await this.getVaultChoice(dialog, CLOUD_VAULT, synced)).click({ timeout: SYNC_LIMIT_MS })
    await (await this.getVaultChoice(dialog, DEVICE_VAULT, vault)).click()
    await dialog.getByRole('button', { name: GET, exact: true }).click()
  }

  /** Answers the question of the dialog: "Connect" gets the vault, "Cancel" goes back. */
  async answerConfirmation(answer: string): Promise<void> {
    const dialog = this.scenario.page.getByRole('dialog', { name: FROM_CLOUD, exact: true })
    const name = answer === 'Connect' ? GET : answer
    const button = dialog.getByRole('button', { name, exact: true })
    await button.click({ timeout: SYNC_LIMIT_MS })
    if (answer === 'Cancel') {
      await expect(dialog.getByRole('button', { name: CLOUD_VAULT, exact: true })).toBeVisible()
      await button.click()
    }
  }

  async expectAskedToConfirm(text: string): Promise<void> {
    await expect(this.scenario.page.getByRole('dialog').getByText(text, { exact: true })).toBeVisible({ timeout: SYNC_LIMIT_MS })
  }

  /** A vault connected without confirmation is listed and its dialog closes. */
  async expectNotAsked(vault: string): Promise<void> {
    await this.expectConnected(vault)
    await expect(this.scenario.page.getByRole('dialog')).toHaveCount(0)
  }

  /** Expects no synced row of the vault. */
  async expectNotConnected(vault: string): Promise<void> {
    const panel = await this.showSyncTab()
    const notSyncing = this.scenario.page.getByRole('img', { name: NOT_SYNCING, exact: true })
    await expect(this.getRow(panel, vault).filter({ hasNot: notSyncing })).toHaveCount(0, { timeout: SYNC_LIMIT_MS })
  }

  /** Expects the card to list the vault as synced. */
  async expectConnected(vault: string): Promise<void> {
    const panel = await this.show()
    await expect(this.getRow(panel, vault)).toBeVisible({ timeout: SYNC_LIMIT_MS })
  }

  /** Presses the button of an action in the row of a vault, as "Remove the files" of a paused vault. */
  async choose(action: string): Promise<void> {
    const panel = await this.show()
    await panel.getByRole('button', { name: action, exact: true }).click()
    if (action === 'Remove the files') {
      await this.scenario.page
        .getByRole('alertdialog')
        .getByRole('button', { name: action, exact: true })
        .click()
    }
  }

  /** Clicks the item "Not syncing" of the open vault in the title bar, which runs "Sync this vault". */
  private getTitleBarItem(): Locator {
    return this.scenario.page.locator('[data-title-bar]').getByRole('button', { name: NOT_SYNCING })
  }

  private getTitleBarList(): Locator {
    return this.scenario.page.getByRole('dialog', { name: SECTION, exact: true })
  }

  /** Opens the list of the vaults from the item of Numen Sync in the title bar, unless it is open. */
  private async openTitleBarList(): Promise<Locator> {
    await this.scenario.ensureWorkspace()
    const list = this.getTitleBarList()
    if (await list.isVisible()) return list
    const item = this.getTitleBarItem()
    await expect(item, `the title bar has no item "${NOT_SYNCING}"`).toBeVisible({ timeout: SYNC_LIMIT_MS })
    await item.click()
    await expect(list).toBeVisible()
    return list
  }

  private getStartRow(list: Locator, vault: string): Locator {
    return list.getByRole('button', { name: new RegExp(`${vault}.*${START_SYNCING}`) })
  }

  /** Expects the list of the title bar to show the open vault as not syncing, with "Click to start syncing". */
  async expectTitleBarStart(vault: string): Promise<void> {
    const list = await this.openTitleBarList()
    await expect(this.getStartRow(list, vault)).toBeVisible({ timeout: SYNC_LIMIT_MS })
  }

  /** Starts to sync the open vault from its row in the list of the title bar. */
  async syncFromTitleBar(vault: string): Promise<void> {
    const list = await this.openTitleBarList()
    await this.getStartRow(list, vault).click({ timeout: SYNC_LIMIT_MS })
  }

  /** Expects the list of the title bar to show the vault as one of the synced vaults. */
  async expectTitleBarSynced(vault: string): Promise<void> {
    const list = this.getTitleBarList()
    await expect(this.getStartRow(list, vault)).toHaveCount(0, { timeout: SYNC_LIMIT_MS })
    await expect(list.getByRole('listitem').filter({ hasText: vault })).toBeVisible({ timeout: SYNC_LIMIT_MS })
  }

  /** Expects the title bar to show the open vault as not syncing, or not to, within the time of one status read. */
  async expectTitleBarOffer(_vault: string, isOffered: boolean): Promise<void> {
    await this.scenario.ensureWorkspace()
    await expect(this.getTitleBarItem()).toHaveCount(isOffered ? 1 : 0, { timeout: SYNC_LIMIT_MS })
  }

  async open(): Promise<void> {
    await this.showSyncTab()
  }

  async rename(vault: string, name: string): Promise<void> {
    const { request } = this.scenario.page
    const found = (await listVaults(request)).find((one) => one.name === vault)
    if (found === undefined) throw new Error(`the list of vaults has no vault "${vault}"`)
    await callRPC(request, 'VaultsService/RenameVault', { id: found.id, name })
  }

  /** Offers a copy of a connected vault to the folder picker of the Create vault command. */
  async addCopy(vault: string, copy: string): Promise<void> {
    const world = this.scenario.getWorld()
    const from = world.getFolder(this.scenario.getVault(vault))
    world.addVault(copy)
    const folder = path.resolve(world.getFolder(copy))
    fs.cpSync(from, folder, { recursive: true })
    this.scenario.getServer().writeFolderChoice(folder)
    await this.application.runCommand('Create vault')
  }
}
