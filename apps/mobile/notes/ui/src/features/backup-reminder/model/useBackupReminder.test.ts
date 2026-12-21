/**
 * The reminder to back up the identity on the home screen of the phone: shown while the core keeps the recovery words
 * of the identity, closed by the person, and shown again on the days of its schedule. The core is the in-memory
 * IdentityService; the preferences of the phone are held in memory.
 */
import { describe, expect, it } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import { COMPUTER_WORDS, RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useBackupReminder } from './useBackupReminder'

const DAY_MS = 24 * 60 * 60 * 1000
const START = Date.UTC(2026, 11, 19, 9, 0)

async function createPhone(kind: 'none' | 'notBackedUp' | 'backedUp') {
  const core = createIdentityCore()
  const identity = createIdentityApi(core.rpc)
  if (kind === 'notBackedUp') await identity.createIdentity(RECOVERY_WORDS)
  if (kind === 'backedUp') {
    await identity.startRestore(COMPUTER_WORDS)
    await identity.getIdentity()
  }
  const storage = createMemoryStorage()
  const clock = { at: START }
  const open = () => useBackupReminder(identity, storage, () => clock.at)
  return { identity, storage, clock, open }
}

describe('useBackupReminder', () => {
  it('shows the reminder while the identity of the phone has no backup', async () => {
    const reminder = (await createPhone('notBackedUp')).open()

    await reminder.load()

    expect(reminder.isShown.value).toBe(true)
  })

  it.each(['none', 'backedUp'] as const)('shows no reminder for a phone with the identity %s', async (kind) => {
    const reminder = (await createPhone(kind)).open()

    await reminder.load()

    expect(reminder.isShown.value).toBe(false)
  })

  it('puts the closed reminder away until the next day', async () => {
    const phone = await createPhone('notBackedUp')
    const reminder = phone.open()
    await reminder.load()

    await reminder.close()
    expect(reminder.isShown.value).toBe(false)

    phone.clock.at = START + DAY_MS - 1
    const early = phone.open()
    await early.load()
    expect(early.isShown.value).toBe(false)

    phone.clock.at = START + DAY_MS
    const due = phone.open()
    await due.load()
    expect(due.isShown.value).toBe(true)
  })

  it('waits three days after the second close', async () => {
    const phone = await createPhone('notBackedUp')
    await phone.open().close()
    phone.clock.at = START + DAY_MS
    const second = phone.open()
    await second.load()
    await second.close()

    phone.clock.at = START + 4 * DAY_MS - 1
    const early = phone.open()
    await early.load()
    expect(early.isShown.value).toBe(false)

    phone.clock.at = START + 4 * DAY_MS
    const due = phone.open()
    await due.load()
    expect(due.isShown.value).toBe(true)
  })

  it('keeps the reminder put away when it is closed while it is read', async () => {
    const phone = await createPhone('notBackedUp')
    const reminder = phone.open()

    const reading = reminder.load()
    await reminder.close()
    await reading

    expect(reminder.isShown.value).toBe(false)
  })

  it('shows no reminder once the backup is made, though it was due', async () => {
    const phone = await createPhone('notBackedUp')
    await phone.identity.backup.confirmWords([
      { position: 3, word: 'thank' },
      { position: 7, word: 'worth' },
      { position: 11, word: 'orbit' },
    ])
    const reminder = phone.open()

    await reminder.load()

    expect(reminder.isShown.value).toBe(false)
  })
})
