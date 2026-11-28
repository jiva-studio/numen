/** The person at the card "Synced vaults" of the settings of the plugin "Numen Sync" and at the command "Sync this vault": syncs vaults and reads their state. */
import fs from 'node:fs'
import path from 'node:path'
import { expect, type Locator } from 'playwright/test'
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

  /** Opens the dialog "Get a vault from the cloud" and expects the vault of the identity in it, then closes it. */
  async expectCanConnectTo(vault: string, synced: string): Promise<void> {
    const dialog = await this.openCloud()
    await (await this.getVaultChoice(dialog, CLOUD_VAULT, synced)).click({ timeout: SYNC_LIMIT_MS })
    await (await this.getVaultChoice(dialog, DEVICE_VAULT, vault)).click()
    await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
  }

  async connectExisting(vault: string, synced: string): Promise<void> {
    this.scenario.page.on('response', async (response) => {
      if (!response.url().endsWith('/md.numen.tools.sync/PreviewConnect')) return
      try {
        const body = await response.json() as Record<string, unknown>
        const keys = ['differCount', 'sameCount', 'localOnlyCount', 'remoteOnlyCount', 'localCount', 'remoteCount', 'localEmpty', 'remoteEmpty']
        console.log('[preview-debug] result for', vault, synced, response.status(), Object.fromEntries(keys.map((key) => [key, Number(body[key] ?? 0)])))
      } catch {
        console.log('[preview-debug] response could not be read', response.status())
      }
    })
    const dialog = await this.openCloud()
    await (await this.getVaultChoice(dialog, CLOUD_VAULT, synced)).click({ timeout: SYNC_LIMIT_MS })
    await (await this.getVaultChoice(dialog, DEVICE_VAULT, vault)).click()
    console.log('[preview-debug] submit from', vault, synced)
    await dialog.getByRole('button', { name: GET, exact: true }).click()
  }

  /** Answers the question of the dialog: "Connect" gets the vault, "Cancel" goes back. */
  async answerConfirmation(answer: string): Promise<void> {
    const name = answer === 'Connect' ? GET : answer
    await this.scenario.page.getByRole('dialog').getByRole('button', { name, exact: true }).click({ timeout: SYNC_LIMIT_MS })
  }

  async expectAskedToConfirm(text: string): Promise<void> {
    await expect(this.scenario.page.getByRole('dialog').getByText(text, { exact: true })).toBeVisible({ timeout: SYNC_LIMIT_MS })
  }

  /** A vault connected without confirmation is listed and its dialog closes. */
  async expectNotAsked(vault: string): Promise<void> {
    await this.expectConnected(vault)
    await expect(this.scenario.page.getByRole('dialog')).toHaveCount(0)
  }

  async expectNotConnected(vault: string): Promise<void> {
    const panel = await this.show()
    await expect(this.getRow(panel, vault).filter({ hasNotText: NOT_SYNCING })).toHaveCount(0, { timeout: SYNC_LIMIT_MS })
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
  }

  async open(): Promise<void> {
    await this.show()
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
