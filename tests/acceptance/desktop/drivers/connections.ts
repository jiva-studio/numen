/** The person at the connections: the page "Connections", and the rows of connections on the page of a plugin. */
import { expect, test, type Locator } from 'playwright/test'
import { callRPC } from '../../../e2e/desktop/tests/support/vault.js'
import { ConnectionRows } from './components/ConnectionRows.js'
import { ConnectionsPage } from './components/ConnectionsPage.js'
import { Question } from './components/Question.js'
import { Keys, MissingKeyError } from './keys.js'
import { getEnglishText } from './plugins.js'
import { escapeRegExp } from './rules.js'
import type { Scenario } from './scenario.js'
import type { ServiceDriver } from './services.js'
import type { SettingsDriver } from './settings.js'

/** The key field shows this mask in place of a saved key and is empty without one. */
const KEY_SAVED = '••••••••'
const KEY_LABEL = 'API key'
/** The column of a table of rows that names the connection; every other column is a field of the row, by its title: "model" is the field "Model". */
const CONNECTION_COLUMN = 'connection'
/** A connection the plugin of its type detects is listed once the plugin started and answered. */
const PLUGIN_START_LIMIT_MS = 35_000

export interface ConnectionEntry {
  readonly name: string
  readonly type: string
  readonly service?: string
  readonly key?: string
}

const readTable = (table: readonly (readonly string[])[]): Map<string, string>[] => {
  const [head = [], ...rows] = table
  return rows.map((row) => new Map(head.map((column, index) => [column.trim(), (row[index] ?? '').trim()])))
}

const requireCell = (row: Map<string, string>, column: string): string => {
  const cell = row.get(column)
  if (cell === undefined || cell === '') throw new Error(`the table has no "${column}" in a row: give the column "${column}"`)
  return cell
}

const readOptionalCell = (row: Map<string, string>, column: string): string | undefined => row.get(column) || undefined

const getFieldTitle = (column: string): string => column.charAt(0).toUpperCase() + column.slice(1)

export const readConnectionEntries = (table: readonly (readonly string[])[]): ConnectionEntry[] =>
  readTable(table).map((row) => ({
    name: requireCell(row, 'name'),
    type: requireCell(row, 'type'),
    service: readOptionalCell(row, 'service'),
    key: readOptionalCell(row, 'key'),
  }))

export class ConnectionsDriver {
  private readonly keys = new Keys()

  constructor(
    private readonly scenario: Scenario,
    private readonly settings: SettingsDriver,
    private readonly services: ServiceDriver,
  ) {}

  /** The window of a scenario with a world is opened after the driver is made, so the page is read at each use. */
  private get page(): ConnectionsPage {
    return new ConnectionsPage(this.scenario.page)
  }

  private get rows(): ConnectionRows {
    return new ConnectionRows(this.scenario.page)
  }

  /** A key whose variable is not set on this machine skips the scenario that needs it. */
  declareKeys(table: readonly (readonly string[])[]): void {
    try {
      this.keys.declare(table)
    } catch (error) {
      if (error instanceof MissingKeyError) test.skip(true, error.message)
      throw error
    }
  }

  /** A connection of a type with a fixed address names no service; a type that needs its key at once is given the name of a declared key. */
  async add(entry: ConnectionEntry): Promise<void> {
    const panel = await this.settings.showConnections()
    await this.page.getAddButton(panel).click()
    await this.page.chooseType(entry.type)
    await this.page.fill('Name', entry.name)
    if (entry.service !== undefined) await this.page.fill('Address', await this.services.getAddress(entry.service))
    if (entry.key !== undefined) await this.page.fillSecret(KEY_LABEL, this.keys.read(entry.key))
    await this.page.save()
    await expect(this.page.getRow(panel, entry.name)).toHaveCount(1)
  }

  /** Gives the person connections made earlier. A key is typed on the page, as the report shows the body of a call. */
  async giveAll(entries: readonly ConnectionEntry[]): Promise<void> {
    await this.scenario.ensureWorkspace()
    for (const entry of entries) {
      if (entry.key === undefined) await this.create(entry)
      else await this.add(entry)
    }
  }

  private async create({ name, type, service }: ConnectionEntry): Promise<void> {
    const { request } = this.scenario.page
    const answer = await callRPC(request, 'ProviderConnectionService/CreateProviderConnection', {
      name,
      typeId: await this.getTypeId(type),
      fields: service === undefined ? {} : { baseUrl: await this.services.getAddress(service) },
    })
    if (answer['error']) throw new Error(`the connection "${name}" was not created: ${JSON.stringify(answer)}`)
  }

