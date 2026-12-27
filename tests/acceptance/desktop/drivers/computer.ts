/**
 * The computers of the person: the first is the application the scenario starts, the second is another application of
 * its own, with a home folder and a vault of its own, that reaches the same sync server.
 */
import { expect, type ViewportSize } from 'playwright/test'
import { ApplicationDriver } from './application.js'
import { DevicesDriver } from './devices.js'
import type { IdentityComputer } from './identity-seed.js'
import { IdentityDriver } from './identity.js'
import { SubscriptionDriver } from './subscription.js'
import { Markers } from './markers.js'
import { DEFAULT_VAULT } from './rules.js'
import { Scenario } from './scenario.js'
import { SettingsDriver } from './settings.js'
import { getIntervalSeconds, type ComputerName, type Holder, type Wait } from '../support/syncArguments.js'
import { SYNC_PLUGIN, type SyncDriver } from './sync.js'
import type { World } from './world.js'
import { SyncVaultsDriver } from './sync-vaults.js'

/** The vault of the second computer: a scenario names it, and the computer has no other. */
const SECOND_VAULT = 'Copy'
/** A note arrives within a few passes of the plugin on both computers. */
const ARRIVAL_LIMIT_MS = 30_000
/** The vault of the computer that only reads the synced vault, to see what the server holds. */
const CHECK_VAULT = 'Check'
/** The plugin of the sync, by the name its settings page has. */
const SYNC_PLUGIN_NAME = 'Numen Sync'
/** The setting that says how often a computer asks the sync server for changes. */
const INTERVAL_SETTING = 'Sync interval'
/** An interval so long that a computer asks for changes only when the server tells it to. */
const NO_LOOK_INTERVAL = '1 hour'

/** The folders of a computer and the name of one vault in them. */
export interface Place {
  readonly world: World
  readonly vault: string
}

/** The path of a note a scenario names by its title. */
export const getNotePath = (title: string): string => `${title}.md`

const escapePattern = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** The texts of the conflict copies of a note: the files named "Title (conflict 2026-11-23).md", with a number after the date once that name is taken. */
export const findConflictCopies = (files: readonly { path: string; text: string }[], title: string): string[] => {
  const pattern = new RegExp(`^${escapePattern(title)} \\(conflict \\d{4}-\\d{2}-\\d{2}(?: \\d+)?\\)\\.md$`)
  return files.filter((file) => pattern.test(file.path)).map((file) => file.text.trimEnd())
}

/** What the first computer keeps of the person's account and vaults. */
interface FirstComputer {
  readonly identity: IdentityDriver
  readonly subscription: SubscriptionDriver
  readonly sync: SyncDriver
  readonly vaults: SyncVaultsDriver
  readonly devices: DevicesDriver
}

interface SecondComputer {
  readonly scenario: Scenario
  readonly identity: IdentityDriver
  readonly subscription: SubscriptionDriver
  readonly vaults: SyncVaultsDriver
  readonly settings: SettingsDriver
  readonly devices: DevicesDriver
}

export class ComputerDriver {
  private second: SecondComputer | undefined
  private checker: SecondComputer | undefined
  private shownQr: string | undefined
  private secondFingerprint: string | undefined
  private isSecondRevoked = false
  private readonly markers = new Markers()

  constructor(
    private readonly first: Scenario,
    private readonly viewport: ViewportSize | null,
    private readonly owner: FirstComputer,
  ) {}

  private requireSecond(): SecondComputer {
    if (this.second === undefined) throw new Error('there is no second computer: begin with a second computer restores the identity from the recovery words')
    return this.second
  }

  getScenario(computer: ComputerName): Scenario {
    return computer === 'first' ? this.first : this.requireSecond().scenario
  }

  private getVaults(computer: ComputerName): SyncVaultsDriver {
    return computer === 'first' ? this.owner.vaults : this.requireSecond().vaults
  }

  private async ensureSecond(): Promise<SecondComputer> {
    this.second ??= await this.startComputer(SECOND_VAULT, this.getGivenComputer('second'))
    return this.second
  }

