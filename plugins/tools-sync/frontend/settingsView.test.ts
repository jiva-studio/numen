import { describe, expect, it, vi } from 'vitest'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate } from './index'

describe('the settings views of the sync plugin', () => {
  it('registers the vaults, shares and subscription views the manifest declares', () => {
    vi.stubGlobal('fetch', () =>
      Promise.resolve(
        Response.json({
          hasIdentity: false,
          isSyncChosen: false,
          isReachable: true,
          items: [],
          subscriptionChanges: 0,
          catalogChanges: 0,
        }),
      ),
    )
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })

    activate(context, createMockHostServices())

    const views = context.getRegisteredSettingsViews()
    expect(views.map((one) => one.id)).toStrictEqual(['vaults', 'shares', 'subscription'])
    expect(views.at(0)).toMatchObject({ component: { name: 'VaultsView' } })
    expect(views.at(1)).toMatchObject({ component: { name: 'SharesPage' } })
    context.dispose()
    vi.unstubAllGlobals()
  })
})
