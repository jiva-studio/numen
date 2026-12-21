import { describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { asValue, type Result } from '@numen/result'
import type { IdentityInfo } from '@/entities/identity'
import type { IdentityCalls } from './types'
import { useIdentitySection } from './useIdentitySection'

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

describe('the identity section', () => {
  it('drops the words generated after the section left the page', async () => {
    let finish = undefined as ((answer: Result<readonly string[], string>) => void) | undefined
    const installation: IdentityCalls = {
      identity: ref<IdentityInfo | undefined>(undefined),
      writeMessage: vi.fn(),
      load: vi.fn(() => Promise.resolve()),
      watch: vi.fn(() => Promise.resolve()),
      create: vi.fn(),
      delete: vi.fn(),
      recovery: {
        generateWords: () => new Promise((resolve) => (finish = resolve)),
        restore: vi.fn(),
        saveKit: vi.fn(),
        getWords: vi.fn(),
        confirmWords: vi.fn(),
      },
    }
    let section: ReturnType<typeof useIdentitySection> | undefined
    const host = mount(
      defineComponent({
        setup() {
          section = useIdentitySection(
            () => installation,
            () => undefined,
          )
          return () => null
        },
      }),
    )
    const starting = section?.actions.startSetup()
    host.unmount()
    finish?.(asValue<readonly string[]>(RECOVERY_WORDS))
    await starting
    await flushPromises()
    expect(section?.setup.recoveryWords.value).toStrictEqual([])
    expect(section?.step.value).toBe('idle')
  })
})

describe('the identity section restoring from words', () => {
  it('closes the restore once the core restored the identity, with no wait for anything else', async () => {
    const restored: IdentityInfo = {
      accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
      deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
      deviceName: 'Laptop',
      deviceAddedAt: '2026-11-22T12:00:00Z',
      isRevoked: false,
      keyEpoch: 0,
      isBackedUp: true,
    }
    const restore = vi.fn(() => Promise.resolve(asValue(restored)))
    const installation: IdentityCalls = {
      identity: ref<IdentityInfo | undefined>(undefined),
      writeMessage: vi.fn(),
      load: vi.fn(() => Promise.resolve()),
      watch: vi.fn(() => Promise.resolve()),
      create: vi.fn(),
      delete: vi.fn(),
      recovery: {
        generateWords: vi.fn(),
        restore,
        saveKit: vi.fn(),
        getWords: vi.fn(),
        confirmWords: vi.fn(),
      },
    }
    let section: ReturnType<typeof useIdentitySection> | undefined
    mount(
      defineComponent({
        setup() {
          section = useIdentitySection(
            () => installation,
            () => undefined,
          )
          return () => null
        },
      }),
    )
    section?.actions.startRestore('restore-words')
    section?.restore.words.setText(RECOVERY_WORDS.slice(0, 12).join(' '))

    await section?.actions.restore()

    expect(restore).toHaveBeenCalledExactlyOnceWith({ words: RECOVERY_WORDS })
    expect(section?.step.value).toBe('idle')
    expect(section?.call.problem.value).toBe('')
  })
})

describe('the identity section following the identity', () => {
  it('watches the changes of the identity while it is shown and stops when it leaves the page', async () => {
    let signal: AbortSignal | undefined
    const installation: IdentityCalls = {
      identity: ref<IdentityInfo | undefined>(undefined),
      writeMessage: vi.fn(),
      load: vi.fn(() => Promise.resolve()),
      watch: vi.fn((given: AbortSignal) => {
        signal = given
        return Promise.resolve()
      }),
      create: vi.fn(),
      delete: vi.fn(),
      recovery: {
        generateWords: vi.fn(),
        restore: vi.fn(),
        saveKit: vi.fn(),
        getWords: vi.fn(),
        confirmWords: vi.fn(),
      },
    }
    const host = mount(
      defineComponent({
        setup() {
          useIdentitySection(
            () => installation,
            () => undefined,
          )
          return () => null
        },
      }),
    )
    await flushPromises()
    expect(installation.watch).toHaveBeenCalledOnce()
    expect(signal?.aborted).toBe(false)
    host.unmount()
    expect(signal?.aborted).toBe(true)
  })
})
