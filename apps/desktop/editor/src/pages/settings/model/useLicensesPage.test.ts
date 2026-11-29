import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import type { LicenseInfo } from '@/entities/license'
import type { Result } from '@numen/result'
import type { InstallationLicenses } from '../types'
import { WORDS as words } from '../words'
import { useLicenseCard, useLicensesPage } from './useLicensesPage'

const createLicense = (overrides: Partial<LicenseInfo> = {}): LicenseInfo => ({
  id: 'org.example.pro',
  title: 'Pro Pack',
  contributors: [
    { pluginId: 'org.example.atlas', pluginName: 'Atlas', description: 'Unlock maps' },
  ],
  providers: [
    {
      provider: 'stripe',
      providerName: 'Stripe',
      productId: 'prod_1',
      checkoutUrl: 'https://buy.example/pro',
      paymentMethods: ['card'],
    },
    {
      provider: 'empty',
      providerName: 'No Checkout',
      productId: 'prod_2',
      checkoutUrl: '',
      paymentMethods: [],
    },
  ],
  status: 'inactive',
  isActive: false,
  hasKey: false,
  keyHint: '',
  activeProvider: '',
  instanceName: '',
  expiresUnixMs: 0,
  verifiedUnixMs: 0,
  ...overrides,
})

const flush = () => new Promise((done) => setTimeout(done, 0))

describe('useLicensesPage', () => {
  it('loads and watches licenses on mount, delegates actions, and aborts watch on unmount', async () => {
    const item = createLicense()
    const list = ref<readonly LicenseInfo[]>([item])
    let capturedSignal: AbortSignal | undefined
    const load = vi.fn(async () => undefined)
    const watch = vi.fn(async (signal: AbortSignal) => {
      capturedSignal = signal
    })
    const activate = vi.fn(
      async (_id: string, _key: string): Promise<Result<LicenseInfo, string>> => ({
        ok: true,
        value: item,
      }),
    )
    const deactivate = vi.fn(async (_id: string): Promise<Result<LicenseInfo, string>> => ({
      ok: true,
      value: item,
    }))
    const store: InstallationLicenses = { list, load, watch, activate, deactivate }

    let page!: ReturnType<typeof useLicensesPage>
    const Host = defineComponent({
      setup() {
        page = useLicensesPage(() => store)
        return () => h('div')
      },
    })

    const wrapper = mount(Host)
    expect(load).toHaveBeenCalledTimes(1)
    expect(watch).toHaveBeenCalledTimes(1)
    expect(capturedSignal?.aborted).toBe(false)
    expect(page.licenses.value).toStrictEqual([item])

    await page.activate(item.id, 'KEY-1')
    expect(activate).toHaveBeenCalledWith(item.id, 'KEY-1')

    await page.deactivate(item.id)
    expect(deactivate).toHaveBeenCalledWith(item.id)

    wrapper.unmount()
    expect(capturedSignal?.aborted).toBe(true)
  })
})