  private getGivenComputer(computer: IdentityComputer): IdentityComputer | undefined {
    return this.owner.identity.hasGivenIdentity() ? computer : undefined
  }

  /** Makes the account of the scenario on the sync server, buying the plan when one is named, and gives the person its keys on the first computer. */
  async giveIdentity(plan?: string): Promise<void> {
    const { identity, sync } = this.owner
    identity.give('first', await sync.makeAccount(plan))
  }

  private async startComputer(vault: string, identity?: IdentityComputer): Promise<SecondComputer> {
    const scenario = new Scenario(this.first.page, this.viewport)
    scenario.createVault(vault)
    this.owner.sync.setPlugin(scenario)
    const application = new ApplicationDriver(scenario)
    const settings = new SettingsDriver(scenario, application)
    const started = {
      scenario,
      identity: new IdentityDriver(scenario, settings),
      subscription: new SubscriptionDriver(scenario, settings),
      vaults: new SyncVaultsDriver(scenario, settings, application),
      devices: new DevicesDriver(scenario, settings),
      settings,
    }
    if (identity !== undefined) started.identity.give(identity, this.owner.sync.getSeed())
    await application.startApplication('editor')
    return started
  }

  private async restoreWords(computer: SecondComputer): Promise<void> {
    if (computer.identity.hasGivenIdentity()) {
      await computer.identity.expectIdentity(true)
      return
    }
    const words = this.owner.identity.getWords()
    await computer.identity.restoreFromWords(words.join(' '))
    await computer.identity.expectIdentity(true)
  }

  /**
   * Starts a second application over a vault of its own and restores the identity of the person in it from the recovery words,
   * as a person does: a restore that finds the identity on the server chooses Numen Sync, which keys given at the start do not.
   */
  async restoreIdentity(): Promise<void> {
    this.second ??= await this.startComputer(SECOND_VAULT)
    await this.restoreWords(this.second)
  }

  /** Starts a second application over a vault of its own with the identity of the person: the keys the scenario gives, or a restore from the recovery words. */
  async startSecondComputer(): Promise<void> {
    await this.restoreWords(await this.ensureSecond())
  }

  /** Reads the synced vault the way a person does: a computer that connects its own vault to it, and the note it receives. */
  async expectHeld(synced: string, title: string, text: string | undefined): Promise<void> {
    this.checker ??= await this.startChecker(synced)
    const world = this.checker.scenario.getWorld()
    const path = getNotePath(title)
    if (text !== undefined) {
      await expect.poll(() => world.readText(CHECK_VAULT, path)?.trimEnd(), { timeout: ARRIVAL_LIMIT_MS }).toBe(text)
      return
    }
    const holders = [this.first, ...(this.second === undefined || this.isSecondRevoked ? [] : [this.second.scenario])]
    for (const holder of holders) await this.markers.exchange(holder, this.checker.scenario)
    expect(world.getEntryKind(CHECK_VAULT, path)).toBeUndefined()
  }

  private async startChecker(synced: string): Promise<SecondComputer> {
    const started = await this.startComputer(CHECK_VAULT, this.getGivenComputer('third'))
    await this.restoreWords(started)
    await started.vaults.connectExisting(CHECK_VAULT, synced)
    return started
  }

  private requireQr(): string {
    if (this.shownQr === undefined) throw new Error('no QR code was shown: begin with a step that shows one')
    return this.shownQr
  }

  /** The device of the person that has the identity shows a QR code. */
  async showQrToLink(): Promise<void> {
    this.shownQr = await this.owner.devices.showQrToLink()
  }

  /** The second computer reads the QR code that the first one shows. */
  async scan(): Promise<void> {
    await (await this.ensureSecond()).devices.scanToJoin(this.requireQr())
  }

  async approve(): Promise<void> {
    await this.owner.devices.approve()
  }

  async decline(): Promise<void> {
    await this.owner.devices.decline()
  }

