import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { RemoteVault, Vault, VaultsClient } from '../api/vaults'
import VaultsView from './VaultsView.vue'
import { ReportedError } from '@numen/plugin-sdk'
import { NO_TRANSFER } from '../../testing/vaultFixture'

const NOW = new Date('2026-11-23T12:00:00Z')

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'Test',
  name: 'Test',
  path: '/vaults/Test',
  state: 'notConnected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

interface Setup {
  readonly vaults?: Vault[]
  readonly remote?: RemoteVault[]
  readonly hasIdentity?: boolean
  readonly differCount?: number
}

const createClient = (setup: Setup = {}) => ({
  listVaults: vi.fn<VaultsClient['listVaults']>(() =>
    Promise.resolve({ vaults: setup.vaults ?? [createVault()] }),
  ),
  listRemoteVaults: vi.fn<VaultsClient['listRemoteVaults']>(() =>
    Promise.resolve({
      vaults: setup.remote ?? [
        { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 3_670_016 },
      ],
    }),
  ),
  getConnectPreview: vi.fn<VaultsClient['getConnectPreview']>(() =>
    Promise.resolve({ differCount: setup.differCount ?? 0 }),
  ),
  resolveDeletions: vi.fn<VaultsClient['resolveDeletions']>(() => Promise.resolve()),
  connectVault: vi.fn<VaultsClient['connectVault']>(() => Promise.resolve()),
  stopSyncingVault: vi.fn<VaultsClient['stopSyncingVault']>(() => Promise.resolve()),
  deleteCloudVault: vi.fn<VaultsClient['deleteCloudVault']>(() => Promise.resolve()),
  getStatus: vi.fn<VaultsClient['getStatus']>(() =>
    Promise.resolve({
      hasIdentity: setup.hasIdentity ?? true,
      isSyncChosen: setup.hasIdentity ?? true,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    }),
  ),
})

const render = async (setup: Setup = {}) => {
  const client = createClient(setup)
  const wrapper = mount(VaultsView, { props: { client, now: () => NOW } })
  await flushPromises()
  return { wrapper, client }
}

const findButton = (wrapper: VueWrapper, text: string) =>
  wrapper.findAll('button').find((one) => one.text() === text)

