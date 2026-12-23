/** What the settings know between two openings, against the identity calls and the settings of a phone kept in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createSettingsState } from '@/features/settings-state'
import { createSettingsPhone } from '@/testing/settings/phone'
import { useSyncPage } from './useSyncPage'

const scopes: ReturnType<typeof effectScope>[] = []

async function openPhone(setup: Parameters<typeof createSettingsPhone>[0] = {}) {
  const phone = await createSettingsPhone(setup)
  await flushPromises()
  return phone
}

function openSync(apis: Awaited<ReturnType<typeof createSettingsPhone>>['apis']) {
  const scope = effectScope()
  scopes.push(scope)
  const page = scope.run(() => useSyncPage(apis, apis.state))
  if (page === undefined) throw new Error('the scope ran nothing')
  return page
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('the identity the settings know', () => {
  it('is shown by an opening before the core answered', async () => {
    const { apis } = await openPhone()

    const page = openSync(apis)

    expect(page.stage.value).toBe('identity')
    expect(page.phoneIdentity.value?.accountFingerprint).toBe(
      '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1',
    )
  })

  it('stays when an opening cannot read it, with the reason', async () => {
    const { apis, core } = await openPhone()
    core.failNext('getIdentity')

    const page = openSync(apis)
    await flushPromises()

    expect(page.stage.value).toBe('identity')
    expect(page.phoneIdentity.value).toBeDefined()
    expect(page.problem.value).toBe('Numen is not responding; retrying')
  })

  it('leaves the restore the person began while it was read', async () => {
    const { apis } = await openPhone({ isBackedUp: false })
    const page = openSync(apis)

    page.steps.startRestore()
    await flushPromises()

    expect(page.stage.value).toBe('replace')
  })
})

describe('the state of the settings', () => {
  it('forgets the devices and the vaults in the cloud with the identity they belong to', async () => {
    const { apis } = await openPhone()
    const page = openSync(apis)
    await flushPromises()
    expect(apis.state.devices.list.current.value).not.toHaveLength(0)
    expect(apis.state.sync.remote.current.value).not.toHaveLength(0)

    await apis.identity.delete()
    await page.steps.reload()

    expect(apis.state.identity.current.value).toBeNull()
    expect(apis.state.devices.list.current.value).toHaveLength(0)
    expect(apis.state.sync.remote.current.value).toHaveLength(0)
  })

  it('keeps a value on the screen while its write runs and a read brings the last one', async () => {
    const { apis } = await openPhone()
    let finish: () => void = () => undefined
    const written = new Promise<void>((resolve) => {
      finish = resolve
    })
    const { settings } = createSettingsState({
      ...apis,
      storage: apis.state.devices.storage,
      settings: {
        read: () => apis.settings.read(),
        write: async (name, value) => {
          await written
          return apis.settings.write(name, value)
        },
      },
    })
    const writing = settings.write('md.numen.sync/syncIntervalSeconds', 300)

    await settings.load()
    expect(settings.changed['md.numen.sync/syncIntervalSeconds']).toBe(300)

    finish()
    await writing
    await settings.load()
    expect(settings.changed).toStrictEqual({})
  })
})