  async expectAsksToJoin(): Promise<void> {
    await this.requireSecond().devices.expectAskedToJoin(this.owner.identity.getAccountFingerprint(), false)
  }

  /**
   * The second computer holds the identity of the person: it joins where it asks to, and the server holds the chain
   * with its device, which the approving computer publishes. The join chooses Numen Sync on the second computer.
   */
  async expectSecondHasAccount(): Promise<void> {
    const second = this.requireSecond()
    await second.devices.expectAccount(this.owner.identity.getAccountFingerprint())
    this.secondFingerprint = await second.devices.readThisFingerprint()
    await this.owner.sync.expectSessionOfDevice(this.secondFingerprint)
  }

  /** The computer opens "Choose a plan" on its page "Identity and licenses", which signs Numen Account in at the account server. */
  async openPlans(computer: ComputerName): Promise<void> {
    if (computer === 'first') await this.owner.subscription.openPlanChoice()
    else await this.requireSecond().subscription.openPlanChoice()
  }

  async expectSecondHasNoIdentity(): Promise<void> {
    const second = this.requireSecond()
    await second.devices.closeDialog()
    await second.identity.expectIdentity(false)
  }

  async deleteSecondIdentity(): Promise<void> {
    const second = this.requireSecond()
    await second.devices.closeDialog()
    if (this.isSecondRevoked) {
      await second.scenario.startWorld('editor')
      await second.devices.deleteRevoked()
      await second.identity.expectIdentity(false)
      this.isSecondRevoked = false
    } else {
      await second.identity.delete()
    }
    this.secondFingerprint = undefined
  }

  async expectSecondCannotJoin(): Promise<void> {
    await this.requireSecond().devices.expectNoJoin()
  }

  async createSecondIdentity(): Promise<void> {
    await (await this.ensureSecond()).identity.create()
  }

  async expectActiveDevices(count: number): Promise<void> {
    await this.owner.devices.expectActiveDevices(count)
  }

  /** The second computer joins the identity of the person by the QR code of the person; a revoked identity of it is deleted first. */
  async linkSecond(): Promise<void> {
    await this.ensureSecond()
    if (this.isSecondRevoked) await this.deleteSecondIdentity()
    await this.showQrToLink()
    await this.scan()
    await this.approve()
    await this.expectSecondHasAccount()
    await this.owner.devices.finishLink()
  }

  async revokeSecond(): Promise<void> {
    if (this.secondFingerprint === undefined) throw new Error('the second computer has no device in the identity: begin with a step that links it')
    await this.owner.devices.revoke(this.secondFingerprint)
    this.isSecondRevoked = true
  }

  async expectCannotRevokeThisDevice(): Promise<void> {
    await this.owner.devices.expectNoRevokeOnThisDevice()
  }

  async expectNoSessionOfSecond(): Promise<void> {
    if (this.secondFingerprint === undefined) throw new Error('the second computer has no device in the identity: begin with a step that links it')
    await this.owner.sync.expectNoSessionOfDevice(this.secondFingerprint)
  }

  async expectSignedIn(): Promise<void> {
    const fingerprint = await this.owner.devices.readThisFingerprint()
    await this.owner.sync.expectSessionOfDevice(fingerprint)
  }

  private resolveVault(computer: ComputerName, vault: string | undefined): string {
    const scenario = this.getScenario(computer)
    return scenario.getVault(vault ?? SECOND_VAULT)
  }

  /** The folders of a computer and the name of the vault a step names, or the only vault of the second computer. */
  getPlace(computer: ComputerName, vault: string | undefined): Place {
    const named = vault ?? (computer === 'first' ? DEFAULT_VAULT : undefined)
    return { world: this.getScenario(computer).getWorld(), vault: this.resolveVault(computer, named) }
  }

  writeNote(computer: ComputerName, title: string, text: string, vault: string): void {
    this.getScenario(computer).getWorld().writeNote(this.resolveVault(computer, vault), getNotePath(title), text)
  }

