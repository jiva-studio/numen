/** Marker notes that travel between two computers, for a check that something did not arrive. */
import { expect } from 'playwright/test'
import { DEFAULT_VAULT } from './rules.js'
import type { Scenario } from './scenario.js'

const ARRIVAL_LIMIT_MS = 30_000

export class Markers {
  private count = 0

  /** Writes a new note on one computer and waits until the other has it. */
  async pass(from: Scenario, to: Scenario): Promise<void> {
    this.count += 1
    const path = `Marker ${this.count}.md`
    from.getWorld().writeText(from.getVault(DEFAULT_VAULT), path, `marker ${this.count}\n`)
    const world = to.getWorld()
    const vault = to.getVault(DEFAULT_VAULT)
    await expect.poll(() => world.getEntryKind(vault, path), { message: `"${path}" arrives`, timeout: ARRIVAL_LIMIT_MS }).toBe('file')
  }

  /** Passes a marker in each direction: the second one arrives only after the end of the pass that received the first one. */
  async exchange(from: Scenario, to: Scenario): Promise<void> {
    await this.pass(from, to)
    await this.pass(to, from)
  }
}
