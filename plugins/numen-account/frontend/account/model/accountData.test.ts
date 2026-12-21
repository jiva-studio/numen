import { effectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ReportedError } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import type { SaveFile } from '../api/saveFile'
import { useAccountData } from './accountData'

type AccountStateResponse = Awaited<ReturnType<AccountClient['getAccountState']>>

const createClient = (
  state: AccountStateResponse = { hasIdentity: true, account: 'a1', isDeleted: false },
): AccountClient => ({
  getAccountState: vi.fn(() => Promise.resolve(state)),
  deleteCloudData: vi.fn(() => Promise.resolve()),
  exportAccountData: vi.fn(() => Promise.resolve('{"ok":true}')),
  getOrCreateIdentity: vi.fn(() => Promise.resolve(true)),
  isBackedUp: vi.fn(() => Promise.resolve(true)),
})

const createSaveFile = () => vi.fn<SaveFile>(() => Promise.resolve(undefined))

afterEach(() => vi.useRealTimers())

describe('useAccountData', () => {
  it('starts idle with no problem and schedules refreshes after load', async () => {
    vi.useFakeTimers()
    const client = createClient({ hasIdentity: true, account: 'a1', isDeleted: false })
    const saveFile = createSaveFile()
    const scope = effectScope()
    const model = scope.run(() => useAccountData({ client, saveFile, refreshMs: 1000 }))!

    expect(model.state.isDeleted.value).toBe(false)
    expect(model.state.isBusy.value).toBe(false)
    expect(model.state.isExporting.value).toBe(false)
    expect(model.state.problem.value).toBe('')

    expect(await model.actions.load()).toBe(true)
    expect(await model.actions.load()).toBe(true)
    vi.mocked(client.getAccountState).mockClear()

    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getAccountState).toHaveBeenCalledTimes(1)

    scope.stop()
    vi.mocked(client.getAccountState).mockClear()
    await vi.advanceTimersByTimeAsync(5000)
    expect(client.getAccountState).not.toHaveBeenCalled()
  })

  it('returns false when load fails and does not schedule after scope disposal during in-flight load', async () => {
    vi.useFakeTimers()
    const client = createClient()
    vi.mocked(client.getAccountState).mockRejectedValueOnce(new Error('offline'))
    const scope = effectScope()
    const model = scope.run(() =>
      useAccountData({ client, saveFile: createSaveFile(), refreshMs: 500 }),
    )!

    expect(await model.actions.load()).toBe(false)
    scope.stop()

    let finish!: (value: AccountStateResponse) => void
    const scope2 = effectScope()
    vi.mocked(client.getAccountState).mockImplementationOnce(
      () => new Promise((resolve) => (finish = resolve)),
    )
    const model2 = scope2.run(() =>
      useAccountData({ client, saveFile: createSaveFile(), refreshMs: 500 }),
    )!
    const loading = model2.actions.load()
    scope2.stop()
    finish({ hasIdentity: true, account: 'a1', isDeleted: true })
    await loading

    vi.mocked(client.getAccountState).mockClear()
    await vi.advanceTimersByTimeAsync(2000)
    expect(client.getAccountState).not.toHaveBeenCalled()
  })

  it('tracks isBusy during remove and returns true on success, false with problem on failure', async () => {
    const client = createClient()
    const scope = effectScope()
    const model = scope.run(() =>
      useAccountData({ client, saveFile: createSaveFile(), refreshMs: 10_000 }),
    )!

    let finish!: () => void
    vi.mocked(client.deleteCloudData).mockImplementationOnce(
      () => new Promise<void>((resolve) => (finish = resolve)),
    )
    const removing = model.actions.remove()
    expect(model.state.isBusy.value).toBe(true)
    finish()
    expect(await removing).toBe(true)
    expect(model.state.isBusy.value).toBe(false)
    expect(model.state.isDeleted.value).toBe(true)

    vi.mocked(client.deleteCloudData).mockRejectedValueOnce(new ReportedError('refused'))
    expect(await model.actions.remove()).toBe(false)
    expect(model.state.isBusy.value).toBe(false)
    expect(model.state.problem.value).toBe('refused')
    scope.stop()
  })

  it('tracks isExporting and isBusy during exportData and clears them on error', async () => {
    const client = createClient()
    const saveFile = createSaveFile()
    const scope = effectScope()
    const model = scope.run(() => useAccountData({ client, saveFile, refreshMs: 10_000 }))!

    let finish!: (data: string) => void
    vi.mocked(client.exportAccountData).mockImplementationOnce(
      () => new Promise<string>((resolve) => (finish = resolve)),
    )
    const exporting = model.actions.exportData()
    expect(model.state.isBusy.value).toBe(true)
    expect(model.state.isExporting.value).toBe(true)
    finish('{"exported":1}')
    expect(await exporting).toBe(true)
    expect(model.state.isBusy.value).toBe(false)
    expect(model.state.isExporting.value).toBe(false)
    expect(saveFile).toHaveBeenCalledWith('Numen Sync identity data.json', '{"exported":1}')

    vi.mocked(client.exportAccountData).mockRejectedValueOnce(new ReportedError('export failed'))
    expect(await model.actions.exportData()).toBe(false)
    expect(model.state.isBusy.value).toBe(false)
    expect(model.state.isExporting.value).toBe(false)
    expect(model.state.problem.value).toBe('export failed')
    scope.stop()
  })
})