  private async expectNoteBy(holder: Holder, title: string, text: string, timeout: number): Promise<void> {
    const world = this.getScenario(holder.computer).getWorld()
    const name = this.resolveVault(holder.computer, holder.vault)
    await expect.poll(() => world.readText(name, getNotePath(title))?.trimEnd(), { timeout }).toBe(text)
  }

  /** Makes the second computer ask for changes only when the server tells it to. */
  async disableSecondPolling(): Promise<void> {
    const seconds = getIntervalSeconds(NO_LOOK_INTERVAL)
    const second = this.requireSecond()
    await second.settings.set(INTERVAL_SETTING, String(seconds), SYNC_PLUGIN_NAME)
    await expect.poll(() => second.scenario.getServer().readPluginSetting(SYNC_PLUGIN, 'syncIntervalSeconds')).toBe(seconds)
    // The pass of the way back starts the wait of the new interval, so the last marker arrives only because the server tells the computer.
    await this.markers.exchange(this.first, second.scenario)
    await this.markers.pass(this.first, second.scenario)
  }

  /** Takes the second computer offline for a moment: the server ends its open connections and waits until none is open. */
  async dropConnection(): Promise<void> {
    await this.owner.sync.dropStreams()
  }

  /** Expects the note within the seconds the scenario names, with the settings the plugin has now. */
  async expectNoteWithin(holder: Holder, note: { title: string; text: string }, wait: Wait): Promise<void> {
    const timeout = wait.seconds === undefined ? ARRIVAL_LIMIT_MS : wait.seconds * 1000
    await this.expectNoteBy({ ...holder, vault: holder.vault ?? wait.vault }, note.title, note.text, timeout)
  }

  async expectPushedNote(title: string, text: string, seconds: number): Promise<void> {
    const { world, vault } = this.getPlace('first', undefined)
    const [committedAt, receivedAt] = await Promise.all([
      this.owner.sync.waitForCommitTime(world.getFolder(vault), getNotePath(title)),
      this.expectNoteBy({ computer: 'second', vault: undefined }, title, text, ARRIVAL_LIMIT_MS).then(() => Date.now()),
    ])
    const latency = receivedAt - committedAt
    expect(latency, 'the recipient read the note after the stand committed it').toBeGreaterThanOrEqual(0)
    expect(latency, 'time from the stand commit to the second computer reading the note').toBeLessThanOrEqual(seconds * 1000)
  }

  async expectConflictCopy(holder: Holder, title: string, text: string, vault: string | undefined): Promise<void> {
    const world = this.getScenario(holder.computer).getWorld()
    const name = this.resolveVault(holder.computer, holder.vault ?? vault)
    await expect
      .poll(() => findConflictCopies(world.listNoteFiles(name), title), { timeout: ARRIVAL_LIMIT_MS })
      .toContain(text)
  }

  /** A conflict makes its copy in the pass that brings the other version, so the check looks after such a pass has ended. */
  async expectNoConflictCopy(holder: Holder, title: string, vault: string | undefined): Promise<void> {
    const world = this.getScenario(holder.computer).getWorld()
    const name = this.resolveVault(holder.computer, holder.vault ?? vault)
    await this.markers.exchange(this.getScenario(holder.computer === 'first' ? 'second' : 'first'), this.getScenario(holder.computer))
    expect(findConflictCopies(world.listNoteFiles(name), title)).toEqual([])
  }

  /** Makes the other computer reach the sync server only after this one sent its changes. */
  async connectToServer(computer: ComputerName): Promise<void> {
    const { world, vault } = this.getPlace(computer, undefined)
    await this.owner.sync.holdOther(this.getScenario(computer === 'first' ? 'second' : 'first'), world.getFolder(vault))
  }

  async expectNoFile(computer: ComputerName, filePath: string, vault: string): Promise<void> {
    await this.owner.sync.waitForInterruption()
    const world = this.getScenario(computer).getWorld()
    const name = this.resolveVault(computer, vault)
    await expect.poll(() => world.getEntryKind(name, filePath), { timeout: ARRIVAL_LIMIT_MS }).toBeUndefined()
  }