describe('VaultsView', () => {
  beforeEach(async () => {
    const empty = await render({ vaults: [], remote: [] })
    empty.wrapper.unmount()
  })

  it('reads the vaults again while it stays open and stops when it closes', async () => {
    vi.useFakeTimers()
    try {
      const { wrapper, client } = await render({ hasIdentity: false })
      expect(wrapper.text()).toBe('')
      client.getStatus.mockResolvedValue({
        hasIdentity: true,
        isSyncChosen: true,
        isReachable: true,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      })

      await vi.advanceTimersByTimeAsync(15_000)
      await flushPromises()

      expect(wrapper.text()).toContain('Synced vaults')
      wrapper.unmount()
      const calls = client.getStatus.mock.calls.length
      await vi.advanceTimersByTimeAsync(60_000)
      expect(client.getStatus.mock.calls.length).toBe(calls)
    } finally {
      vi.useRealTimers()
    }
  })

  it('says what to do when no vault is synced and lists no vault of the device', async () => {
    const { wrapper } = await render({ vaults: [createVault({ name: 'Plain' })], remote: [] })

    expect(wrapper.text()).toContain('No vault is synced yet')
    expect(wrapper.text()).toContain(
      'Right-click the top folder of a vault in the file tree and choose Sync this vault.',
    )
    expect(wrapper.text()).not.toContain('Plain')
    expect(wrapper.findAll('button')).toHaveLength(0)
  })

  it('lists the synced vaults with their status', async () => {
    const { wrapper } = await render({
      vaults: [
        createVault({ id: 'a', name: 'Plain' }),
        createVault({ id: 'b', name: 'Synced', state: 'connected' }),
      ],
      remote: [],
    })

    expect(wrapper.text()).toContain('Synced')
    expect(wrapper.text()).not.toContain('Plain')
    expect(wrapper.text()).not.toContain('Not connected')
  })

  it('lists a vault of the cloud that is not synced here with its size, after the synced ones', async () => {
    const { wrapper } = await render({
      vaults: [createVault({ id: 'b', name: 'Synced', state: 'connected', remoteId: 'bb22' })],
      remote: [
        { remoteId: 'bb22', name: 'Synced', isConnected: true, sizeBytes: 1_048_576 },
        { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 3_670_016 },
      ],
    })

    const rows = wrapper.findAll('li').map((one) => one.text())
    expect(rows).toHaveLength(2)
    expect(rows[0]).toContain('Synced')
    expect(rows[0]).toContain('1 MB in the cloud')
    expect(rows[1]).toContain('Work')
    expect(wrapper.findAll('li')[1]?.find('[role="img"]').attributes('aria-label')).toBe(
      'Not syncing',
    )
    expect(rows[1]).toContain('3.5 MB in the cloud')
  })

  it('puts the last sync and the facts on one line under the name, one unit per piece', async () => {
    const { wrapper } = await render({
      vaults: [
        createVault({
          id: 'b',
          name: 'Synced',
          state: 'connected',
          remoteId: 'bb22',
          lastSyncedAt: '2026-11-23T11:55:00Z',
          onDemandFiles: 151,
          totalBytes: 1_048_576,
        }),
      ],
      remote: [{ remoteId: 'bb22', name: 'Synced', isConnected: true, sizeBytes: 1_048_576 }],
    })

    const label = wrapper.get('li .vault-row__label')
    expect(label.get('.vault-row__name').text()).toBe('Synced')
    const getPieces = (selector: string): string[] =>
      label
        .findAll(selector)
        .flatMap((line) => line.findAll('.vault-row__piece'))
        .map((one) => one.text())
    expect(label.findAll('.vault-row__line')).toHaveLength(1)
    expect(getPieces('[role="status"]')).toStrictEqual([
      'Last sync 5 minutes ago',
      '151 files on demand',
      '1 MB in the cloud',
    ])
  })

  it('draws the emoji a vault name starts with as its icon, before the rest of the name', async () => {
    const { wrapper } = await render({
      vaults: [createVault({ id: 'l', name: '📚 Library', state: 'connected' })],
      remote: [],
    })

    const name = wrapper.get('li .vault-row__name')
    expect(name.get('.vault-row__emoji').text()).toBe('📚')
    expect(name.get('.vault-row__emoji').attributes('aria-hidden')).toBe('true')
    expect(name.text()).toBe('📚Library')
  })

  it('shows the progress as the only line under the name of a vault that syncs now', async () => {
    const { wrapper } = await render({
      vaults: [
        createVault({
          state: 'connected',
          phase: 'syncing',
          syncedBytes: 1,
          totalBytes: 4_194_304,
        }),
      ],
      remote: [],
    })

    const lines = wrapper.findAll('li .vault-row__line')
    expect(lines).toHaveLength(1)
    expect(lines[0]?.text()).toContain('of 4 MB')
    expect(wrapper.text()).not.toContain('Syncing')
  })

  it('shows one placeholder row without text on the first load, then the rows', async () => {
    const client = createClient({
      vaults: [createVault({ name: 'Synced', state: 'connected' })],
      remote: [],
    })
    const wrapper = mount(VaultsView, { props: { client, now: () => NOW } })

    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.get('ul').attributes('aria-busy')).toBe('true')
    expect(wrapper.get('ul').text()).toBe('')

    await flushPromises()

    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.get('ul').attributes('aria-busy')).toBeUndefined()
    expect(wrapper.text()).toContain('Synced')
  })

  it('shows as many placeholder rows as the last list had, from one to five', async () => {
    const many = (count: number) =>
      Array.from({ length: count }, (_, index) =>
        createVault({ id: `v${index}`, name: `Vault ${index}`, state: 'connected' }),
      )
    const knownRowCount = ref(1)
    const first = mount(VaultsView, {
      props: {
        client: createClient({ vaults: many(3), remote: [] }),
        now: () => NOW,
        knownRowCount,
      },
    })
    await flushPromises()
    first.unmount()

    const second = mount(VaultsView, {
      props: {
        client: createClient({ vaults: many(3), remote: [] }),
        now: () => NOW,
        knownRowCount,
      },
    })
    expect(second.findAll('li')).toHaveLength(3)
    await flushPromises()
    expect(second.findAll('li')).toHaveLength(3)
    second.unmount()

    const big = mount(VaultsView, {
      props: {
        client: createClient({ vaults: many(8), remote: [] }),
        now: () => NOW,
        knownRowCount,
      },
    })
    await flushPromises()
    big.unmount()
    const third = mount(VaultsView, {
      props: {
        client: createClient({ vaults: many(8), remote: [] }),
        now: () => NOW,
        knownRowCount,
      },
    })
    expect(third.findAll('li')).toHaveLength(5)
  })

  it('shows one placeholder row to a view that shares no count with an earlier one', async () => {
    const first = await render({
      vaults: [
        createVault({ id: 'a', state: 'connected' }),
        createVault({ id: 'b', state: 'connected' }),
      ],
      remote: [],
    })
    first.wrapper.unmount()

    const second = mount(VaultsView, {
      props: { client: createClient({ vaults: [], remote: [] }), now: () => NOW },
    })

    expect(second.findAll('li')).toHaveLength(1)
  })

  it('offers the removals that wait for an answer', async () => {
    const { wrapper, client } = await render({
      vaults: [
        createVault({
          state: 'connected',
          phase: 'paused',
          pausedDeletions: { id: 'p1', count: 5, tracked: 10, direction: 'send' },
        }),
      ],
      remote: [],
    })

    expect(wrapper.text()).toContain('5 of 10 files are removed here')
    await findButton(wrapper, 'Keep the files')?.trigger('click')

    expect(client.resolveDeletions).toHaveBeenCalledWith({
      vaultId: 'Test',
      pauseId: 'p1',
      choice: 'keep',
    })
  })

  describe('Remove the files', () => {
    const renderPausedVault = () =>
      render({
        vaults: [
          createVault({
            state: 'connected',
            phase: 'paused',
            pausedDeletions: { id: 'p1', count: 5, tracked: 10, direction: 'send' },
          }),
        ],
        remote: [],
      })

    const findDialog = () => document.body.querySelector<HTMLElement>('[role="alertdialog"]')

    const answer = async (text: string) => {
      Array.from(findDialog()?.querySelectorAll('button') ?? [])
        .find((one) => one.textContent?.trim() === text)
        ?.click()
      await flushPromises()
    }

    it('removes nothing until the person confirms', async () => {
      const { wrapper, client } = await renderPausedVault()

      await findButton(wrapper, 'Remove the files')?.trigger('click')

      expect(findDialog()?.querySelector('h2')?.textContent).toBe('Remove the files of Test?')
      expect(client.resolveDeletions).not.toHaveBeenCalled()
      await answer('Remove the files')
      expect(client.resolveDeletions).toHaveBeenCalledOnce()
      expect(client.resolveDeletions).toHaveBeenCalledWith({
        vaultId: 'Test',
        pauseId: 'p1',
        choice: 'remove',
      })
      expect(findDialog()).toBeNull()
      wrapper.unmount()
    })

    it('removes nothing when the person cancels', async () => {
      const { wrapper, client } = await renderPausedVault()
      await findButton(wrapper, 'Remove the files')?.trigger('click')

      await answer('Cancel')

      expect(findDialog()).toBeNull()
      expect(client.resolveDeletions).not.toHaveBeenCalled()
      wrapper.unmount()
    })
  })

  it('offers to try again when the vaults cannot be read', async () => {
    const client = createClient()
    client.listVaults.mockRejectedValueOnce(new ReportedError('boom'))
    const wrapper = mount(VaultsView, { props: { client, now: () => NOW } })
    await flushPromises()
    expect(wrapper.text()).toContain('boom')

    await findButton(wrapper, 'Try again')?.trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('boom')
  })

  it('draws the failure as the block of an empty card: a title, the text and one button that retries', async () => {
    const client = createClient()
    client.listVaults.mockRejectedValueOnce(new ReportedError('boom'))
    const wrapper = mount(VaultsView, { props: { client, now: () => NOW } })
    await flushPromises()

    const block = wrapper.get('[role="alert"]')
    expect(block.get('h3').text()).toBe('The vaults did not load')
    expect(block.get('p').text()).toBe('boom')
    expect(block.findAll('button').map((one) => one.text())).toEqual(['Try again'])

    await block.get('button').trigger('click')
    await flushPromises()

    expect(client.listVaults).toHaveBeenCalledTimes(2)
  })

  it('shows a syncing vault with its sizes and a progress ring, and an up-to-date vault with a check and no ring', async () => {
    const { wrapper } = await render({
      vaults: [
        createVault({
          id: 'a',
          name: 'Busy',
          state: 'connected',
          phase: 'syncing',
          syncedBytes: 1_048_576,
          totalBytes: 4_194_304,
        }),
        createVault({ id: 'b', name: 'Calm', state: 'connected' }),
      ],
      remote: [],
    })

    const rows = wrapper.findAll('li')
    expect(rows[0]?.text()).toContain('1 MB of 4 MB')
    const ring = rows[0]?.find('[role="progressbar"]')
    expect(ring?.attributes('aria-valuenow')).toBe('25')
    expect(ring?.attributes('aria-label')).toBe('Sync progress')
    expect(ring?.classes()).toContain('progress-ring')
    expect(rows[0]?.find('.vault-row__progress').exists()).toBe(false)
    expect(rows[1]?.text()).toContain('Calm')
    expect(rows[1]?.find('[role="progressbar"]').exists()).toBe(false)
    expect(rows[1]?.find('.vault-row__icon svg.lucide-check').exists()).toBe(true)
  })

  it('marks the ring indeterminate while the size of a syncing vault is unknown', async () => {
    const { wrapper } = await render({
      vaults: [
        createVault({ state: 'connected', phase: 'syncing', syncedBytes: 0, totalBytes: 0 }),
      ],
      remote: [],
    })

    const ring = wrapper.get('[role="progressbar"]')
    expect(ring.attributes('data-known')).toBe('false')
    expect(ring.attributes('aria-valuenow')).toBeUndefined()
  })

  it('shows no progress ring on a vault that needs attention', async () => {
    const { wrapper } = await render({
      vaults: [createVault({ state: 'connected', phase: 'conflict', conflictCount: 2 })],
      remote: [],
    })

    expect(wrapper.get('li [role="img"]').attributes('aria-label')).toBe('Needs attention')
    expect(wrapper.text()).not.toContain('Needs attention')
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
  })

  it('draws the icon placeholder and both text lines while the vaults load', () => {
    const client = createClient()
    client.getStatus.mockReturnValue(new Promise(() => undefined))
    const wrapper = mount(VaultsView, { props: { client, now: () => NOW } })

    const row = wrapper.find('.vault-row--loading')
    expect(row.find('.vault-row__icon .skeleton').exists()).toBe(true)
    expect(row.findAll('.vault-row__label .skeleton')).toHaveLength(2)
  })
})

