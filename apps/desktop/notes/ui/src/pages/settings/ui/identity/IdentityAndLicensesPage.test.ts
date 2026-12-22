/**
 * The page "Identity and licenses" inside the settings tab: a person sets up an identity in a dialog
 * of two steps (twelve words, then three of them to check), restores it from words or sheets in a
 * dialog, saves a recovery kit as a PDF and deletes it from this device. The core is replaced by the calls of the installation; the page, its model and the settings tab are real.
 *
 * Every value here is invented.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref, type Ref } from 'vue'
import { DOMWrapper, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { asFailure, asValue, type Result } from '@numen/result'
import { QrScanner } from '@numen/ui'
import type { AccountPlugin, IdentityInfo, WordAnswer } from '@/entities/identity'
import type { LicenseInfo } from '@/entities/license'
import {
  createInertDevices,
  createInertKeyFile,
  createInstallation,
  createSettingsState,
} from '@/testing/settings/installation'
import SettingsTab from '../SettingsTab.vue'
import { WORDS as words } from '../../words'

const NO_IDENTITY = 'Your identity lives on this computer'

const RECOVERY_WORDS = [
  'legal',
  'winner',
  'thank',
  'year',
  'wave',
  'sausage',
  'worth',
  'useful',
  'exact',
  'glove',
  'honey',
  'yellow',
]

const IDENTITY: IdentityInfo = {
  accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
  deviceName: 'Laptop',
  deviceAddedAt: '2026-11-22T12:00:00Z',
  isRevoked: false,
  keyEpoch: 0,
  isBackedUp: true,
}

const SYNC: LicenseInfo = {
  id: 'numen.sync',
  title: 'Numen Sync',
  contributors: [],
  providers: [],
  status: 'inactive',
  isActive: false,
  hasKey: false,
  keyHint: '',
  activeProvider: '',
  instanceName: '',
  expiresUnixMs: 0,
  verifiedUnixMs: 0,
}

const createSheetWords = (sheet: number): string[] =>
  Array.from({ length: 33 }, (_, index) => `s${sheet}w${index + 1}`)

type KitProof = { words: readonly string[] } | { sheets: readonly (readonly string[])[] }
type Sheets = readonly (readonly string[])[]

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
  vi.useRealTimers()
  vi.unstubAllGlobals()
  while (mounted.length) mounted.pop()?.unmount()
  Reflect.deleteProperty(navigator, 'mediaDevices')
})

const useCamera = (devices: readonly MediaDeviceInfo[], cause: string) => {
  const getUserMedia = vi.fn(() => Promise.reject(new DOMException('no camera', cause)))
  const enumerateDevices = vi.fn(() => Promise.resolve(devices))
  Object.defineProperty(navigator, 'mediaDevices', {
    value: Object.assign(new EventTarget(), { getUserMedia, enumerateDevices }),
    configurable: true,
  })
}

const CAMERA = { kind: 'videoinput', deviceId: 'cam', groupId: 'g', label: '' } as MediaDeviceInfo

const createPage = async (
  initial: IdentityInfo | undefined = undefined,
  create: (words: readonly string[]) => Promise<Result<IdentityInfo, string>> = () =>
    Promise.resolve(asValue(IDENTITY)),
  kitAnswers: {
    saveKit?: Result<boolean, string>
    restoreFromKit?: Result<IdentityInfo, string>
  } = {},
  account: AccountPlugin = { isEnabled: ref(true), enable: vi.fn(() => Promise.resolve()) },
  isRestoreWaiting: Ref<boolean> = ref(false),
) => {
  const identity: Ref<IdentityInfo | undefined> = ref(initial)
  const calls = {
    load: vi.fn(() => Promise.resolve()),
    generateWords: vi.fn(() => Promise.resolve(asValue<readonly string[]>(RECOVERY_WORDS))),
    create: vi.fn(async (given: readonly string[]) => {
      const answer = await create(given)
      if (answer.ok) identity.value = IDENTITY
      return answer
    }),
    restore: vi.fn(async (given: readonly string[]) => {
      const answer = await create(given)
      if (answer.ok) identity.value = IDENTITY
      return answer
    }),
    delete: vi.fn(() => {
      identity.value = undefined
      return Promise.resolve(asValue<void>(undefined))
    }),
  }
  const kitCalls = {
    saveKit: vi.fn((_proof?: KitProof) => Promise.resolve(kitAnswers.saveKit ?? asValue(true))),
    restoreFromKit: vi.fn((_sheets: Sheets) => {
      const answer = kitAnswers.restoreFromKit ?? asValue(IDENTITY)
      if (answer.ok) identity.value = answer.value
      return Promise.resolve(answer)
    }),
  }
  const backupCalls = {
    getWords: vi.fn(() => Promise.resolve(asValue<readonly string[]>(RECOVERY_WORDS))),
    confirmWords: vi.fn((_answers: readonly WordAnswer[]) => {
      if (identity.value !== undefined) identity.value = { ...identity.value, isBackedUp: true }
      return Promise.resolve(asValue<void>(undefined))
    }),
  }
  const installation = createInstallation({
    licenses: {
      list: ref([SYNC]),
      load: vi.fn(() => Promise.resolve()),
      watch: vi.fn(() => Promise.resolve()),
      activate: vi.fn(() => Promise.resolve(asFailure('Not activated.'))),
      deactivate: vi.fn(() => Promise.resolve(asFailure('Not deactivated.'))),
    },
    identity: {
      identity,
      writeMessage: vi.fn(),
      load: calls.load,
      watch: vi.fn(() => Promise.resolve()),
      create: calls.create,
      delete: calls.delete,
      recovery: {
        generateWords: calls.generateWords,
        restore: (proof: KitProof) =>
          'words' in proof ? calls.restore(proof.words) : kitCalls.restoreFromKit(proof.sheets),
        saveKit: kitCalls.saveKit,
        getWords: backupCalls.getWords,
        confirmWords: backupCalls.confirmWords,
      },
      devices: createInertDevices(),
      keyFile: createInertKeyFile(),
      account,
      isRestoreWaiting,
    },
  })
  const state = createSettingsState(installation, { initialSearchQuery: ref('') })
  const tab = mount(SettingsTab, {
    props: { state },
    attachTo: document.body,
  })
  mounted.push(tab)
  await tab.get('button[aria-label="Identity and licenses"]').trigger('click')
  await flushPromises()
  return { tab, state, identity, ...calls, ...kitCalls, ...backupCalls }
}

type Page = Awaited<ReturnType<typeof createPage>>['tab']

const getBody = (tab: Page) => new DOMWrapper(tab.element.ownerDocument.body)

const hasDialog = (tab: Page): boolean => getBody(tab).find('[role="dialog"]').exists()

const findButton = (tab: Page, text: string) =>
  getBody(tab)
    .findAll('button')
    .find((one) => one.text() === text)

const press = async (tab: Page, text: string) => {
  const button = findButton(tab, text)
  if (!button) throw new Error(`the page has no button "${text}"`)
  await button.trigger('click')
  await flushPromises()
}

const chooseRestore = async (tab: Page, detail: string) => {
  const item = getBody(tab)
    .findAll('[role=menuitem]')
    .find((one) => one.text().includes(detail))
  if (!item) throw new Error(`the Restore menu has no item "${detail}"`)
  await item.trigger('click')
  await flushPromises()
}

const pressRestore = async (tab: Page, detail: string) => {
  await press(tab, 'Restore')
  await chooseRestore(tab, detail)
}

const getShownWords = (tab: Page): string[] =>
  getBody(tab)
    .findAll('ol[aria-label="Recovery words"] li')
    .map((one) => one.text())

const getConfirmInputs = (tab: Page) => getBody(tab).findAll('label.word-check input')

const getDialog = (tab: Page) => getBody(tab).get('[role="dialog"]')

const getMarkup = (html: string): string => html.replace(/ data-v-\w+=""/g, '')

const getProofField = (tab: Page) =>
  getDialog(tab).get('textarea[aria-label="Recovery words or sheets"]')

const getNote = (tab: Page) => getDialog(tab).get('.proof-field__note')

const getSubmit = (tab: Page) => getDialog(tab).get('button[type="submit"]')

const enterProof = async (tab: Page, text: string) => {
  await getProofField(tab).setValue(text)
  await flushPromises()
}

const submitRestore = async (tab: Page) => {
  await getSubmit(tab).trigger('click')
  await flushPromises()
}

const getPosition = (input: { element: Element }): number =>
  Number(
    /^Word (\d+)$/.exec(
      (input.element as HTMLInputElement).labels?.[0]?.textContent?.trim() ?? '',
    )?.[1],
  )

const startSetup = async (tab: Page) => {
  await press(tab, 'Create identity')
  await press(tab, 'I wrote the words down')
}

const fillConfirmations = async (tab: Page, mistake?: { word: string }) => {
  const inputs = getConfirmInputs(tab)
  for (const [index, input] of inputs.entries()) {
    const word = RECOVERY_WORDS[getPosition(input) - 1] ?? ''
    await input.setValue(index === 0 && mistake ? mistake.word : word)
  }
}

describe('the page "Identity and licenses"', () => {
  it('opens from the settings list and keeps the license cards on the same page', async () => {
    const { tab } = await createPage()
    expect(tab.get('[aria-current="page"]').text()).toBe(words.identityAndLicenses)
    expect(tab.text()).toContain('Numen Sync')
  })

  it('loads the identity of this device when it opens', async () => {
    const { load } = await createPage()
    expect(load).toHaveBeenCalled()
  })

  it('offers to create or restore an identity when the device has none', async () => {
    const { tab } = await createPage()
    expect(tab.text()).toContain(NO_IDENTITY)
    expect(findButton(tab, 'Create identity')).toBeDefined()
    expect(findButton(tab, 'Restore')).toBeDefined()
    expect(tab.text()).not.toContain('Identity fingerprint')
  })

  it('shows the join by a QR code in the header with restore and create, and create keeps its text', async () => {
    const { tab } = await createPage()
    const header = findButton(tab, 'Use existing')?.element.parentElement
    expect(header?.contains(findButton(tab, 'Restore')?.element ?? null)).toBe(true)
    expect(header?.contains(findButton(tab, 'Create identity')?.element ?? null)).toBe(true)
  })

  it('opens the join dialog from the header', async () => {
    const { tab } = await createPage()
    await press(tab, 'Use existing')
    expect(getDialog(tab).text()).toContain('Use existing')
  })

  it('says in Use existing that no camera is found and shows the link field only after Paste link', async () => {
    vi.useFakeTimers()
    useCamera([], 'NotFoundError')
    const { tab } = await createPage()
    await press(tab, 'Use existing')
    await vi.advanceTimersByTimeAsync(3100)
    expect(getDialog(tab).get('[role="alert"]').text()).toBe('No camera found.')
    expect(getDialog(tab).findAll('input')).toHaveLength(0)
    expect(
      getDialog(tab)
        .findAll('button')
        .map((one) => one.attributes('aria-label') ?? one.text()),
    ).toStrictEqual(['Close', 'Paste link'])
    await press(tab, 'Paste link')
    expect(getDialog(tab).get('input').attributes('aria-label')).toBe('Link from the other device')
  })

  it('says in Use existing that the camera is not allowed and shows no link field', async () => {
    useCamera([CAMERA], 'NotAllowedError')
    const { tab } = await createPage()
    await press(tab, 'Use existing')
    await vi.waitFor(() =>
      expect(getDialog(tab).find('[role="alert"]').text()).toBe('The camera is not allowed.'),
    )
    expect(getDialog(tab).findAll('input')).toHaveLength(0)
  })

  it('shows the identity fingerprint and the linked device when the device has an identity', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-22T12:00:00Z'))
    const { tab } = await createPage(IDENTITY)
    expect(tab.text()).toContain('Identity fingerprint')
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
    expect(tab.text()).toContain('Laptop')
    expect(tab.text()).toContain('This device')
    expect(tab.text()).toContain('Linked 22 November')
    expect(tab.text().match(/22 November/g)).toHaveLength(1)
    expect(tab.text()).not.toContain('Created')
    expect(tab.text()).toContain('Devices')
    expect(tab.text()).not.toMatch(/\d+ devices?/)
    expect(tab.html()).toContain(IDENTITY.deviceFingerprint)
    expect(findButton(tab, 'Create identity')).toBeUndefined()
  })

  it('keeps Link a new device off with the reason as its tooltip while Numen Account is off', async () => {
    const account = { isEnabled: ref(false), enable: vi.fn(() => Promise.resolve()) }
    const { tab } = await createPage(IDENTITY, undefined, {}, account)
    const link = findButton(tab, 'Link a new device')
    expect(link?.attributes('aria-disabled')).toBe('true')
    expect(tab.text()).not.toContain('Needs Numen Account')
    await link?.trigger('mouseenter')
    expect(getBody(tab).get('[role="tooltip"]').text()).toBe(
      'Turn on the Numen Account plugin to link a device.',
    )
    await press(tab, 'Link a new device')
    expect(hasDialog(tab)).toBe(false)
    account.isEnabled.value = true
    await flushPromises()
    expect(findButton(tab, 'Link a new device')?.attributes('aria-disabled')).toBeUndefined()
    await press(tab, 'Link a new device')
    expect(getDialog(tab).text()).toContain('Link a device')
  })

  it('keeps Use existing off with the reason as its tooltip while Numen Account is off', async () => {
    const account = { isEnabled: ref(false), enable: vi.fn(() => Promise.resolve()) }
    const { tab } = await createPage(undefined, undefined, {}, account)
    const join = findButton(tab, 'Use existing')
    expect(join?.attributes('aria-disabled')).toBe('true')
    await join?.trigger('mouseenter')
    expect(getBody(tab).get('[role="tooltip"]').text()).toBe(
      'Turn on the Numen Account plugin to link a device.',
    )
    await press(tab, 'Use existing')
    expect(hasDialog(tab)).toBe(false)
  })

  it('shows the twelve numbered recovery words alone in the first step', async () => {
    const { tab, generateWords } = await createPage()
    await press(tab, 'Create identity')
    expect(generateWords).toHaveBeenCalledOnce()
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
    expect(getDialog(tab).text()).toContain('Write the 12 words down in order.')
    expect(getDialog(tab).text()).not.toContain('We show them once.')
    expect(getDialog(tab).text()).toContain('Neither Numen nor support can recover these words')
    expect(getConfirmInputs(tab)).toHaveLength(0)
    expect(findButton(tab, 'Cancel')).toBeDefined()
  })

  it('asks for three labelled words in the second step and shows no word', async () => {
    const { tab } = await createPage()
    await startSetup(tab)
    const positions = getConfirmInputs(tab).map(getPosition)
    expect(positions).toHaveLength(3)
    expect(new Set(positions).size).toBe(3)
    expect(positions.every((position) => position >= 1 && position <= 12)).toBe(true)
    expect(getDialog(tab).get('h2').text()).toBe('Check the words')
    expect(getDialog(tab).text()).toContain('from your record.')
    expect(getShownWords(tab)).toStrictEqual([])
  })

  it('keeps the identity once the three words are right and shows no word again', async () => {
    const { tab, create } = await createPage()
    await startSetup(tab)
    await fillConfirmations(tab)
    await press(tab, 'Continue')
    expect(create).toHaveBeenCalledExactlyOnceWith(RECOVERY_WORDS)
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
    expect(getBody(tab).find('ol[aria-label="Recovery words"]').exists()).toBe(false)
    expect(getConfirmInputs(tab)).toHaveLength(0)
    expect(hasDialog(tab)).toBe(false)
    for (const word of RECOVERY_WORDS) expect(getBody(tab).text()).not.toContain(word)
  })

  it('does not continue until all three words are typed', async () => {
    const { tab, create } = await createPage()
    await startSetup(tab)
    await getConfirmInputs(tab)[0]?.setValue('legal')
    const next = findButton(tab, 'Continue')
    expect(next?.attributes('disabled')).toBeDefined()
    expect(create).not.toHaveBeenCalled()
  })

  it('calls nothing and says the words are not valid when a confirmed word is wrong', async () => {
    const { tab, create } = await createPage()
    await startSetup(tab)
    await fillConfirmations(tab, { word: 'zoo' })
    await press(tab, 'Continue')
    expect(create).not.toHaveBeenCalled()
    const alert = getDialog(tab).get('[role="alert"]')
    expect(alert.text()).toBe('Some words are not valid.')
    expect(tab.text()).toContain(NO_IDENTITY)
    const inputs = getConfirmInputs(tab)
    expect(inputs.map((input) => input.attributes('aria-invalid'))).toStrictEqual([
      'true',
      undefined,
      undefined,
    ])
    const lastInput = inputs.at(-1)?.element
    const back = findButton(tab, 'Back')?.element
    if (!lastInput || !back) throw new Error('the check has no inputs or no Back')
    expect(
      lastInput.compareDocumentPosition(alert.element) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      alert.element.compareDocumentPosition(back) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
  })

  it('clears the mark of a wrong word once the person types it again', async () => {
    const { tab } = await createPage()
    await startSetup(tab)
    await fillConfirmations(tab, { word: 'zoo' })
    await press(tab, 'Continue')
    const first = getConfirmInputs(tab)[0]
    if (!first) throw new Error('the check has no input')
    await first.setValue(RECOVERY_WORDS[getPosition(first) - 1] ?? '')
    expect(getConfirmInputs(tab)[0]?.attributes('aria-invalid')).toBeUndefined()
  })

  it('goes back to the words from the second step and drops the problem', async () => {
    const { tab } = await createPage()
    await startSetup(tab)
    await fillConfirmations(tab, { word: 'zoo' })
    await press(tab, 'Continue')
    await press(tab, 'Back')
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
    expect(getDialog(tab).find('[role="alert"]').exists()).toBe(false)
  })

  it('drops the words from the page when the person cancels the first step', async () => {
    const { tab, create } = await createPage()
    await press(tab, 'Create identity')
    await press(tab, 'Cancel')
    expect(create).not.toHaveBeenCalled()
    for (const word of RECOVERY_WORDS) expect(getBody(tab).text()).not.toContain(word)
    expect(findButton(tab, 'Create identity')).toBeDefined()
  })

  it('drops the words from the page when the person presses Escape in the second step', async () => {
    const { tab, create } = await createPage()
    await startSetup(tab)
    await getDialog(tab).trigger('keydown.esc')
    expect(create).not.toHaveBeenCalled()
    expect(hasDialog(tab)).toBe(false)
    expect(findButton(tab, 'Create identity')).toBeDefined()
  })

  it('copies the twelve words in the form the restore field reads', async () => {
    const writeText = vi.fn((_text: string) => Promise.resolve())
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const { tab, restore } = await createPage()
    await press(tab, 'Create identity')
    await press(tab, 'Copy')
    expect(writeText).toHaveBeenCalledOnce()
    expect(findButton(tab, 'Copied')).toBeDefined()
    await press(tab, 'Cancel')
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, writeText.mock.calls[0]?.[0] ?? '')
    await submitRestore(tab)
    expect(restore).toHaveBeenCalledExactlyOnceWith(RECOVERY_WORDS)
  })

  it('asks for new words each time a setup starts', async () => {
    const { tab, generateWords } = await createPage()
    await press(tab, 'Create identity')
    await press(tab, 'Cancel')
    await press(tab, 'Create identity')
    expect(generateWords).toHaveBeenCalledTimes(2)
  })

  it('restores from words in a dialog with one field, a line of help and a button that waits', async () => {
    const { tab } = await createPage()
    await pressRestore(tab, 'Type the 12 words')
    expect(getDialog(tab).get('h2').text()).toBe('Recovery words')
    expect(getDialog(tab).findAll('textarea')).toHaveLength(1)
    expect(getDialog(tab).findAll('input')).toHaveLength(0)
    expect(getDialog(tab).text()).toContain('Enter your 12 recovery words.')
    expect(getSubmit(tab).text()).toBe('Restore')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    expect(getNote(tab).text()).toBe('No words entered yet')
  })

  it('counts the words while they are typed and restores when the 12th is in', async () => {
    const { tab, restore } = await createPage()
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, RECOVERY_WORDS.slice(0, 5).join(' '))
    expect(getNote(tab).text()).toBe('5 of 12 words')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    await enterProof(tab, RECOVERY_WORDS.join(' '))
    expect(getNote(tab).text()).toBe('12 words recognized')
    expect(getSubmit(tab).attributes('disabled')).toBeUndefined()
    expect(restore).not.toHaveBeenCalled()
  })

  it('restores from the 12 words in any case and spacing and shows the identity', async () => {
    const { tab, create, restore } = await createPage()
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, `  ${RECOVERY_WORDS.join('  ').toUpperCase()}\n`)
    await submitRestore(tab)
    expect(restore).toHaveBeenCalledExactlyOnceWith(RECOVERY_WORDS)
    expect(create).not.toHaveBeenCalled()
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
    expect(hasDialog(tab)).toBe(false)
  })

  it('shows "Restoring…" until the core has the identity', async () => {
    let finish: (answer: Result<IdentityInfo, string>) => void = () => undefined
    const { tab, identity } = await createPage(
      undefined,
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, RECOVERY_WORDS.join(' '))

    await submitRestore(tab)

    expect(getSubmit(tab).text()).toBe('Restoring…')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    expect(getProofField(tab).attributes('disabled')).toBeDefined()
    expect(identity.value).toBeUndefined()
    finish(asValue(IDENTITY))
    await flushPromises()
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
  })

  it('says a waiting restore needs Numen Account while it is off and turns it on', async () => {
    const account = { isEnabled: ref(false), enable: vi.fn(() => Promise.resolve()) }
    const { tab } = await createPage(undefined, undefined, {}, account, ref(true))

    expect(getBody(tab).text()).toContain('Restoring needs Numen Account')
    await press(tab, 'Enable Numen Account')
    expect(account.enable).toHaveBeenCalledOnce()
  })

  it('says nothing about Numen Account while a restore waits and the plugin is on', async () => {
    const { tab } = await createPage(undefined, undefined, {}, undefined, ref(true))

    expect(getBody(tab).text()).not.toContain('Restoring needs Numen Account')
  })

  it('returns the focus to Restore when the restore dialog is cancelled', async () => {
    const { tab } = await createPage()
    const opener = findButton(tab, 'Restore')
    ;(opener?.element as HTMLElement).focus()
    await pressRestore(tab, 'Type the 12 words')
    expect(document.activeElement).not.toBe(opener?.element)
    await press(tab, 'Cancel')
    expect(document.activeElement).toBe(opener?.element)
  })

  it('refuses 12 words followed by an extra one and does not call the core', async () => {
    const { tab, restore } = await createPage()
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, `${RECOVERY_WORDS.join(' ')} extra`)
    expect(getNote(tab).text()).toContain('13 words')
    expect(getNote(tab).attributes('role')).toBe('alert')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    await submitRestore(tab)
    expect(restore).not.toHaveBeenCalled()
  })

  it('says under the field that the words are not valid when the core refuses them', async () => {
    const { tab, identity } = await createPage(undefined, () =>
      Promise.resolve(asFailure('Some words are not valid.')),
    )
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, 'abandon '.repeat(12))
    await submitRestore(tab)
    const alert = getDialog(tab).get('[role="alert"]')
    expect(alert.text()).toBe('Some words are not valid.')
    expect(
      getProofField(tab).element.compareDocumentPosition(alert.element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      alert.element.compareDocumentPosition(getSubmit(tab).element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(identity.value).toBeUndefined()
    expect(tab.text()).toContain(NO_IDENTITY)
    await enterProof(tab, 'abandon '.repeat(11))
    expect(getNote(tab).text()).toBe('11 of 12 words')
  })

  it('closes the restore dialog on Cancel and drops what was entered', async () => {
    const { tab, restore } = await createPage()
    await pressRestore(tab, 'Type the 12 words')
    await enterProof(tab, RECOVERY_WORDS.join(' '))
    await press(tab, 'Cancel')
    expect(hasDialog(tab)).toBe(false)
    expect(restore).not.toHaveBeenCalled()
    await pressRestore(tab, 'Type the 12 words')
    expect((getProofField(tab).element as HTMLTextAreaElement).value).toBe('')
  })

  it('warns that the identity cannot be restored without the words before it deletes', async () => {
    const { tab, delete: remove } = await createPage(IDENTITY)
    await press(tab, 'Delete identity')
    await nextTick()
    const dialog = document.body.querySelector('[role="alertdialog"]')
    expect(dialog?.textContent).toContain('Without them this identity cannot be restored.')
    expect(remove).not.toHaveBeenCalled()
  })

  it('keeps the identity when the person cancels the delete', async () => {
    const { tab, delete: remove } = await createPage(IDENTITY)
    await press(tab, 'Delete identity')
    const cancel = Array.from(
      document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button'),
    ).find((one) => one.textContent?.trim() === 'Cancel')
    cancel?.click()
    await flushPromises()
    expect(remove).not.toHaveBeenCalled()
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
  })

  it('deletes the identity once the person confirms', async () => {
    const { tab, delete: remove } = await createPage(IDENTITY)
    await press(tab, 'Delete identity')
    const confirm = Array.from(
      document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button'),
    ).find((one) => one.textContent?.trim() === 'Delete')
    confirm?.click()
    await flushPromises()
    expect(remove).toHaveBeenCalledOnce()
    expect(tab.text()).toContain(NO_IDENTITY)
  })
})

const SHEET_ONE = createSheetWords(1)
const SHEET_THREE = createSheetWords(3)

const getDownload = (tab: Page) =>
  tab.findAll('button').find((one) => one.attributes('aria-label') === 'Download recovery kit')

const pressDownload = async (tab: Page) => {
  const button = getDownload(tab)
  if (!button) throw new Error('the page has no button "Download recovery kit"')
  await button.trigger('click')
  await flushPromises()
}

const readToasts = (): string[] =>
  [...document.body.querySelectorAll('[role="status"]')]
    .map((one) => one.textContent?.trim() ?? '')
    .filter((text) => text !== '')

const keepNewIdentity = async (tab: Page) => {
  await startSetup(tab)
  await fillConfirmations(tab)
  await press(tab, 'Continue')
}

describe('the recovery kit on the page "Identity and licenses"', () => {
  it('is one row of the identity card with a button that downloads a PDF', async () => {
    const { tab } = await createPage(IDENTITY)
    expect(tab.text()).toContain('Recovery kit')
    expect(tab.text()).toContain('Printed sheets to bring your identity back')
    expect(tab.text()).not.toContain('if you lose this computer')
    expect(tab.find('button[aria-label="Download recovery kit"]').exists()).toBe(true)
    expect(hasDialog(tab)).toBe(false)
    await tab.get('[aria-label="About Recovery kit"]').trigger('click')
    expect(getBody(tab).text()).toContain(
      'Printed sheets to bring your identity back if you lose this computer. Any two of the three restore it.',
    )
    expect(getDialog(tab).attributes('aria-label')).toBe('About Recovery kit')
    await getDialog(tab).trigger('keydown', { key: 'Escape' })
    expect(hasDialog(tab)).toBe(false)
  })

  it('saves the kit for the words of the setup without asking again', async () => {
    const { tab, saveKit } = await createPage()
    await keepNewIdentity(tab)
    expect(saveKit).not.toHaveBeenCalled()
    await pressDownload(tab)
    expect(saveKit).toHaveBeenCalledExactlyOnceWith({ words: RECOVERY_WORDS })
    expect(hasDialog(tab)).toBe(false)
    expect(readToasts()).toStrictEqual(['Recovery kit saved'])
    expect(tab.text()).not.toContain('Recovery kit saved')
    for (const word of RECOVERY_WORDS) expect(getBody(tab).text()).not.toContain(word)
  })

  it('asks for the words again once the kit of the setup is saved', async () => {
    const { tab, saveKit } = await createPage()
    await keepNewIdentity(tab)
    await pressDownload(tab)
    await pressDownload(tab)
    expect(saveKit).toHaveBeenCalledOnce()
    expect(getDialog(tab).get('h2').text()).toBe('Download recovery kit')
  })

  it('keeps the words of the setup when the person closes the save dialog', async () => {
    const { tab, saveKit } = await createPage(undefined, undefined, { saveKit: asValue(false) })
    await keepNewIdentity(tab)
    await pressDownload(tab)
    await pressDownload(tab)
    expect(saveKit).toHaveBeenCalledTimes(2)
    expect(saveKit).toHaveBeenLastCalledWith({ words: RECOVERY_WORDS })
    expect(readToasts()).toStrictEqual([])
  })

  it('asks for the 12 words in a dialog and saves the kit for them', async () => {
    const { tab, saveKit } = await createPage(IDENTITY)
    await pressDownload(tab)
    expect(saveKit).not.toHaveBeenCalled()
    await enterProof(tab, RECOVERY_WORDS.join(' '))
    await submitRestore(tab)
    expect(saveKit).toHaveBeenCalledExactlyOnceWith({ words: RECOVERY_WORDS })
    expect(hasDialog(tab)).toBe(false)
    expect(readToasts()).toStrictEqual(['Recovery kit saved'])
  })

  it('saves the kit for two sheets of an earlier kit', async () => {
    const { tab, saveKit } = await createPage(IDENTITY)
    await pressDownload(tab)
    await enterProof(tab, `${SHEET_ONE.join(' ')}\n${SHEET_THREE.join('  ')}`)
    await submitRestore(tab)
    expect(saveKit).toHaveBeenCalledExactlyOnceWith({ sheets: [SHEET_ONE, SHEET_THREE] })
  })

  it('shows a refusal under the fields and keeps the dialog open', async () => {
    const { tab } = await createPage(IDENTITY, undefined, {
      saveKit: asFailure('The words belong to another identity.'),
    })
    await pressDownload(tab)
    await enterProof(tab, RECOVERY_WORDS.join(' '))
    await submitRestore(tab)
    expect(getDialog(tab).get('[role="alert"]').text()).toBe(
      'The words belong to another identity.',
    )
    expect(readToasts()).toStrictEqual([])
  })

  it('waits for a whole proof before it calls the core', async () => {
    const { tab, saveKit } = await createPage(IDENTITY)
    await pressDownload(tab)
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    await enterProof(tab, SHEET_ONE.join(' '))
    expect(getNote(tab).text()).toBe('Sheet 1 recognized, one more sheet needed')
    await submitRestore(tab)
    expect(saveKit).not.toHaveBeenCalled()
  })

  it('drops the typed words when the person cancels the dialog', async () => {
    const { tab, saveKit } = await createPage(IDENTITY)
    await pressDownload(tab)
    await enterProof(tab, RECOVERY_WORDS.join(' '))
    await press(tab, 'Cancel')
    expect(hasDialog(tab)).toBe(false)
    await pressDownload(tab)
    expect((getProofField(tab).element as HTMLTextAreaElement).value).toBe('')
    expect(saveKit).not.toHaveBeenCalled()
  })

  it('shows no sheet, no print button and no check of sheets', async () => {
    const { tab } = await createPage()
    await keepNewIdentity(tab)
    await pressDownload(tab)
    expect(getBody(tab).findAll('article')).toHaveLength(0)
    expect(findButton(tab, 'Print')).toBeUndefined()
    expect(findButton(tab, 'Check two sheets')).toBeUndefined()
    expect(findButton(tab, 'Skip for now')).toBeUndefined()
  })
})

describe('the restore from sheets on the page "Identity and licenses"', () => {
  const getSheetField = (tab: Page, number: 1 | 2) =>
    getDialog(tab).get(`textarea[aria-label="Sheet ${number}"]`)
  const getTypedNote = (tab: Page) => getDialog(tab).get('.typed-note')
  const typeSheets = async (tab: Page, first: string, second: string) => {
    await getSheetField(tab, 1).setValue(first)
    await getSheetField(tab, 2).setValue(second)
    await flushPromises()
  }
  const openSheets = async (tab: Page) => {
    await pressRestore(tab, 'Type the words of two sheets')
    await flushPromises()
  }

  it('offers one Restore button with the three ways as menu items, each its own dialog', async () => {
    const { tab } = await createPage()
    expect(findButton(tab, 'Restore from words')).toBeUndefined()
    expect(findButton(tab, 'Restore from sheets')).toBeUndefined()
    await press(tab, 'Restore')
    const items = getBody(tab)
      .findAll('[role=menuitem]')
      .map((one) => [one.get('.menu__text').text(), one.get('.menu__detail').text()])
    expect(items).toStrictEqual([
      ['Recovery words', 'Type the 12 words'],
      ['Recovery kit', 'Scan the QR codes of two sheets'],
      ['Recovery kit', 'Type the words of two sheets'],
    ])
    await chooseRestore(tab, 'Type the 12 words')
    expect(getDialog(tab).get('h2').text()).toBe('Recovery words')
    expect(getDialog(tab).findAll('.camera, video')).toHaveLength(0)
  })

  it('opens the typed sheets straight from the Restore menu', async () => {
    const { tab } = await createPage()
    await pressRestore(tab, 'Type the words of two sheets')
    expect(getDialog(tab).get('h2').text()).toBe('Recovery kit: type')
    expect(getDialog(tab).findAll('textarea')).toHaveLength(2)
  })

  it('says that no camera is found and stays on the scan of the sheets on a machine with no camera', async () => {
    vi.useFakeTimers()
    useCamera([], 'NotFoundError')
    const { tab } = await createPage()
    await pressRestore(tab, 'Scan the QR codes of two sheets')
    await vi.advanceTimersByTimeAsync(3100)
    expect(getDialog(tab).get('[role="alert"]').text()).toBe('No camera found.')
    expect(getDialog(tab).get('h2').text()).toBe('Recovery kit: scan')
    expect(getDialog(tab).findAll('textarea')).toHaveLength(0)
    expect(
      getDialog(tab)
        .findAll('button')
        .map((one) => one.attributes('aria-label') ?? one.text()),
    ).toStrictEqual(['Close'])
  })

  it('shows that no camera is found in the same frame in Use existing and in the scan of the sheets', async () => {
    vi.useFakeTimers()
    useCamera([], 'NotFoundError')
    const { tab } = await createPage()
    await press(tab, 'Use existing')
    await vi.advanceTimersByTimeAsync(3100)
    const frame = getDialog(tab).getComponent(QrScanner)
    const joinHtml = getMarkup(frame.html())
    expect(frame.get('[role="alert"]').text()).toBe('No camera found.')
    await getBody(tab).get('[data-slot="dialog-backdrop"]').trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(hasDialog(tab)).toBe(false)

    await pressRestore(tab, 'Scan the QR codes of two sheets')
    await vi.advanceTimersByTimeAsync(3100)
    expect(getMarkup(getDialog(tab).getComponent(QrScanner).html())).toBe(joinHtml)
  })

  it('opens the camera in the scan of the sheets when the machine shows it on a later try', async () => {
    vi.useFakeTimers()
    const getUserMedia = vi
      .fn()
      .mockRejectedValueOnce(new DOMException('no camera', 'NotFoundError'))
      .mockRejectedValueOnce(new DOMException('no camera', 'NotFoundError'))
      .mockResolvedValue({ getTracks: () => [], getVideoTracks: () => [] })
    Object.defineProperty(navigator, 'mediaDevices', {
      value: Object.assign(new EventTarget(), {
        getUserMedia,
        enumerateDevices: () => Promise.resolve([]),
      }),
      configurable: true,
    })
    const { tab } = await createPage()
    await pressRestore(tab, 'Scan the QR codes of two sheets')
    await vi.advanceTimersByTimeAsync(1600)
    expect(getDialog(tab).find('[role="alert"]').exists()).toBe(false)
    expect(getDialog(tab).find('[aria-label="Starting the camera"]').exists()).toBe(false)
  })

  it('says that the camera is not allowed and stays on the scan of the sheets', async () => {
    useCamera([CAMERA], 'NotAllowedError')
    const { tab } = await createPage()
    await pressRestore(tab, 'Scan the QR codes of two sheets')
    await vi.waitFor(() => expect(getDialog(tab).find('[role="alert"]').exists()).toBe(true))
    expect(getDialog(tab).get('[role="alert"]').text()).toBe('The camera is not allowed.')
    expect(getDialog(tab).get('h2').text()).toBe('Recovery kit: scan')
    expect(getDialog(tab).findAll('textarea')).toHaveLength(0)
  })

  it('sends the two typed sheets', async () => {
    const { tab, restoreFromKit, restore } = await createPage()
    await openSheets(tab)
    expect(getDialog(tab).get('h2').text()).toBe('Recovery kit: type')
    expect(getDialog(tab).findAll('textarea')).toHaveLength(2)
    await typeSheets(tab, SHEET_THREE.join(' '), '')
    expect(getTypedNote(tab).text()).toBe('Sheet 1 recognized, one more sheet needed')
    await typeSheets(tab, ` ${SHEET_THREE.join('  ')} `, SHEET_ONE.join(' ').toUpperCase())
    expect(getTypedNote(tab).text()).toBe('2 of 3 sheets recognized')
    await submitRestore(tab)
    expect(restoreFromKit).toHaveBeenCalledExactlyOnceWith([SHEET_THREE, SHEET_ONE])
    expect(restore).not.toHaveBeenCalled()
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
  })

  it('does not send one sheet', async () => {
    const { tab, restoreFromKit, identity } = await createPage()
    await openSheets(tab)
    await typeSheets(tab, SHEET_ONE.join(' '), '')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    await submitRestore(tab)
    expect(restoreFromKit).not.toHaveBeenCalled()
    expect(identity.value).toBeUndefined()
  })

  it('refuses a repeated sheet and names it', async () => {
    const { tab, restoreFromKit } = await createPage()
    await openSheets(tab)
    await typeSheets(tab, SHEET_ONE.join(' '), SHEET_ONE.join(' '))
    expect(getTypedNote(tab).text()).toBe(
      'Sheet 2 is the same as sheet 1. Enter a different sheet.',
    )
    expect(getTypedNote(tab).attributes('role')).toBe('alert')
    expect(getSubmit(tab).attributes('disabled')).toBeDefined()
    expect(restoreFromKit).not.toHaveBeenCalled()
  })

  it('shows the refusal of the core for sheets of another identity', async () => {
    const { tab, identity } = await createPage(undefined, undefined, {
      restoreFromKit: asFailure('The sheets belong to another identity.'),
    })
    await openSheets(tab)
    await typeSheets(tab, SHEET_ONE.join(' '), SHEET_THREE.join(' '))
    await submitRestore(tab)
    expect(getTypedNote(tab).text()).toBe('The sheets belong to another identity.')
    expect(identity.value).toBeUndefined()
  })
})

const UNSAVED: IdentityInfo = { ...IDENTITY, isBackedUp: false }

const REMINDER = 'Back up your identity'

const findAlertButton = (text: string) =>
  Array.from(document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button')).find(
    (one) => one.textContent?.trim() === text,
  )

describe('the backup of the identity on the page "Identity and licenses"', () => {
  it('reminds to back up an identity whose words this device keeps, with the two ways and the manual', async () => {
    const { tab } = await createPage(UNSAVED)
    expect(tab.text()).toContain(REMINDER)
    expect(tab.text()).toContain(
      'Your identity is kept only on this device. Save the recovery kit or check the recovery words to bring it back if this device is lost.',
    )
    expect(findButton(tab, 'Download recovery kit')).toBeDefined()
    expect(findButton(tab, 'Check the words')).toBeDefined()
    expect(tab.get('a[href="https://docs.numen.md/identity/#back-up-your-identity"]').text()).toBe(
      'About the backup',
    )
    expect(hasDialog(tab)).toBe(false)
  })

  it('shows no reminder for an identity that is backed up', async () => {
    const { tab } = await createPage(IDENTITY)
    expect(tab.text()).not.toContain(REMINDER)
  })

  it('shows the kept words, checks three of them and makes the backup', async () => {
    const { tab, getWords, confirmWords } = await createPage(UNSAVED)
    await press(tab, 'Check the words')
    expect(getWords).toHaveBeenCalledOnce()
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
    expect(getDialog(tab).text()).toContain('Write the 12 words down in order.')
    expect(getDialog(tab).text()).not.toContain('We show them once.')
    expect(
      getDialog(tab)
        .find('a[href="https://docs.numen.md/identity/#back-up-your-identity"]')
        .exists(),
    ).toBe(true)
    await press(tab, 'I wrote the words down')
    const positions = getConfirmInputs(tab).map(getPosition)
    await fillConfirmations(tab)
    await press(tab, 'Continue')
    expect(confirmWords).toHaveBeenCalledExactlyOnceWith(
      positions.map((position) => ({ position, word: RECOVERY_WORDS[position - 1] })),
    )
    expect(hasDialog(tab)).toBe(false)
    expect(tab.text()).not.toContain(REMINDER)
    expect(readToasts()).toStrictEqual(['Recovery words checked'])
  })

  it('opens the check of the words and downloads the kit when a plugin asks for them', async () => {
    const { tab, state, getWords, saveKit } = await createPage(UNSAVED)

    state.markedSetting.value = { pluginId: 'identity', setting: 'backup.words' }
    await flushPromises()
    expect(getWords).toHaveBeenCalledOnce()
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
    await press(tab, 'Cancel')

    state.markedSetting.value = { pluginId: 'identity', setting: 'backup.kit' }
    await flushPromises()
    expect(saveKit).toHaveBeenCalledOnce()
  })

  it('starts a new identity when a plugin asks for the backup on a device without one', async () => {
    const { tab, state, generateWords } = await createPage()

    state.markedSetting.value = { pluginId: 'identity', setting: 'backup.words' }
    await flushPromises()

    expect(generateWords).toHaveBeenCalledOnce()
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
  })

  it('keeps the check open and makes no backup when a word is wrong', async () => {
    const { tab, confirmWords } = await createPage(UNSAVED)
    await press(tab, 'Check the words')
    await press(tab, 'I wrote the words down')
    await fillConfirmations(tab, { word: 'zoo' })
    await press(tab, 'Continue')
    expect(confirmWords).not.toHaveBeenCalled()
    expect(getDialog(tab).text()).toContain('Some words are not valid.')
    expect(tab.text()).toContain(REMINDER)
  })

  it('saves the kit of the kept words without asking for them, then asks for the check', async () => {
    const { tab, saveKit, getWords, confirmWords } = await createPage(UNSAVED)
    await press(tab, 'Download recovery kit')
    expect(saveKit).toHaveBeenCalledExactlyOnceWith(undefined)
    expect(readToasts()).toStrictEqual(['Recovery kit saved'])
    expect(getWords).toHaveBeenCalledOnce()
    expect(getShownWords(tab)).toStrictEqual(RECOVERY_WORDS)
    expect(confirmWords).not.toHaveBeenCalled()
    expect(tab.text()).toContain(REMINDER)
  })

  it('asks for no check when the person closes the save dialog', async () => {
    const { tab, getWords } = await createPage(UNSAVED, undefined, { saveKit: asValue(false) })
    await press(tab, 'Download recovery kit')
    expect(getWords).not.toHaveBeenCalled()
    expect(hasDialog(tab)).toBe(false)
    expect(tab.text()).toContain(REMINDER)
  })

  it('makes the backup of a new identity with the three words the person checked', async () => {
    const { tab, confirmWords } = await createPage()
    await startSetup(tab)
    const positions = getConfirmInputs(tab).map(getPosition)
    await fillConfirmations(tab)
    await press(tab, 'Continue')
    expect(confirmWords).toHaveBeenCalledExactlyOnceWith(
      positions.map((position) => ({ position, word: RECOVERY_WORDS[position - 1] })),
    )
  })

  it('asks before a restore replaces an identity that is not backed up', async () => {
    const { tab, delete: remove } = await createPage(UNSAVED)
    await pressRestore(tab, 'Type the 12 words')
    await nextTick()
    const dialog = document.body.querySelector('[role="alertdialog"]')
    expect(dialog?.textContent).toContain('Replace the identity of this device?')
    expect(dialog?.textContent).toContain(
      'The identity of this device has no backup. Its free use of Numen Compute goes with it.',
    )
    findAlertButton('Replace')?.click()
    await flushPromises()
    expect(getDialog(tab).text()).toContain('Enter your 12 recovery words.')
    expect(remove).not.toHaveBeenCalled()
  })

  it('keeps the identity and opens no restore when the person cancels the replace', async () => {
    const { tab } = await createPage(UNSAVED)
    await pressRestore(tab, 'Type the 12 words')
    findAlertButton('Cancel')?.click()
    await flushPromises()
    expect(hasDialog(tab)).toBe(false)
    expect(tab.html()).toContain(IDENTITY.accountFingerprint)
  })

  it('offers no restore and no other identity over an identity that is backed up', async () => {
    const { tab } = await createPage(IDENTITY)
    expect(findButton(tab, 'Restore')).toBeUndefined()
    expect(findButton(tab, 'Use existing')).toBeUndefined()
  })
})
