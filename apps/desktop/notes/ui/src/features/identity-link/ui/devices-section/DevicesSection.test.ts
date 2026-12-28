/** The list of devices, the revoke after a question, and the one way to join an account, against the real store. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityStore, type AccountPlugin, type DeviceInfo } from '@/entities/identity'
import { click, dispose, findButton, findMenuItem, findText, getScreen } from '@/testing/dom'
import {
  createDeviceInfo,
  createIdentityClient,
  type IdentityCalls,
  wrapIdentityClient,
} from '@/testing/identityClient'
import DevicesSection from './DevicesSection.vue'

const THIS = createDeviceInfo()
const OTHER = createDeviceInfo({
  name: 'Phone',
  fingerprint: '1111 2222 3333 4444 5555 6666 7777 8888',
  isThis: false,
})

const notifyRemoval = vi.fn()
let wrapper: VueWrapper | undefined
afterEach(() => {
  notifyRemoval.mockClear()
  if (wrapper !== undefined) dispose(wrapper)
  wrapper = undefined
})

const mountSection = async (
  devices: readonly DeviceInfo[],
  overrides: Partial<IdentityCalls> = {},
  isLinking = false,
  account?: AccountPlugin,
) => {
  const client = createIdentityClient({
    listDevices: () => Promise.resolve({ ok: true, value: devices }),
    ...overrides,
  })
  const store = createIdentityStore(wrapIdentityClient(client), vi.fn(), undefined, notifyRemoval)
  wrapper = mount(DevicesSection, {
    props: { calls: store.devices, isLinking, ...(account === undefined ? {} : { account }) },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}

const createAccount = (isEnabled: boolean): AccountPlugin => ({
  isEnabled: ref(isEnabled),
  enable: vi.fn(() => Promise.resolve()),
})

const openMenu = async (index: number): Promise<void> => {
  const row = document.querySelectorAll('li')[index]
  row?.dispatchEvent(
    new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 40, clientY: 40 }),
  )
  await flushPromises()
}

describe('the devices section', () => {
  it('lists the devices of the identity and marks this one', async () => {
    const section = await mountSection([THIS, OTHER])
    const rows = section.findAll('li')
    expect(rows).toHaveLength(2)
    expect(rows[0]?.text()).toContain('This device')
    expect(rows[1]?.html()).toContain(OTHER.fingerprint)
  })

  it('has no button on any row and opens a menu with Remove on a right-click of another device', async () => {
    const section = await mountSection([THIS, OTHER])
    expect(section.find('li button').exists()).toBe(false)
    expect(document.querySelector('[role="menuitem"]')).toBeNull()
    await openMenu(1)
    expect(findMenuItem(/^Remove$/)).not.toBeNull()
  })

  it('opens no menu on this device and makes only another device reachable by keyboard', async () => {
    const section = await mountSection([THIS, OTHER])
    await openMenu(0)
    expect(document.querySelector('[role="menuitem"]')).toBeNull()
    const rows = section.findAll('li')
    expect(rows[0]?.attributes('tabindex')).toBeUndefined()
    expect(rows[1]?.attributes('tabindex')).toBe('0')
  })

  it('revokes a device only after the person confirms the question', async () => {
    const revokeDevice = vi.fn(() => Promise.resolve({ ok: true as const, value: undefined }))
    await mountSection([THIS, OTHER], { revokeDevice })
    await openMenu(1)
    await click(findMenuItem(/^Remove$/))
    expect(
      findText(`Phone (${OTHER.fingerprint}) will lose access. The files on the device stay.`),
    ).not.toBeNull()
    expect(revokeDevice).not.toHaveBeenCalled()
    await click(findButton(/^Remove$/))
    expect(revokeDevice).toHaveBeenCalledWith(OTHER.fingerprint)
  })

  it('keeps the device as removing once the person confirms, until the server took the removal', async () => {
    let listed: readonly DeviceInfo[] = [THIS, OTHER]
    const revokeDevice = () => {
      listed = [THIS, { ...OTHER, removal: 'pending' }]
      return Promise.resolve({ ok: true as const, value: undefined })
    }
    const section = await mountSection([THIS, OTHER], {
      revokeDevice,
      listDevices: () => Promise.resolve({ ok: true, value: listed }),
    })
    expect(section.findAll('li')).toHaveLength(2)
    await openMenu(1)
    await click(findMenuItem(/^Remove$/))
    await click(findButton(/^Remove$/))
    await flushPromises()
    const rows = section.findAll('li')
    expect(rows).toHaveLength(2)
    expect(rows[1]?.get('[role="status"]').attributes('aria-label')).toBe('Removing…')
    expect(rows[1]?.text()).not.toContain('Removing')
    expect(rows[1]?.html()).not.toContain(OTHER.fingerprint)
    await openMenu(1)
    expect(document.querySelector('[role="menuitem"]')).toBeNull()
  })

  it('shows a device signed out while its removal waits', async () => {
    const section = await mountSection([THIS, { ...OTHER, removal: 'signedOut' }])
    expect(section.findAll('li')[1]?.text()).toContain('Signed out, removal pending')
  })

  it('lists a device whose removal waits for Numen Sync with how to remove it', async () => {
    const section = await mountSection([THIS, { ...OTHER, removal: 'held' }])
    expect(section.findAll('li')[1]?.text()).toContain(
      'To remove this device, turn on Numen Sync here, or remove it from a device where Numen Sync is on',
    )
  })

  it('shows a removal that waits while Numen Account is off with the button that turns it on', async () => {
    const account = createAccount(false)
    const section = await mountSection([THIS, { ...OTHER, removal: 'signedOut' }], {}, false, account)

    expect(section.findAll('li')[1]?.text()).toContain('Removing a device needs Numen Account')
    await click(findButton(/^Enable Numen Account$/))
    expect(account.enable).toHaveBeenCalledOnce()
  })

  it('shows the signed-out removal while Numen Account is on', async () => {
    const section = await mountSection([THIS, { ...OTHER, removal: 'signedOut' }], {}, false, createAccount(true))

    expect(section.findAll('li')[1]?.text()).toContain('Signed out, removal pending')
    expect(section.text()).not.toContain('Removing a device needs Numen Account')
  })

  it('keeps the row of a failed removal as it was and offers Remove again', async () => {
    const section = await mountSection([
      THIS,
      { ...OTHER, removal: 'failed', removalDetail: 'offline' },
    ])
    const row = section.findAll('li')[1]
    expect(row?.text()).not.toContain('not removed')
    expect(row?.find('[role="alert"]').exists()).toBe(false)
    expect(row?.html()).toContain(OTHER.fingerprint)
    await openMenu(1)
    expect(findMenuItem(/^Remove$/)).not.toBeNull()
  })

  it('reports a failed removal once and takes the report away when the removal runs again', async () => {
    let listed: readonly DeviceInfo[] = [
      THIS,
      { ...OTHER, removal: 'failed', removalDetail: 'offline' },
    ]
    const revokeDevice = () => {
      listed = [THIS, { ...OTHER, removal: 'pending' }]
      return Promise.resolve({ ok: true as const, value: undefined })
    }
    await mountSection(listed, {
      revokeDevice,
      listDevices: () => Promise.resolve({ ok: true, value: listed }),
    })
    expect(notifyRemoval.mock.calls).toEqual([['The device was not removed: offline', 'error']])
    await openMenu(1)
    await click(findMenuItem(/^Remove$/))
    await click(findButton(/^Remove$/))
    await flushPromises()
    expect(notifyRemoval.mock.calls.slice(1)).toEqual([['']])
  })

  it('keeps the device when the person cancels the question', async () => {
    const revokeDevice = vi.fn(() => Promise.resolve({ ok: true as const, value: undefined }))
    await mountSection([THIS, OTHER], { revokeDevice })
    await openMenu(1)
    await click(findMenuItem(/^Remove$/))
    await click(findButton(/^Cancel$/))
    expect(revokeDevice).not.toHaveBeenCalled()
  })

  it('shows the refusal of a revoke', async () => {
    const revokeDevice = () =>
      Promise.resolve({
        ok: false as const,
        error: { error: 'revokeRaced' as const, message: 'x' },
      })
    const section = await mountSection([THIS, OTHER], { revokeDevice })
    await openMenu(1)
    await click(findMenuItem(/^Remove$/))
    await click(findButton(/^Remove$/))
    expect(section.get('[role="alert"]').text()).toBe(
      'A device was added while you revoked. Check the list.',
    )
  })

  it('draws the link dialog when isLinking is set', async () => {
    await mountSection([THIS], {}, true)
    expect(getScreen().get('[role="dialog"] h2').text()).toBe('Link a device')
  })

  it('draws no link dialog while isLinking is not set', async () => {
    await mountSection([THIS])
    expect(getScreen().find('[role="dialog"]').exists()).toBe(false)
  })
})

describe('devices with the same name', () => {
  it('removes the one that was chosen and keeps the other with its own fingerprint', async () => {
    const twin = { ...OTHER, fingerprint: 'aaaa bbbb cccc dddd eeee ffff 0000 1111' }
    let listed: readonly DeviceInfo[] = [THIS, OTHER, twin]
    const revokeDevice = vi.fn((fingerprint: string) => {
      listed = listed.filter((device) => device.fingerprint !== fingerprint)
      return Promise.resolve({ ok: true as const, value: undefined })
    })
    const section = await mountSection([THIS, OTHER, twin], {
      revokeDevice,
      listDevices: () => Promise.resolve({ ok: true, value: listed }),
    })
    await openMenu(2)
    await click(findMenuItem(/^Remove$/))
    expect(findText(new RegExp(twin.fingerprint))).not.toBeNull()
    await click(findButton(/^Remove$/))
    await flushPromises()
    expect(revokeDevice).toHaveBeenCalledWith(twin.fingerprint)
    const rows = section.findAll('li')
    expect(rows).toHaveLength(2)
    expect(rows[1]?.html()).toContain(OTHER.fingerprint)
  })
})

describe('the note of a device that joined the identity', () => {
  afterEach(() => {
    vi.useRealTimers()
    localStorage.clear()
  })

  const at = (now: string): void => {
    localStorage.clear()
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(now))
  }

  it('notes a device linked after this one until the list was left once', async () => {
    at('2026-11-25T12:00:00Z')
    const linked = { ...OTHER, addedAt: '2026-11-23T10:00:00Z' }
    const first = await mountSection([THIS, linked])
    expect(first.get('[role="status"]').text()).toBe(
      'Phone joined the identity 23 November. If it was not you, restore with the recovery words.',
    )
    dispose(first)
    wrapper = undefined

    const again = await mountSection([THIS, linked])
    expect(again.find('[role="status"]').exists()).toBe(false)
  })

  it('notes a device the recovery words added as a use of the words', async () => {
    at('2026-11-25T12:00:00Z')
    const restored = { ...OTHER, addedAt: '2026-11-23T10:00:00Z', isAddedWithWords: true }
    const section = await mountSection([THIS, restored])
    expect(section.get('[role="status"]').text()).toBe(
      'Phone joined the identity with the recovery words 23 November. If it was not you, someone has your recovery words.',
    )
  })

  it('notes no device linked before this one or more than 30 days ago', async () => {
    at('2027-01-10T12:00:00Z')
    const own = { ...THIS, addedAt: '2026-11-20T10:00:00Z' }
    const before = { ...OTHER, addedAt: '2026-11-19T10:00:00Z' }
    const old = { ...OTHER, name: 'Tablet', fingerprint: '9999 2222 3333 4444 5555 6666 7777 8888', addedAt: '2026-12-01T10:00:00Z' }
    const section = await mountSection([own, before, old])
    expect(section.find('[role="status"]').exists()).toBe(false)
  })
})