describe('VaultsView cloud row menu', () => {
  const openMenu = async (name: string) => {
    await wrapperButton(`Actions for ${name}`)
  }
  const wrapperButton = async (label: string) => {
    const found = [...document.body.querySelectorAll('button')].find(
      (one) => (one.getAttribute('aria-label') ?? one.textContent.trim()) === label,
    )
    found?.click()
    await flushPromises()
  }

  it('lists Sync to this device before Delete cloud copy and passes the remote id', async () => {
    const getVault = vi.fn<(remoteId: string) => void>()
    const client = createClient({ vaults: [] })
    const wrapper = mount(VaultsView, {
      attachTo: document.body,
      props: { client, now: () => NOW, getVault },
    })
    await flushPromises()

    await openMenu('Work')
    const items = [...document.body.querySelectorAll('[role="menuitem"]')].map((one) =>
      one.textContent.trim(),
    )
    expect(items).toStrictEqual(['Sync to this device', 'Delete cloud copy'])

    await wrapperButton('Sync to this device')

    expect(getVault).toHaveBeenCalledExactlyOnceWith('aa11')
    expect(client.connectVault).not.toHaveBeenCalled()
    expect(client.deleteCloudVault).not.toHaveBeenCalled()
    wrapper.unmount()
    document.body.innerHTML = ''
  })
})