describe('useLicenseCard view', () => {
  const createCard = (initial: LicenseInfo) => {
    const license = ref(initial)
    const activate = vi.fn(async (): Promise<Result<LicenseInfo, string>> => ({
      ok: true,
      value: license.value,
    }))
    const deactivate = vi.fn(async (): Promise<Result<LicenseInfo, string>> => ({
      ok: true,
      value: license.value,
    }))
    const card = useLicenseCard({
      getLicense: () => license.value,
      activate,
      deactivate,
    })
    return { license, card, activate, deactivate }
  }

  it('falls back to license id when title is empty', () => {
    const { license, card } = createCard(createLicense({ title: 'Pro Pack' }))
    expect(card.view.displayTitle.value).toBe('Pro Pack')

    license.value = createLicense({ id: 'org.example.fallback', title: '' })
    expect(card.view.displayTitle.value).toBe('org.example.fallback')
  })

  it('formats status text for every license status and instance name', () => {
    const { license, card } = createCard(createLicense({ status: 'inactive' }))
    expect(card.view.statusText.value).toBe(words.licenseStatusInactive)

    license.value = createLicense({ status: 'active', instanceName: 'MacBook' })
    expect(card.view.statusText.value).toBe(`${words.licenseStatusActive} · MacBook`)

    license.value = createLicense({ status: 'active', instanceName: '' })
    expect(card.view.statusText.value).toBe(words.licenseStatusActive)

    license.value = createLicense({ status: 'expired' })
    expect(card.view.statusText.value).toBe(words.licenseStatusExpired)

    license.value = createLicense({ status: 'unverified' })
    expect(card.view.statusText.value).toBe(words.licenseStatusUnverified)
  })

  it('filters buy options to providers with a non-empty checkoutUrl', () => {
    const { card } = createCard(createLicense())
    expect(card.view.buyOptions.value.map((one) => one.provider)).toStrictEqual(['stripe'])
  })

  it('hides redundant pluginName only when a single contributor matches the display title', () => {
    const { license, card } = createCard(
      createLicense({
        title: 'Atlas',
        contributors: [{ pluginId: 'a', pluginName: 'Atlas', description: 'Maps' }],
      }),
    )
    expect(card.view.contributors.value).toStrictEqual([
      { pluginId: 'a', pluginName: '', description: 'Maps' },
    ])

    license.value = createLicense({
      title: 'Atlas',
      contributors: [
        { pluginId: 'a', pluginName: 'Atlas', description: 'Maps' },
        { pluginId: 'b', pluginName: 'Compass', description: 'Routes' },
      ],
    })
    expect(card.view.contributors.value).toStrictEqual([
      { pluginId: 'a', pluginName: 'Atlas', description: 'Maps' },
      { pluginId: 'b', pluginName: 'Compass', description: 'Routes' },
    ])

    license.value = createLicense({
      title: 'Suite',
      contributors: [{ pluginId: 'a', pluginName: 'Atlas', description: 'Maps' }],
    })
    expect(card.view.contributors.value).toStrictEqual([
      { pluginId: 'a', pluginName: 'Atlas', description: 'Maps' },
    ])
  })

  it('tracks trimmed draft key state and clears problem on edit', async () => {
    const { card, activate } = createCard(createLicense())
    expect(card.state.problem.value).toBe('')
    expect(card.view.hasDraftKey.value).toBe(false)

    card.actions.setDraftKey('   ')
    expect(card.view.hasDraftKey.value).toBe(false)

    card.actions.setDraftKey('  KEY-1  ')
    expect(card.view.hasDraftKey.value).toBe(true)

    activate.mockResolvedValueOnce({ ok: false, error: 'invalid key' })
    card.actions.submitActivate()
    await flush()
    expect(card.state.problem.value).toBe('invalid key')

    card.actions.setDraftKey('KEY-2')
    expect(card.state.problem.value).toBe('')
  })
})

