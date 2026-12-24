import { describe, expect, it } from 'vitest'
import { createPurchaseBackup } from './purchaseBackup'
import { createSettingsPages } from '@/testing/settings/pages'
import { useSettingsNav } from './useSettingsNav'

function openPhone(isLocked: boolean) {
  const nav = useSettingsNav(createSettingsPages(['subscription']))
  const calls: string[] = []
  const steps = createPurchaseBackup(
    {
      openWords: async () => {
        if (!isLocked) nav.open('words')
      },
      confirm: async () => {
        if (nav.page.value === 'words') nav.replace('check')
        else nav.back()
      },
      leave: () => undefined,
    },
    nav,
    {
      resume: async () => {
        calls.push('resume')
      },
      drop: () => {
        calls.push('drop')
      },
    },
  )
  return { nav, calls, steps }
}

describe('createPurchaseBackup', () => {
  it('drops the purchase when the words cannot be shown', async () => {
    const { calls, steps } = openPhone(true)

    await steps.openWords()

    expect(calls).toEqual(['drop'])
  })

  it('goes on with the purchase once the check passed, not at the words before it', async () => {
    const { nav, calls, steps } = openPhone(false)
    await steps.openWords()

    await steps.confirm()
    expect([nav.page.value, ...calls]).toEqual(['check'])

    await steps.confirm()
    expect([nav.page.value, ...calls]).toEqual(['subscription', 'resume'])
  })

  it('keeps the purchase when a page other than the words is left', async () => {
    const { calls, steps } = openPhone(false)

    steps.leave()

    expect(calls).toEqual([])
  })
})
