/**
 * Where the Numen Sync screen of the phone stands: reading the identity, offering to make one, making it, or the phone
 * with it and the status of its vault. A test sets the answers of the identity calls, the Sync plugin answers through
 * `fetch`, and the native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import { createIdentityApi } from '@/entities/identity'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import {
  RECOVERY_WORDS,
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswer,
  type IdentityAnswers,
} from '@/shared/testing/identityWire'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, SYNC_SERVICE, createStatusChange, createWireVault } from '@/shared/testing/syncWire'
import { createSettingsPhone } from '@/testing/settings/phone'
import { useSyncPage } from './useSyncPage'

const numenCore = vi.hoisted(() => ({
  checkScreenLock: vi.fn(async (): Promise<void> => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

const scopes: ReturnType<typeof effectScope>[] = []

const NOT_BACKED_UP = { identity: createWireIdentity({ isBackedUp: false }) }

const rejectRead = (): never => {
  throw createLostConnection('the core stopped')
}

function openSync(options: { answers?: IdentityAnswers; vaultList?: Promise<void> } = {}) {
  const rpc = createScriptedIdentityRpc({
    getIdentity: () => ({}),
    generateRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }),
    createIdentity: () => NOT_BACKED_UP,
    confirmRecoveryWords: () => ({}),
    ...options.answers,
  })
  const plugin = createPluginFetch({ ListRemoteVaults: { vaults: [] }, ConnectVault: {} })
  const fetchPlugin: typeof fetch = async (input, init) => {
    const url = input instanceof Request ? input.url : String(input)
    if (options.vaultList !== undefined && url.includes('ListRemoteVaults')) await options.vaultList
    return plugin.fetch(input, init)
  }
  const scope = effectScope()
  scopes.push(scope)
  const page = scope.run(() =>
    useSyncPage({
      identity: createIdentityApi(rpc),
      sync: createSyncApi(
        createPluginCaller('http://127.0.0.1:41234', 't0ken', fetchPlugin),
        SYNC_SERVICE,
        () => PHONE_VAULT_ID,
      ),
      words: createRecoveryWordsApi(),
    }),
  )
  if (page === undefined) throw new Error('the scope ran nothing')
  return { plugin, page }
}

beforeEach(() => {
  numenCore.checkScreenLock.mockReset().mockResolvedValue(undefined)
})

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('useSyncPage opening', () => {
  it('reads the identity first and says no problem meanwhile', async () => {
    const { page } = openSync()

    expect(page.stage.value).toBe('loading')
    expect(page.problem.value).toBe('')
    await flushPromises()
    expect(page.stage.value).toBe('noIdentity')
    expect(page.problem.value).toBe('')
  })

  it('offers to make an identity and says why when the identity cannot be read', async () => {
    const { page } = openSync({ answers: { getIdentity: rejectRead } })
    await flushPromises()

    expect(page.stage.value).toBe('noIdentity')
    expect(page.problem.value).toBe('Numen is not responding; retrying')
    expect(page.phoneIdentity.value).toBeUndefined()
  })

  it('follows no status of Numen Sync while the phone has no identity', async () => {
    const { plugin } = openSync()
    await flushPromises()

    expect(plugin.getRequests('WatchStatus')).toHaveLength(0)
  })
})

describe('useSyncPage with an identity the settings know', () => {
  async function openSettingsWithIdentity(setup: Parameters<typeof createSettingsPhone>[0] = {}) {
    const phone = createSettingsPhone(setup)
    await flushPromises()
    const openPage = () => {
      const scope = effectScope()
      scopes.push(scope)
      const page = scope.run(() => useSyncPage(phone.apis, phone.apis.state))
      if (page === undefined) throw new Error('the scope ran nothing')
      return page
    }
    return { ...phone, openPage }
  }

  it('shows the identity before the core answered', async () => {
    const { openPage } = await openSettingsWithIdentity()

    const page = openPage()

    expect(page.stage.value).toBe('identity')
    expect(page.phoneIdentity.value?.accountFingerprint).toBe(
      '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1',
    )
  })

  it('keeps the identity when it cannot be read again, with the reason', async () => {
    const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({ identity: createWireIdentity() }))
    const { openPage } = await openSettingsWithIdentity({ identity: { getIdentity } })
    getIdentity.mockImplementation(rejectRead)

    const page = openPage()
    await flushPromises()

    expect(page.stage.value).toBe('identity')
    expect(page.phoneIdentity.value).toBeDefined()
    expect(page.problem.value).toBe('Numen is not responding; retrying')
  })

  it('leaves the restore the person began while the identity was read', async () => {
    const { openPage } = await openSettingsWithIdentity({ isBackedUp: false })
    const page = openPage()

    page.steps.startRestore()
    await flushPromises()

    expect(page.stage.value).toBe('replace')
  })
})

describe('useSyncPage creating an identity', () => {
  it('keeps the words shown when the identity is not created', async () => {
    const { page } = openSync({
      answers: { createIdentity: () => ({ error: WIRE_ERROR_CODE.KEY_STORE_FAILED }) },
    })
    await flushPromises()
    await page.steps.startCreate()

    await page.steps.finishCreate()

    expect(page.stage.value).toBe('create')
    expect(page.create.words.value).toStrictEqual(RECOVERY_WORDS)
  })

  it('shows the identity without backup and asks for three of its words once it is created', async () => {
    const { page } = openSync()
    await flushPromises()
    await page.steps.startCreate()

    await page.steps.finishCreate()

    expect(page.stage.value).toBe('identity')
    expect(page.phoneIdentity.value?.isBackedUp).toBe(false)
    expect(page.recoveryWords.step.value).toBe('check')
  })

  it('asks for three of the words before the server lists the vaults of a new identity', async () => {
    const { page } = openSync({ vaultList: new Promise<void>(() => undefined) })
    await flushPromises()
    await page.steps.startCreate()

    await page.steps.finishCreate()

    expect(page.recoveryWords.step.value).toBe('check')
    expect(page.recoveryWords.shown.value).toStrictEqual(RECOVERY_WORDS)
  })

  it('keeps the check of a new identity done when the vaults of Numen Sync are listed after it', async () => {
    let listVaults = (): void => undefined
    const vaultList = new Promise<void>((resolve) => {
      listVaults = resolve
    })
    const { page } = openSync({ vaultList })
    await flushPromises()
    await page.steps.startCreate()
    const finishing = page.steps.finishCreate()
    await flushPromises()
    for (const position of page.recoveryWords.check.positions.value) {
      page.recoveryWords.check.setEntered(position, RECOVERY_WORDS[position - 1] ?? '')
    }
    await page.steps.confirmWords()

    listVaults()
    await finishing

    expect(page.phoneIdentity.value?.isBackedUp).toBe(true)
    expect(page.recoveryWords.step.value).toBe('hidden')
    expect(page.recoveryWords.shown.value).toStrictEqual([])
  })

  it('shows the identity as backed up once the three words are right, though it cannot read the identity again', async () => {
    const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({}))
    const { page } = openSync({ answers: { getIdentity } })
    await flushPromises()
    await page.steps.startCreate()
    await page.steps.finishCreate()
    for (const position of page.recoveryWords.check.positions.value) {
      page.recoveryWords.check.setEntered(position, RECOVERY_WORDS[position - 1] ?? '')
    }
    getIdentity.mockImplementation(rejectRead)

    await page.steps.confirmWords()

    expect(page.phoneIdentity.value?.isBackedUp).toBe(true)
  })
})

describe('useSyncPage replacing an identity without backup', () => {
  it('asks before it restores over the identity, and keeps the identity on Cancel', async () => {
    const { page } = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    await flushPromises()

    page.steps.startRestore()
    expect(page.stage.value).toBe('replace')

    await page.steps.cancelRestore()
    expect(page.stage.value).toBe('identity')
  })

  it('offers the words of the restore once the person chose to replace the identity', async () => {
    const { page } = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    await flushPromises()

    page.steps.startRestore()
    page.steps.confirmReplace()

    expect(page.stage.value).toBe('restore')
  })

  it('asks before a restore when the identity of the phone could not be read', async () => {
    const { page } = openSync({ answers: { getIdentity: rejectRead } })
    await flushPromises()

    page.steps.startRestore()

    expect(page.stage.value).toBe('replace')
  })
})

describe('useSyncPage with the vault of the phone', () => {
  async function openWithStatus(vaults: readonly ReturnType<typeof createWireVault>[]) {
    const opened = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    ;(await waitForStream(opened.plugin)).send(createStatusChange({ vaults }))
    await flushPromises()
    return opened
  }

  it('offers no connection, shows no status and connects nothing before the status arrives', async () => {
    const { page, plugin } = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    await flushPromises()

    expect(page.connection.isConnectable.value).toBe(false)
    expect(page.connection.label.value).toBe('')
    await page.connection.connect.connectNew()
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)
  })

  it('offers to connect a vault that is not connected, with no status', async () => {
    const { page } = await openWithStatus([createWireVault()])

    expect(page.connection.isConnectable.value).toBe(true)
    expect(page.connection.label.value).toBe('')
  })

  it('shows the status of a connected vault and offers no connection', async () => {
    const { page } = await openWithStatus([createWireVault({ state: 'connected', remoteId: 'remote-Test' })])

    expect(page.connection.isConnectable.value).toBe(false)
    expect(page.connection.label.value).toBe('Synced')
  })

  it('shows "Updating Sync key" while the key is replaced, and "Synced" after it', async () => {
    const { page, plugin } = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    const stream = await waitForStream(plugin)
    const vault = createWireVault({ state: 'connected', remoteId: 'remote-Test' })

    stream.send(createStatusChange({ phase: 'updatingKey', vaults: [{ ...vault, phase: 'updatingKey' }] }))
    await flushPromises()
    expect(page.connection.label.value).toBe('Updating Sync key')

    stream.send(createStatusChange({ vaults: [vault] }))
    await flushPromises()
    expect(page.connection.label.value).toBe('Synced')
  })

  it('offers nothing and connects nothing while Numen Sync lists no vault of the phone', async () => {
    const { page, plugin } = await openWithStatus([])

    expect(page.connection.isConnectable.value).toBe(false)
    expect(page.connection.label.value).toBe('')
    await page.connection.connect.connectNew()
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)
  })
})

describe('useSyncPage restoring', () => {
  it('asks before a restore while the identity of the phone is still read', () => {
    const { page } = openSync()

    page.steps.startRestore()

    expect(page.stage.value).toBe('replace')
  })

  it('offers the words of the restore at once when the phone has no identity', async () => {
    const { page } = openSync()
    await flushPromises()

    page.steps.startRestore()

    expect(page.stage.value).toBe('restore')
  })

  it('hides the recovery words of the phone when a restore starts', async () => {
    const { page } = openSync({
      answers: {
        getIdentity: () => NOT_BACKED_UP,
        getRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }),
      },
    })
    await flushPromises()
    await page.recoveryWords.actions.open('show')
    expect(page.recoveryWords.step.value).toBe('words')

    page.steps.startRestore()

    expect(page.recoveryWords.step.value).toBe('hidden')
    expect(page.recoveryWords.shown.value).toStrictEqual([])
  })

  it('forgets the words typed for the restore on Cancel', async () => {
    const { page } = openSync({ answers: { getIdentity: () => NOT_BACKED_UP } })
    await flushPromises()
    page.steps.startRestore()
    page.steps.confirmReplace()
    page.restore.text.value = 'abandon ability able'

    await page.steps.cancelRestore()

    expect(page.restore.text.value).toBe('')
    expect(page.stage.value).toBe('identity')
  })
})

describe('useSyncPage with an identity call that throws', () => {
  it('says that the identity could not be read', async () => {
    const scope = effectScope()
    scopes.push(scope)
    const plugin = createPluginFetch({ ListRemoteVaults: { vaults: [] } })
    const page = scope.run(() =>
      useSyncPage({
        identity: {
          ...createIdentityApi(createScriptedIdentityRpc({})),
          getIdentity: () => Promise.reject(new Error('the core stopped')),
        },
        sync: createSyncApi(createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch), SYNC_SERVICE, () => PHONE_VAULT_ID),
        words: createRecoveryWordsApi(),
      }),
    )
    await flushPromises()

    expect(page?.problem.value).not.toBe('')
  })
})
