/**
 * Where the keys are kept, on the page "Identity and licenses" of a computer without a system keychain:
 * before the way is chosen a card above the identity asks it, and once it is chosen the row under the
 * identity says it. The key file store and the page are real; the core is replaced by its calls.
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
      create: vi.fn(() => Promise.resolve(asFailure('Not kept.'))),
      delete: vi.fn(() => Promise.resolve(asFailure('Not deleted.'))),
      recovery: {
        generateWords: vi.fn(() => Promise.resolve(asFailure('No words.'))),
        restore: vi.fn(() => Promise.resolve(asFailure('Not restored.'))),
        saveKit: vi.fn(() => Promise.resolve(asFailure('Not saved.'))),
      },
      devices: createInertDevices(),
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

const getCards = (tab: VueWrapper) =>
  tab.findAll('section').map((card) => card.find('h3').text())

const press = async (tab: VueWrapper, text: string) => {
  const button = new DOMWrapper(tab.element.ownerDocument.body)
    .findAll('button')
    .find((one) => one.text() === text)
  if (!button) throw new Error(`the page has no button "${text}"`)
  await button.trigger('click')
  await flushPromises()
}

const type = async (tab: VueWrapper, label: string, text: string) => {
  const field = tab
    .findAll('label')
    .find((one) => one.text() === label)
    ?.attributes('for')
  if (field === undefined) throw new Error(`the page has no field "${label}"`)
  await tab.get(`#${field}`).setValue(text)
}

describe('where the keys are kept before it is chosen', () => {
  it('asks it in the first card, above the identity, with the two ways', async () => {
    const tab = await openPage(createCore('unset'))

    expect(getCards(tab).slice(0, 2)).toStrictEqual(['Where keys are kept', 'Identity'])
    expect(tab.text()).toContain(NO_KEYCHAIN)
    expect(tab.text()).toContain(NO_IDENTITY)
    expect(tab.findAll('button').map((one) => one.text())).toEqual(
      expect.arrayContaining(['Keep in a plain file', 'Protect with a passphrase']),
    )
    expect(tab.find('[role="dialog"]').exists()).toBe(false)
  })

  it('keeps the keys in a plain file and then shows the row under the identity', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Keep in a plain file')

    expect(core.choose).toHaveBeenCalledWith('plaintext', '')
    expect(tab.text()).not.toContain(NO_KEYCHAIN)
    expect(getCards(tab).slice(0, 2)).toStrictEqual(['Identity', 'Where keys are kept'])
    expect(tab.text()).toContain('In a plain file.')
  })

  it('opens the passphrase fields, says when the passphrase is asked and keeps the repeated one', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Protect with a passphrase')

    expect(tab.text()).toContain('asks for the passphrase once each time it starts')
    await type(tab, 'Passphrase', 'moon river')
    await type(tab, 'Repeat the passphrase', 'moon')
    expect(tab.get('[role="alert"]').text()).toBe('The two passphrases are not the same.')
    await type(tab, 'Repeat the passphrase', 'moon river')
    await tab.get('form').trigger('submit')
    await flushPromises()

    expect(core.choose).toHaveBeenCalledWith('passphrase', 'moon river')
    expect(getCards(tab).slice(0, 2)).toStrictEqual(['Identity', 'Where keys are kept'])
    expect(tab.text()).toContain('In a file protected by your passphrase.')
  })

  it('goes back to the two ways on Cancel and sends nothing', async () => {
    const core = createCore('unset')
    const tab = await openPage(core)

    await press(tab, 'Protect with a passphrase')
    await press(tab, 'Cancel')

    expect(core.choose).not.toHaveBeenCalled()
    expect(tab.text()).toContain('Keep in a plain file')
  })
})

describe('where the keys are kept once it is chosen', () => {
  it('shows the row under the identity with Change and no card above it', async () => {
    const tab = await openPage(createCore('passphrase'))

    expect(getCards(tab).slice(0, 2)).toStrictEqual(['Identity', 'Where keys are kept'])
    expect(tab.text()).not.toContain(NO_KEYCHAIN)
    expect(tab.findAll('button').some((one) => one.text().includes('Change'))).toBe(true)
  })
})
