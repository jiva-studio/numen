/**
 * The link of another device on the page "Identity and licenses" of a device whose identity has no backup: the
 * identity stays until the link is made, and the page then shows the identity of the other device. The stores, the
 * dialogs and the page are real; the core is a client that keeps one identity and one link.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityStore, type IdentityInfo, type LinkInfo } from '@/entities/identity'
import { click, dispose, enterText, findButton, getScreen, textInputs } from '@/testing/dom'
import {
  createDeviceInfo,
  createIdentityClient,
  createLinkInfo,
  wrapIdentityClient,
} from '@/testing/identityClient'
import {
  createInertKeyFile,
  createInstallation,
  createSettingsState,
} from '@/testing/settings/installation'
import SettingsTab from '../SettingsTab.vue'

const UNSAVED: IdentityInfo = {
  accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
  deviceName: 'Laptop',
  deviceAddedAt: '2026-11-22T12:00:00Z',
  isRevoked: false,
  keyEpoch: 0,
  isBackedUp: false,
}

const LINKED: IdentityInfo = {
  ...UNSAVED,
  accountFingerprint: '7B1D 04E2 6666 7777 8888 9999 AAAA BBBB',
  deviceFingerprint: 'EEEE FFFF 0000 1111 4444 5555 6666 7777',
  isBackedUp: true,
}

let tab: VueWrapper | undefined

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  if (tab !== undefined) dispose(tab)
  tab = undefined
})

const createCore = () => {
  const held: { identity: IdentityInfo | undefined; link: LinkInfo } = {
    identity: UNSAVED,
    link: createLinkInfo({ role: 'joiner', mode: 'scan', phase: 'confirmAccount' }),
  }
  const ok = <T>(value: T) => Promise.resolve({ ok: true as const, value })
  const listDevices = () => {
    if (held.identity === undefined) return []
    const own = createDeviceInfo({ fingerprint: held.identity.deviceFingerprint })
    return held.identity === LINKED
      ? [createDeviceInfo({ name: 'Phone', fingerprint: 'CCCC DDDD', isThis: false }), own]
      : [own]
  }
  const client = createIdentityClient({
    get: () => ok(held.identity),
    delete: () => {
      held.identity = undefined
      return Promise.resolve()
    },
    startLink: () => ok(held.link),
    getLink: () => ok(held.link),
    confirmJoin: (isApproved) => {
      held.link = isApproved
        ? { ...held.link, phase: 'linked' }
        : { ...held.link, phase: 'failed', reason: 'declined' }
      if (isApproved) held.identity = LINKED
      return ok(undefined)
    },
    listDevices: () => ok(listDevices()),
  })
  return { held, client }
}

const openPage = async (core: ReturnType<typeof createCore>) => {
  const store = createIdentityStore(wrapIdentityClient(core.client), vi.fn())
  const installation = createInstallation({
    identity: {
      ...store,
      writeMessage: vi.fn(),
      recovery: { ...store.recovery, ...store.backup },
      keyFile: createInertKeyFile(),
      account: { isEnabled: ref(true), enable: () => Promise.resolve() },
    },
  })
  tab = mount(SettingsTab, {
    props: { state: createSettingsState(installation) },
    attachTo: document.body,
  })
  await click(findButton(/^Identity and licenses$/))
  return tab
}

const startReplace = async () => {
  await click(findButton(/^Use existing$/))
  await click(findButton(/^Replace$/))
}

const useLink = async () => {
  await click(findButton(/^Paste link$/))
  await enterText(
    textInputs(getScreen().get('[role="dialog"]').element)[0] as HTMLInputElement,
    'numen://link?v=1',
  )
  await click(findButton(/^Use link$/))
}

const hasDialog = () => getScreen().find('[role="dialog"]').exists()

describe('the link of another device over an identity that is not backed up', () => {
  it('keeps the identity when the person closes the link', async () => {
    const core = createCore()
    const page = await openPage(core)
    await startReplace()
    expect(getScreen().get('[role="dialog"]').text()).toContain('Use existing')

    await click(findButton(/^Close$/))

    expect(hasDialog()).toBe(false)
    expect(core.held.identity).toStrictEqual(UNSAVED)
    expect(page.html()).toContain(UNSAVED.accountFingerprint)
  })

  it('keeps the identity when the person declines the identity of the other device', async () => {
    const core = createCore()
    const page = await openPage(core)
    await startReplace()
    await useLink()

    await click(findButton(/^Cancel$/))

    expect(core.held.link.reason).toBe('declined')
    expect(core.held.identity).toStrictEqual(UNSAVED)
    expect(page.html()).toContain(UNSAVED.accountFingerprint)
  })

  it('keeps the identity when the link expires', async () => {
    vi.useFakeTimers()
    const core = createCore()
    const page = await openPage(core)
    await startReplace()
    await useLink()

    core.held.link = { ...core.held.link, phase: 'failed', reason: 'expired' }
    await vi.advanceTimersByTimeAsync(600)
    await flushPromises()

    expect(findButton(/^Try again$/)).toBeDefined()
    expect(core.held.identity).toStrictEqual(UNSAVED)
    expect(page.html()).toContain(UNSAVED.accountFingerprint)
  })

  it('closes the dialog and shows the linked identity with its devices when the link is made', async () => {
    const page = await openPage(createCore())
    await startReplace()
    await useLink()

    await click(findButton(/^Use identity$/))
    await flushPromises()

    expect(hasDialog()).toBe(false)
    expect(page.html()).toContain(LINKED.accountFingerprint)
    expect(page.html()).not.toContain(UNSAVED.accountFingerprint)
    expect(page.get('ul[aria-label="Devices"]').text()).toContain('Phone')
    expect(page.html()).not.toContain(UNSAVED.deviceFingerprint)
  })
})
