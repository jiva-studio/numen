/**
 * The person at the window. Every method is one thing a person does or one outcome the product
 * holds, grouped by the level a step works at: the application, a tab, a note, the file tree, the search, the plex, the web. How it is done on
 * the screen (the tabs, the keys, the labels) stays in drivers/, so a step and a scenario say what
 * happens and never how it looks.
 */
import type { Page, ViewportSize } from 'playwright/test'
import { AgentDriver } from './agent.js'
import { ApplicationDriver } from './application.js'
import { type ApplicationLog, Applications } from './applications.js'
import { CommandDriver } from './command.js'
import { ConnectionsDriver } from './connections.js'
import { DeckDriver } from './deck.js'
import { parseEnvironment } from './environment.js'
import { FileTreeDriver } from './file-tree.js'
import { DevicesDriver } from './devices.js'
import { IdentityDriver } from './identity.js'
import { InstalledApp } from './installed-app.js'
import { AccountDriver } from './account.js'
import { SubscriptionDriver } from './subscription.js'
import { ComputerDriver } from './computer.js'
import { SyncDriver } from './sync.js'
import { SyncVaultsDriver } from './sync-vaults.js'
import { SyncedFilesDriver } from './synced-files.js'
import { NoteDriver } from './notes.js'
import { PaletteDriver } from './palette.js'
import { PlexDriver } from './plex.js'
import { ReviewDriver } from './review.js'
import { PluginDriver } from './plugins.js'
import { ReaderDriver } from './reader.js'
import { type Recording, Scenario } from './scenario.js'
import { ServiceDriver } from './services.js'
import { SearchDriver } from './search.js'
import { SettingsDriver } from './settings.js'
import { ShareDriver } from './share.js'
import { SharedReaderDriver } from './shared-reader.js'
import { SharingDriver } from './sharing.js'
import { NoticeDriver } from './notices.js'
import { TabDriver } from './tabs.js'
import { TextDriver } from './text.js'
import { VaultDriver } from './vault.js'
import { WebDriver } from './web.js'
import { WindowDriver } from './window.js'

export class Person {
  readonly application: ApplicationDriver
  readonly tab: TabDriver
  readonly note: NoteDriver
  readonly fileTree: FileTreeDriver
  readonly search: SearchDriver
  readonly installedApp = new InstalledApp()
  readonly plex: PlexDriver
  readonly plugin: PluginDriver
  readonly web: WebDriver
  readonly text: TextDriver
  readonly review: ReviewDriver
  readonly vault: VaultDriver
  readonly command: CommandDriver
  readonly palette: PaletteDriver
  readonly window: WindowDriver
  readonly settings: SettingsDriver
  readonly agent: AgentDriver
  readonly services: ServiceDriver
  readonly connections: ConnectionsDriver
  readonly reader: ReaderDriver
  readonly deck: DeckDriver
  readonly identity: IdentityDriver
  readonly subscription: SubscriptionDriver
  readonly accounts: AccountDriver
  readonly sync: SyncDriver
  readonly syncVaults: SyncVaultsDriver
  readonly computers: ComputerDriver
  readonly files: SyncedFilesDriver
  readonly readers: SharedReaderDriver
  readonly sharing: SharingDriver
  readonly notices: NoticeDriver
  readonly scenario: Scenario
  private readonly applications = new Applications()

  constructor(page: Page, viewport: ViewportSize | null, recording?: Recording, isLive = false) {
    this.scenario = new Scenario(page, viewport, recording, isLive)
    this.applications.add('server', this.scenario)
    this.application = new ApplicationDriver(this.scenario)
    this.tab = new TabDriver(this.scenario)
    this.note = new NoteDriver(this.scenario)
    this.fileTree = new FileTreeDriver(this.scenario)
    this.search = new SearchDriver(this.scenario)
    this.plex = new PlexDriver(this.scenario)
    this.plugin = new PluginDriver(this.scenario)
    this.web = new WebDriver(this.scenario)
    this.window = new WindowDriver(this.scenario)
    this.text = new TextDriver(this.scenario, this.application, this.tab, this.window)
    this.review = new ReviewDriver(this.scenario)
    this.vault = new VaultDriver(this.scenario)
    this.palette = new PaletteDriver(this.scenario)
    this.command = new CommandDriver(this.scenario, {
      application: this.application,
      tab: this.tab,
      fileTree: this.fileTree,
      palette: this.palette,
    })
    this.settings = new SettingsDriver(this.scenario, this.application)
    this.agent = new AgentDriver(this.scenario)
    this.services = new ServiceDriver()
    this.connections = new ConnectionsDriver(this.scenario, this.settings, this.services)
    this.reader = new ReaderDriver(this.scenario, this.tab)
    this.deck = new DeckDriver(this.scenario, this.tab)
    this.identity = new IdentityDriver(this.scenario, this.settings)
    this.subscription = new SubscriptionDriver(this.scenario, this.settings)
    this.accounts = new AccountDriver(this.scenario, this.settings, this.identity)
    this.sync = new SyncDriver(this.scenario, this.identity)
    this.syncVaults = new SyncVaultsDriver(this.scenario, this.settings, this.application)
    this.readers = new SharedReaderDriver({ first: this.scenario, viewport, sync: this.sync, applications: this.applications })
    this.sharing = new SharingDriver(this.scenario, new ShareDriver(this.scenario, this.fileTree, this.application, this.settings), this.readers, this.identity)
    this.computers = new ComputerDriver(this.scenario, viewport, {
      identity: this.identity,
      subscription: this.subscription,
      sync: this.sync,
      vaults: this.syncVaults,
      devices: new DevicesDriver(this.scenario, this.settings),
      applications: this.applications,
    })
    this.notices = new NoticeDriver(this.computers, this.sharing, this.readers)
    this.files = new SyncedFilesDriver(this.computers, this.sync)
  }

  /** Sets the environment of the application; a release that comes out while the window is open is looked for again. */
  async setEnvironment(rows: readonly (readonly string[])[]): Promise<void> {
    const settings = parseEnvironment(rows)
    await this.scenario.setEnvironment(settings)
    if (this.scenario.isOpen && settings.some((one) => one.name === 'latest release')) await this.window.askFeedAgain()
  }

  /** Returns the logs of every application the scenario started. */
  readServerLogs(): ApplicationLog[] {
    return this.applications.readLogs()
  }

  /** Returns the calls and the goroutines of every application the scenario started, and ends their plugin processes. */
  readFailureStates(): Promise<ApplicationLog[]> {
    return this.applications.readFailureStates()
  }

  /** Leaves the vault as the scenario found it; a scenario with a world of its own removes the world and its server. */
  async removeNotes(): Promise<void> {
    this.services.stopAll()
    try {
      await this.sync.remove()
    } finally {
      try {
        await this.computers.remove()
        await this.readers.remove()
      } finally {
        try {
          await this.removeFirstComputer()
        } finally {
          await this.sync.resetStand()
        }
      }
    }
  }

  private async removeFirstComputer(): Promise<void> {
    if (this.scenario.hasWorld) return this.scenario.removeWorld()
    try {
      await this.plugin.enableDisabled()
    } finally {
      await this.scenario.removeVersions()
      this.web.removePageTexts()
      await this.review.takeBackAnswer()
      await this.scenario.removeNotes()
    }
  }
}
