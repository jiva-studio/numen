/**
 * Where the keys are kept, on the page "Identity and licenses" of a computer without a system keychain:
 * before the way is chosen the page shows only the card that asks it, and once it is chosen the page
 * shows the identity and nothing about the keys. The key file store and the page are real; the core is replaced by its calls.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { DOMWrapper, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { asFailure, asValue } from '@numen/result'
import { createKeyFileStore, type KeyFileState } from '@/entities/key-file'
import {
  createInertDevices,
  createInstallation,
  createSettingsState,
} from '@/testing/settings/installation'
import SettingsTab from '../SettingsTab.vue'

const NO_IDENTITY = 'Your identity lives on this computer'
const NO_KEYCHAIN = 'This computer has no system keychain'

const mounted: VueWrapper[] = []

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
  vi.unstubAllGlobals()
  while (mounted.length) mounted.pop()?.unmount()
})

const createCore = (mode: KeyFileState['mode']) => {
  let state: KeyFileState = {
    isInUse: true,
    mode,
    isChoiceNeeded: mode === 'unset',
    isLocked: false,
    warning: '',
  }
  return {
    getState: vi.fn(() => Promise.resolve(state)),
    choose: vi.fn((chosen: 'plaintext' | 'passphrase', _passphrase: string) => {
      state = { ...state, mode: chosen, isChoiceNeeded: false }
      return Promise.resolve(asValue(undefined))
    }),
    unlock: vi.fn(() => Promise.resolve(asValue(undefined))),
  }
}

const openPage = async (core: ReturnType<typeof createCore>) => {
  const installation = createInstallation({
    identity: {
      keyFile: createKeyFileStore(core, () => undefined),
      identity: ref(undefined),
      writeMessage: vi.fn(),
      load: vi.fn(() => Promise.resolve()),
      watch: vi.fn(() => Promise.resolve()),
      create: vi.fn(() => Promise.resolve(asFailure('Not kept.'))),
      delete: vi.fn(() => Promise.resolve(asFailure('Not deleted.'))),
      recovery: {
        generateWords: vi.fn(() => Promise.resolve(asFailure('No words.'))),
        restore: vi.fn(() => Promise.resolve(asFailure('Not restored.'))),
        saveKit: vi.fn(() => Promise.resolve(asFailure('Not saved.'))),
        getWords: vi.fn(() => Promise.resolve(asFailure('No words.'))),
        confirmWords: vi.fn(() => Promise.resolve(asFailure('Not checked.'))),
      },
      devices: createInertDevices(),
      account: { isEnabled: ref(true), enable: vi.fn(() => Promise.resolve()) },
    },
  })
  const tab = mount(SettingsTab, {
    props: { state: createSettingsState(installation) },
    attachTo: document.body,
  })
  mounted.push(tab)
  await tab.get('button[aria-label="Identity and licenses"]').trigger('click')
  await flushPromises()
  return tab
}

const getCards = (tab: VueWrapper) => tab.findAll('section').map((card) => card.find('h3').text())

const press = async (tab: VueWrapper, text: string) => {
  const button = new DOMWrapper(tab.element.ownerDocument.body)
    .findAll('button')
    .find((one) => one.text() === text)
  if (!button) throw new Error(`the page has no button "${text}"`)
  await button.trigger('click')
  await flushPromises()
}

const type = async (tab: VueWrapper, label: string, text: string) => {
  const body = new DOMWrapper(tab.element.ownerDocument.body)
  const field = body
    .findAll('label')
    .find((one) => one.text() === label)
    ?.attributes('for')
  if (field === undefined) throw new Error(`the page has no field "${label}"`)
  await body.get(`#${field}`).setValue(text)
}

const getDialog = (tab: VueWrapper) =>
  new DOMWrapper(tab.element.ownerDocument.body).find('[role="dialog"]')

describe('where the keys are kept before it is chosen', () => {
  it('shows only the card that asks it, with the two ways', async () => {
    const tab = await openPage(createCore('unset'))

    expect(getCards(tab)).toStrictEqual(['Where keys are kept'])
    expect(tab.text()).toContain(NO_KEYCHAIN)
    expect(tab.text()).not.toContain(NO_IDENTITY)
    expect(tab.findAll('button').map((one) => one.text())).toEqual(
      expect.arrayContaining(['Keep in a plain file', 'Protect with a passphrase']),
    )
    expect(getDialog(tab).exists()).toBe(false)
  })

  it('keeps the keys in a plain file at once, then shows the identity and nothing about the keys', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Keep in a plain file')

    expect(core.choose).toHaveBeenCalledWith('plaintext', '')
    expect(getDialog(tab).exists()).toBe(false)
    expect(tab.text()).not.toContain(NO_KEYCHAIN)
    expect(tab.text()).toContain(NO_IDENTITY)
    expect(getCards(tab)).not.toContain('Where keys are kept')
  })

  it('asks the passphrase in a dialog and keeps a repeated passphrase', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Protect with a passphrase')

    const dialog = getDialog(tab)
    expect(dialog.text()).toContain('asks for the passphrase once each time it starts')
    expect(dialog.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await type(tab, 'Passphrase', 'moon river')
    await type(tab, 'Repeat the passphrase', 'moon')
    expect(dialog.get('[role="alert"]').text()).toBe('The two passphrases are not the same.')
    await type(tab, 'Repeat the passphrase', 'moon river')
    await dialog.trigger('submit')
    await flushPromises()

    expect(core.choose).toHaveBeenCalledWith('passphrase', 'moon river')
    expect(getDialog(tab).exists()).toBe(false)
    expect(tab.text()).toContain(NO_IDENTITY)
    expect(getCards(tab)).not.toContain('Where keys are kept')
  })

  it('closes the passphrase dialog on Cancel, sends nothing and keeps the card', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Protect with a passphrase')
    await press(tab, 'Cancel')

    expect(core.choose).not.toHaveBeenCalled()
    expect(getDialog(tab).exists()).toBe(false)
    expect(getCards(tab)).toStrictEqual(['Where keys are kept'])
  })
})

describe('where the keys are kept once it is chosen', () => {
  it('shows the identity and nothing about the keys', async () => {
    const tab = await openPage(createCore('passphrase'))

    expect(tab.text()).toContain(NO_IDENTITY)
    expect(tab.text()).not.toContain(NO_KEYCHAIN)
    expect(getCards(tab)).not.toContain('Where keys are kept')
  })
})

describe('the page while it reads how the keys are kept', () => {
  it('shows only the loading line until the state of the keys is read', async () => {
    const core = createCore('unset')
    let answer: (state: KeyFileState) => void = () => undefined
    core.getState.mockImplementationOnce(
      () =>
        new Promise<KeyFileState>((resolve) => {
          answer = resolve
        }),
    )
    const tab = await openPage(core)

    expect(tab.get('[role="status"]').text()).toBe('Loading…')
    expect(getCards(tab)).toStrictEqual([])

    answer({ isInUse: true, mode: 'unset', isChoiceNeeded: true, isLocked: false, warning: '' })
    await flushPromises()

    expect(tab.find('[role="status"]').exists()).toBe(false)
    expect(getCards(tab)).toStrictEqual(['Where keys are kept'])
  })

  it('shows the page when how the keys are kept cannot be read', async () => {
    const core = createCore('unset')
    core.getState.mockImplementationOnce(() => Promise.reject(new Error('down')))
    const tab = await openPage(core)

    expect(tab.find('[role="status"]').exists()).toBe(false)
    expect(tab.text()).toContain(NO_IDENTITY)
  })
})
