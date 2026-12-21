/**
 * The link of a device on the Numen Sync screen of the phone: the phone that has the identity shows its QR code and
 * approves the computer that scanned it; the phone with none reads the code of the computer and joins its identity.
 * The core is the in-memory IdentityService, the test plays the computer, and the camera is the outer edge.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityApi } from '@/entities/identity'
import { createSyncApi } from '@/entities/synced-vault'
import { LinkScanner } from '@/features/device-link'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import {
  COMPUTER_IDENTITY,
  RECOVERY_WORDS,
  createIdentityCore,
} from '@/shared/testing/identityCore'
import { LINK_TEXT, NEW_DEVICE } from '@/shared/testing/linkCore'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, SYNC_SERVICE } from '@/shared/testing/syncWire'
import SyncPage from './SyncPage.vue'

const mounted: VueWrapper[] = []

const refuseCamera = (): Promise<MediaStream> =>
  Promise.reject(new DOMException('Permission denied', 'NotAllowedError'))

async function openSync(hasIdentity: boolean) {
  const core = createIdentityCore({
    link: { offeredAccount: COMPUTER_IDENTITY.accountFingerprint },
  })
  if (hasIdentity) await createIdentityApi(core.rpc).createIdentity(RECOVERY_WORDS)
  const plugin = createPluginFetch({
    ListRemoteVaults: { vaults: [] },
    WatchStatus: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412),
  })
  const page = mount(SyncPage, {
    props: {
      identity: createIdentityApi(core.rpc),
      sync: createSyncApi(
        createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
        SYNC_SERVICE,
        () => PHONE_VAULT_ID,
      ),
      words: createRecoveryWordsApi(),
      camera: refuseCamera,
    },
    attachTo: document.body,
  })
  mounted.push(page)
  await flushPromises()
  return { core, page }
}

const find = (page: VueWrapper, id: string) => page.find(`[data-testid="${id}"]`)

async function tap(page: VueWrapper, id: string): Promise<void> {
  await page.get(`[data-testid="${id}"]`).trigger('click')
  await flushPromises()
}

/** Lets the phone read the link once more. */
async function readLink(): Promise<void> {
  await vi.advanceTimersByTimeAsync(500)
  await flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
})

afterEach(() => {
  for (const page of mounted.splice(0)) page.unmount()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('SyncPage linking a new device', () => {
  it('shows the QR code of the phone and links the computer the person approves', async () => {
    const { core, page } = await openSync(true)

    await tap(page, 'link-device')
    await readLink()
    expect(page.find('svg[role="img"]').attributes('aria-label')).toBe('QR code')
    expect(find(page, 'device-link').text()).toContain(
      'On the other device, choose Use existing and scan this code.',
    )
    core.link.scanByNewDevice()
    await readLink()
    expect(find(page, 'device-link').text()).toContain(NEW_DEVICE.fingerprint)
    await tap(page, 'approve-device')
    await readLink()

    expect(core.link.sent.decided).toStrictEqual([true])
    expect(find(page, 'device-link').text()).toContain(`${NEW_DEVICE.name} linked`)
  })

  it('cancels the link in the core when the person closes it', async () => {
    const { core, page } = await openSync(true)
    await tap(page, 'link-device')

    await tap(page, 'close-link')

    expect(core.link.isRunning()).toBe(false)
    expect(find(page, 'device-link').exists()).toBe(false)
    expect(find(page, 'link-device').exists()).toBe(true)
  })
})

describe('SyncPage using an existing identity', () => {
  it('joins the identity of the computer whose code the camera read and shows it', async () => {
    const { core, page } = await openSync(false)

    await tap(page, 'use-existing')
    page.getComponent(LinkScanner).vm.$emit('scanned', LINK_TEXT)
    await flushPromises()
    core.link.offerAccount()
    await readLink()
    expect(find(page, 'device-link').text()).toContain(
      `Use identity ${COMPUTER_IDENTITY.accountFingerprint} on this device?`,
    )
    await tap(page, 'join-identity')
    await readLink()

    expect(core.link.sent.joined).toStrictEqual([true])
    expect(find(page, 'device-link').exists()).toBe(false)
    expect(find(page, 'sync-screen').text()).toContain(COMPUTER_IDENTITY.accountFingerprint)
  })

  it('says the camera is not allowed when the person refused it', async () => {
    const { page } = await openSync(false)

    await tap(page, 'use-existing')
    await flushPromises()

    expect(page.get('[role="alert"]').text()).toBe('The camera is not allowed.')
  })
})
