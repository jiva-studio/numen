/** The reminder to back up the identity reads the identity again when the phone shows the app again. */
import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { asValue } from '@numen/result'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import BackupReminder from './BackupReminder.vue'

const REMINDER = 'section[aria-label="Back up your identity"]'

describe('BackupReminder', () => {
  it('shows the reminder once the app is shown again and the identity has no backup by then', async () => {
    const answers = [true, false]
    const reminder = mount(BackupReminder, {
      props: {
        identity: {
          getIdentity: () =>
            Promise.resolve(
              asValue({
                accountFingerprint: 'account',
                deviceFingerprint: 'phone',
                isBackedUp: answers.shift() ?? false,
              }),
            ),
        },
        storage: createMemoryStorage(),
        isAllowed: true,
      },
    })
    await flushPromises()
    expect(reminder.find(REMINDER).exists()).toBe(false)

    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()

    expect(reminder.find(REMINDER).exists()).toBe(true)
  })
})