  async connectNew(computer: ComputerName, vault: string): Promise<void> {
    await this.getVaults(computer).connectNew(vault)
  }

  async connectExisting(computer: ComputerName, vault: string, synced: string): Promise<void> {
    await this.getVaults(computer).connectExisting(vault, synced)
  }

  async expectCanConnect(computer: ComputerName, synced: string): Promise<void> {
    const vault = this.getScenario(computer).getWorld().getVaults().at(0)
    if (vault === undefined) throw new Error('the computer has no vault')
    await this.getVaults(computer).expectCanConnectTo(vault, synced)
  }

  async expectConnected(computer: ComputerName, vault: string): Promise<void> {
    await this.getVaults(computer).expectConnected(vault)
  }

  async expectPlan(computer: ComputerName, name: string, gigabytes: number): Promise<void> {
    const subscription = computer === 'first' ? this.owner.subscription : this.requireSecond().subscription
    // The person looks at the page on that computer anew: a card that is ready does not read the subscription again.
    await subscription.openPage()
    await subscription.expectPlan(name, gigabytes)
  }

  async expectActive(computer: ComputerName): Promise<void> {
    const subscription = computer === 'first' ? this.owner.subscription : this.requireSecond().subscription
    await subscription.expectActive()
  }

  async removeNote(computer: ComputerName, title: string, vault: string): Promise<void> {
    const { world, vault: name } = this.getPlace(computer, vault)
    const filePath = getNotePath(title)
    await this.owner.sync.recordRemoval(world.getFolder(name), filePath)
    world.removeFile(name, filePath)
  }

  async expectNoNote(holder: Holder, title: string, vault: string | undefined): Promise<void> {
    const world = this.getScenario(holder.computer).getWorld()
    const name = this.resolveVault(holder.computer, holder.vault ?? vault)
    await expect.poll(() => world.getEntryKind(name, getNotePath(title)), { timeout: ARRIVAL_LIMIT_MS }).toBeUndefined()
  }

  /** Makes the computer unable to reach the sync server, or able again. */
  async setOnline(computer: ComputerName, isOnline: boolean): Promise<void> {
    await this.owner.sync.setReachable(this.getScenario(computer), isOnline)
  }

  async answerConfirmation(computer: ComputerName, answer: 'Connect' | 'Cancel'): Promise<void> {
    await this.getVaults(computer).answerConfirmation(answer)
  }

  async expectAskedToConfirm(computer: ComputerName, text: string): Promise<void> {
    await this.getVaults(computer).expectAskedToConfirm(text)
  }

  async expectNotAsked(computer: ComputerName): Promise<void> {
    await this.getVaults(computer).expectNotAsked(this.getPlace(computer, undefined).vault)
  }

  async stopSyncingVault(computer: ComputerName, vault: string): Promise<void> {
    await this.getVaults(computer).stopSyncingVault(vault)
  }

  async chooseSyncAction(computer: ComputerName, action: string): Promise<void> {
    await this.getVaults(computer).choose(action)
  }

  async expectNotConnected(computer: ComputerName, vault: string): Promise<void> {
    await this.getVaults(computer).expectNotConnected(vault)
  }

  /** Returns the logs of the applications of the second computer and of the checker, each under its name. */
  readLogs(): string {
    const logs = [
      ['second computer', this.second],
      ['checker', this.checker],
    ] as const
    return logs
      .map(([name, computer]) => [name, computer?.scenario.readServerLog()] as const)
      .filter(([, log]) => log !== undefined)
      .map(([name, log]) => `=== ${name}\n${log}`)
      .join('\n')
  }

  /** Ends the second computer: its window, its application and its folders. */
  async remove(): Promise<void> {
    const second = this.second
    const checker = this.checker
    this.second = undefined
    this.checker = undefined
    if (second !== undefined) await second.scenario.removeWorld()
    if (checker !== undefined) await checker.scenario.removeWorld()
  }
}
