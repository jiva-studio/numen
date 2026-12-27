/** What the settings know between two openings, against the identity calls and the settings of a phone kept in memory. */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { readIdentity } from '@/entities/identity'
import { createWireIdentity, type IdentityAnswer } from '@/shared/testing/identityWire'
import { createSettingsPhone, type PhoneSetup } from '@/testing/settings/phone'
import { createSettingsState } from './settingsState'

async function openPhone(setup: PhoneSetup = {}) {
  const phone = createSettingsPhone(setup)
  await flushPromises()
  return phone
}

describe('the state of the settings', () => {
  it('forgets the devices and the vaults in the cloud with the identity they belong to', async () => {
    const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({ identity: createWireIdentity() }))
    const { apis } = await openPhone({ identity: { getIdentity } })
    const { identity, sync, devices } = apis.state
    await sync.remote.update(() => apis.sync.listRemoteVaults())
    expect(devices.list.current.value).not.toHaveLength(0)
    expect(sync.remote.current.value).not.toHaveLength(0)

    getIdentity.mockReturnValue({})
    await readIdentity(identity, apis.identity)

    expect(identity.current.value).toBeNull()
    expect(devices.list.current.value).toHaveLength(0)
    expect(sync.remote.current.value).toHaveLength(0)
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
