import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMockHostServices } from '@numen/plugin-sdk/testing'
import { createVaultsView } from './vaultsView'

const NO_VAULT_TEXT =
  'There is no vault with a folder to sync. Add a vault, or restore the folder of one.'

const READER = { id: 'reader', name: 'Reader' }

const stubBackend = (server: { canListCloud: boolean }) => {
  const calls: string[] = []
  vi.stubGlobal('fetch', (url: string | URL | Request) => {
    const method = String(url).split('/').at(-1) ?? ''
    calls.push(method)
    switch (method) {
      case 'GetStatus':
        return Promise.resolve(
          Response.json({
            hasIdentity: true,
            isSyncChosen: true,
            isReachable: true,
            stopReason: '',
            subscriptionChanges: 0,
            catalogChanges: 0,
          }),
        )
      case 'ListVaults':
        return Promise.resolve(Response.json({ vaults: [] }))
      case 'ListRemoteVaults':
        return Promise.resolve(
          server.canListCloud
            ? Response.json({
                vaults: [
                  { remoteId: 'ph01', name: 'Phone notes', isConnected: false, sizeBytes: 0 },
                ],
              })
            : Response.json(
                { code: 'failed_precondition', message: 'error.noVaults' },
                { status: 412 },
              ),
        )
      default:
        return Promise.resolve(Response.json({}))
    }
  })
  return calls
}

const mountCard = async () => {
  const host = createMockHostServices()
  const wrapper = mount(createVaultsView(host))
  await flushPromises()
  return { host, wrapper }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the card Synced vaults on a device with no vault', () => {
  it('asks to create a vault first, with no error and no empty list', async () => {
    const calls = stubBackend({ canListCloud: false })
    const { wrapper } = await mountCard()

    expect(wrapper.text()).toContain('No vault on this device yet')
    expect(wrapper.text()).toContain('Numen Sync needs a vault on this device first.')
    expect(wrapper.text()).not.toContain(NO_VAULT_TEXT)
    expect(wrapper.text()).not.toContain('No vault is synced yet')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(calls).not.toContain('ListRemoteVaults')
    wrapper.unmount()
  })

  it('creates a vault with the button', async () => {
    stubBackend({ canListCloud: false })
    const { host, wrapper } = await mountCard()

    const button = wrapper.findAll('button').find((one) => one.text() === 'Create vault')
    await button?.trigger('click')

    expect(host.ui.commands.getRuns().map((one) => one.command)).toStrictEqual(['app:vault.create'])
    wrapper.unmount()
  })

  it('lists the cloud vaults of the account once a vault exists', async () => {
    const server = { canListCloud: false }
    stubBackend(server)
    const { host, wrapper } = await mountCard()

    server.canListCloud = true
    host.vault.vaults.setState({ vaults: [READER], current: READER })
    await flushPromises()

    expect(wrapper.text()).not.toContain('No vault on this device yet')
    expect(wrapper.text()).toContain('Phone notes')
    wrapper.unmount()
  })
})

describe('the card Synced vaults on a device with a vault', () => {
  it('shows a failure to list the cloud vaults as the message of the card, with a way to try again', async () => {
    stubBackend({ canListCloud: false })
    const host = createMockHostServices()
    host.vault.vaults.setState({ vaults: [READER], current: READER })
    const wrapper = mount(createVaultsView(host))
    await flushPromises()

    const block = wrapper.get('[role="alert"]')
    expect(block.get('h3').text()).toBe(`The cloud vaults could not be listed: ${NO_VAULT_TEXT}`)
    expect(block.findAll('button').map((one) => one.text())).toStrictEqual(['Try again'])
    expect(wrapper.text()).not.toContain('No vault is synced yet')
    wrapper.unmount()
  })
})
