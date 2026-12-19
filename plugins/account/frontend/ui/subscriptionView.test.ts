import { describe, expect, it, vi } from 'vitest'
import { asValue } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import type { AccountClient } from '../account'
import { createSubscriptionView } from './subscriptionView'

describe('createSubscriptionView', () => {
  it('defines a SubscriptionView component with inheritAttrs disabled', () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.account' })
    const host = createMockHostServices()
    const accountClient: AccountClient = {
      getAccountState: vi.fn(),
      deleteCloudData: vi.fn(),
      exportAccountData: vi.fn(),
      getOrCreateIdentity: vi.fn(),
      isBackedUp: vi.fn(),
    }

    const View = createSubscriptionView(
      {
        settings: context.settings,
        identity: {
          openExternal: vi.fn(() => Promise.resolve(asValue(null))),
          legal: [],
          target: 'desktop.notes',
        },
      },
      host,
      { accountClient },
    )

    expect(View.name).toBe('SubscriptionView')
    expect(View.inheritAttrs).toBe(false)
    context.dispose()
  })
})