describe('useLicenseCard activate and deactivate actions', () => {
  it('guards activation against blank keys, concurrent calls, and existing keys', async () => {
    const license = ref(createLicense({ hasKey: false }))
    let resolveActivate!: (result: Result<LicenseInfo, string>) => void
    const activate = vi.fn(
      () =>
        new Promise<Result<LicenseInfo, string>>((resolve) => {
          resolveActivate = resolve
        }),
    )
    const deactivate = vi.fn(async (): Promise<Result<LicenseInfo, string>> => ({
      ok: true,
      value: license.value,
    }))
    const card = useLicenseCard({
      getLicense: () => license.value,
      activate,
      deactivate,
    })

    // Blank / whitespace key does nothing.
    card.actions.setDraftKey('   ')
    card.actions.submitActivate()
    expect(activate).not.toHaveBeenCalled()
    expect(card.state.isBusy.value).toBe(false)

    // Trims key, marks busy, ignores concurrent submits, clears draft on success.
    card.actions.setDraftKey('  KEY-ABC  ')
    card.actions.submitActivate()
    expect(card.state.isBusy.value).toBe(true)
    expect(activate).toHaveBeenCalledWith(license.value.id, 'KEY-ABC')

    card.actions.submitActivate()
    expect(activate).toHaveBeenCalledTimes(1)

    resolveActivate({ ok: true, value: createLicense({ hasKey: true }) })
    await flush()
    expect(card.state.isBusy.value).toBe(false)
    expect(card.state.draftKey.value).toBe('')
    expect(card.state.problem.value).toBe('')

    // Existing key blocks activation.
    license.value = createLicense({ hasKey: true })
    card.actions.setDraftKey('KEY-NEW')
    card.actions.submitActivate()
    expect(activate).toHaveBeenCalledTimes(1)
  })

  it('clears prior activation problem on retry and records thrown errors', async () => {
    const license = ref(createLicense({ hasKey: false }))
    let resolveSecond!: (result: Result<LicenseInfo, string>) => void
    const activate = vi
      .fn<() => Promise<Result<LicenseInfo, string>>>()
      .mockResolvedValueOnce({ ok: false, error: 'first failure' })
      .mockImplementationOnce(
        () =>
          new Promise<Result<LicenseInfo, string>>((resolve) => {
            resolveSecond = resolve
          }),
      )
      .mockRejectedValueOnce(new Error('network down'))
    const card = useLicenseCard({
      getLicense: () => license.value,
      activate,
      deactivate: vi.fn(async () => ({ ok: true as const, value: license.value })),
    })

    card.actions.setDraftKey('KEY-1')
    card.actions.submitActivate()
    await flush()
    expect(card.state.problem.value).toBe('first failure')

    // Retrying clears problem immediately before resolution.
    card.actions.submitActivate()
    expect(card.state.problem.value).toBe('')
    resolveSecond({ ok: false, error: 'second failure' })
    await flush()
    expect(card.state.problem.value).toBe('second failure')

    // Rejection is formatted into problem and clears busy.
    card.actions.submitActivate()
    await flush()
    expect(card.state.problem.value).toBe('Numen is not responding; retrying')
    expect(card.state.isBusy.value).toBe(false)
  })

  it('guards deactivation, handles ok/error/rejection, and clears busy and problem', async () => {
    const license = ref(createLicense({ hasKey: false }))
    let resolveFirst!: (result: Result<LicenseInfo, string>) => void
    const deactivate = vi
      .fn<() => Promise<Result<LicenseInfo, string>>>()
      .mockImplementationOnce(
        () =>
          new Promise<Result<LicenseInfo, string>>((resolve) => {
            resolveFirst = resolve
          }),
      )
      .mockResolvedValueOnce({ ok: false, error: 'cannot deactivate' })
      .mockRejectedValueOnce(new Error('offline'))
    const card = useLicenseCard({
      getLicense: () => license.value,
      activate: vi.fn(async () => ({ ok: true as const, value: license.value })),
      deactivate,
    })

    // Without a key, deactivate is ignored.
    card.actions.submitDeactivate()
    expect(deactivate).not.toHaveBeenCalled()

    // With a key: marks busy, ignores concurrent call, clears busy on ok.
    license.value = createLicense({ hasKey: true })
    card.actions.submitDeactivate()
    expect(card.state.isBusy.value).toBe(true)
    expect(deactivate).toHaveBeenCalledWith(license.value.id)
    card.actions.submitDeactivate()
    expect(deactivate).toHaveBeenCalledTimes(1)

    resolveFirst({ ok: true, value: createLicense({ hasKey: false }) })
    await flush()
    expect(card.state.isBusy.value).toBe(false)
    expect(card.state.problem.value).toBe('')

    // Error result sets problem.
    card.actions.submitDeactivate()
    await flush()
    expect(card.state.problem.value).toBe('cannot deactivate')
    expect(card.state.isBusy.value).toBe(false)

    // Subsequent deactivate clears problem immediately, and rejection records formatted error.
    card.actions.submitDeactivate()
    expect(card.state.problem.value).toBe('')
    await flush()
    expect(card.state.problem.value).toBe('Numen is not responding; retrying')
    expect(card.state.isBusy.value).toBe(false)
  })
})