  private async getTypeId(title: string): Promise<string> {
    const answer = await callRPC(this.scenario.page.request, 'ProviderConnectionService/ListProviderConnectionTypes', {})
    const types = (answer['types'] ?? []) as { readonly typeId: string; readonly pluginId: string; readonly title: string }[]
    const getTitle = (one: (typeof types)[number]) => getEnglishText(one.pluginId, one.title)
    const found = types.find((one) => getTitle(one) === title)
    if (found === undefined) throw new Error(`no plugin has connections of the type "${title}": it has ${types.map(getTitle).join(', ')}`)
    return found.typeId
  }

  async giveKey(name: string, key: string): Promise<void> {
    const panel = await this.settings.showConnections()
    await this.page.openEdit(panel, name)
    await this.page.fillSecret(KEY_LABEL, this.keys.read(key))
    await this.page.save()
  }

  /** Opens the dialog of the connection, which stays open. */
  async open(name: string): Promise<void> {
    await this.page.openEdit(await this.settings.showConnections(), name)
  }

  /** The open dialog shows the mask of a saved key, and the key itself is not in the field. */
  async expectKeySaved(): Promise<void> {
    const field = this.page.getDialog().getByLabel(KEY_LABEL, { exact: true })
    await expect(field).toHaveAttribute('placeholder', KEY_SAVED)
    await expect(field).toHaveValue('')
  }

  async delete(name: string): Promise<void> {
    const panel = await this.settings.showConnections()
    await this.page.chooseDelete(panel, name)
    await new Question(this.scenario.page).answer('Delete', new RegExp(`^Delete "${escapeRegExp(name)}"`))
    await expect(this.page.getRow(panel, name)).toHaveCount(0)
  }

  /** The list has each connection of the table, with its type. */
  async expectListed(table: readonly (readonly string[])[]): Promise<void> {
    const panel = await this.settings.showConnections()
    for (const row of readTable(table)) {
      const listed = this.page.getRow(panel, requireCell(row, 'name'))
      await expect(listed).toHaveCount(1, { timeout: PLUGIN_START_LIMIT_MS })
      await expect(listed).toContainText(requireCell(row, 'type'))
    }
  }

  async expectState(name: string, state: string): Promise<void> {
    const panel = await this.settings.showConnections()
    await expect(this.page.getRow(panel, name)).toContainText(state)
  }

  private async showSetting(setting: string, plugin: string): Promise<Locator> {
    const block = this.rows.getSetting(await this.settings.showPage(plugin), setting)
    await expect(block, `the plugin "${plugin}" has no setting "${setting}" of connections`).toHaveCount(1)
    return block
  }

  /** Makes the rows of the setting those of the table, in its order: the rows there are first are changed, the rest added or removed. */
  async setRows(setting: string, plugin: string, table: readonly (readonly string[])[]): Promise<void> {
    const block = await this.showSetting(setting, plugin)
    await this.rows.waitUntilListed(block)
    const wanted = readTable(table)
    for (const [index, cells] of wanted.entries()) {
      const row = index < (await this.rows.getRows(block).count()) ? this.rows.getRows(block).nth(index) : await this.rows.add(block)
      await this.rows.chooseConnection(row, requireCell(cells, CONNECTION_COLUMN))
      for (const [column, value] of cells) {
        if (column !== CONNECTION_COLUMN) await this.rows.chooseValue(row, getFieldTitle(column), value)
      }
    }
    while ((await this.rows.getRows(block).count()) > wanted.length) await this.rows.removeLast(block)
    await this.rows.waitUntilSaved(block)
  }

  /** The setting has the rows of the table, in its order, and no other. */
  async expectRows(setting: string, plugin: string, table: readonly (readonly string[])[]): Promise<void> {
    const block = await this.showSetting(setting, plugin)
    const wanted = readTable(table)
    await expect(this.rows.getRows(block)).toHaveCount(wanted.length)
    for (const [index, cells] of wanted.entries()) {
      const row = this.rows.getRows(block).nth(index)
      for (const [column, value] of cells) {
        await expect(this.rows.getField(row, getFieldTitle(column))).toHaveText(value)
      }
    }
  }

  /** Puts a stand-in of the program where the plugin of the program looks for it. */
  installProgram(name: string): void {
    this.scenario.installProgram(name)
  }

  silenceProgram(name: string): void {
    this.scenario.getServer().silenceProgram(name)
  }

  /** The connection is listed and is no button: a click opens no dialog. */
  async expectNotOpenable(name: string): Promise<void> {
    const panel = await this.settings.showConnections()
    const listed = this.page.getRow(panel, name)
    await expect(listed).toHaveCount(1, { timeout: PLUGIN_START_LIMIT_MS })
    await expect(listed).not.toHaveRole('button')
    await listed.click()
    await expect(this.page.getDialog()).toHaveCount(0)
  }
}
