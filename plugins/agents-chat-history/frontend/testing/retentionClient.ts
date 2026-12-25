/** The retention setting of an invented device, kept in memory; each period deletes `affectedCount` chats. */
import { asFailure, asValue } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { RetentionClient } from '../api/retention'

export interface RetentionSetup {
  readonly affectedCount?: number
  readonly loadFailure?: string
  readonly countFailure?: string
  readonly saveFailure?: string
}

const createFailure = (message: string) =>
  Promise.resolve(asFailure({ code: 'unavailable', message }))

export function createRetentionClient(setup: RetentionSetup = {}): RetentionClient {
  let policy: chathistory.RetentionPolicy = { unit: 'forever', count: 0 }
  let proposed: chathistory.RetentionPolicy = policy
  return {
    getRetention: () =>
      setup.loadFailure ? createFailure(setup.loadFailure) : Promise.resolve(asValue(policy)),
    previewRetention: (next) => {
      if (setup.countFailure) return createFailure(setup.countFailure)
      proposed = next
      const affectedCount = next.unit === 'forever' ? 0 : (setup.affectedCount ?? 3)
      return Promise.resolve(asValue({ token: 'preview', affectedCount }))
    },
    confirmRetention: () => {
      if (setup.saveFailure) return createFailure(setup.saveFailure)
      policy = proposed
      return Promise.resolve(asValue(policy))
    },
    refreshRetention: () => Promise.resolve(asValue({})),
  }
}
