/**
 * The vaults of the phone: opening one, making a new one and making one of a synced vault. The page runs over the real
 * vault calls; the core behind `fetch` is a stand-in that keeps the list of vaults.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { IonButton } from '@ionic/vue'
import { createBearerTransport } from '@numen/core-client'
import { createVaultApi } from '@/entities/vault'
import { VaultList } from '@/features/vault-switch'
import { createMobileClients } from '@/shared/api/clients'
import { VAULTS_FOLDER, createVaultsCore, stubVaultsFetch, type VaultsCore } from '@/shared/testing/vaultsCore'
import VaultsPage from './VaultsPage.vue'

const FIRST = { id: 'vault-1', name: 'numen', path: '/data/vault' }
const GARDEN = { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` }

async function openVaults(core: VaultsCore) {
  vi.stubGlobal('fetch', stubVaultsFetch(core))
  const clients = createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken'))
  const page = mount(VaultsPage, {
    props: { vaults: createVaultApi(clients, '/data'), openId: core.getOpenId() },
  })
  await flushPromises()
  return page
}

const isBackOff = (page: Awaited<ReturnType<typeof openVaults>>) =>
  page.findAllComponents(IonButton).find((button) => button.attributes('data-testid') === 'close-vaults')?.props('disabled')

const getNames = (page: Awaited<ReturnType<typeof openVaults>>, testId: string) =>
  page.findAll(`[data-testid="${testId}"]`).map((row) => row.attributes('data-vault-name'))

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('VaultsPage', () => {
  it('lists the vaults of the phone with the open one marked, and the synced vaults not on the phone', async () => {
    const page = await openVaults(
      createVaultsCore(
        [FIRST, GARDEN],
        [
          { remoteId: 'remote-Books', name: 'Books', vaultId: '' },
          { remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id },
        ],
      ),
    )

    expect(getNames(page, 'phone-vault')).toStrictEqual(['numen', 'Garden'])
    expect(page.get('[data-vault-name="numen"]').attributes('aria-current')).toBe('true')
    expect(page.get('[data-testid="new-vault"]').text()).toBe('New vault')
    expect(getNames(page, 'synced-vault')).toStrictEqual(['Books'])
    page.unmount()
  })

  it('opens the vault tapped', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const page = await openVaults(core)

    await page.get('[data-testid="phone-vault"][data-vault-name="Garden"]').trigger('click')
    await flushPromises()

    expect(core.getOpenId()).toBe(GARDEN.id)
    expect(page.emitted('opened')).toStrictEqual([[{ id: GARDEN.id, name: 'Garden' }]])
    page.unmount()
  })

  it('makes an empty vault in a new folder of the phone and opens it', async () => {
    const core = createVaultsCore([FIRST, { id: 'vault-2', name: 'Vault', path: `${VAULTS_FOLDER}/Vault` }])
    const page = await openVaults(core)

    await page.get('[data-testid="new-vault"]').trigger('click')
    await flushPromises()

    expect(core.calls.find((call) => call.method === 'AddVault')?.body).toStrictEqual({
      path: `${VAULTS_FOLDER}/Vault 2`,
      name: 'Vault',
    })
    expect(core.getOpenId()).toBe('vault-3')
    expect(page.emitted('opened')).toHaveLength(1)
    page.unmount()
  })

  it('makes a vault of a synced vault, connects it and opens it', async () => {
    const core = createVaultsCore([FIRST], [{ remoteId: 'remote-Books', name: 'Books', vaultId: '' }])
    const page = await openVaults(core)

    await page.get('[data-testid="synced-vault"][data-vault-name="Books"]').trigger('click')
    await flushPromises()

    expect(core.calls.find((call) => call.method === 'OpenRemoteVault')?.body).toStrictEqual({
      remoteId: 'remote-Books',
      path: `${VAULTS_FOLDER}/Books`,
    })
    expect(page.emitted('opened')).toStrictEqual([[{ id: 'vault-2', name: 'Books' }]])
    page.unmount()
  })

  it('keeps the open vault and shows why when the core does not open the vault', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const page = await openVaults(core)

    page.findComponent(VaultList).vm.$emit('open', 'vault-gone')
    await flushPromises()

    expect(core.getOpenId()).toBe(FIRST.id)
    expect(page.get('[role="alert"]').text()).not.toBe('')
    expect(page.emitted('opened')).toBeUndefined()
    page.unmount()
  })

  it('cannot be closed while a vault opens', async () => {
    const page = await openVaults(createVaultsCore([FIRST, GARDEN]))

    page.findComponent(VaultList).vm.$emit('open', 'vault-gone')
    await page.vm.$nextTick()
    expect(isBackOff(page)).toBe(true)
    expect(page.emitted('busy')).toStrictEqual([[true]])

    await flushPromises()
    expect(isBackOff(page)).toBe(false)
    expect(page.emitted('busy')).toStrictEqual([[true], [false]])
    page.unmount()
  })
})
