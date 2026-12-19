/** The question of the backup before Numen Sync, a plan or a license key, and the failure to read the identity. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import BackupGateDialog from './BackupGateDialog.vue'

const KEYCHAIN = "Could not read this device's identity. Check the system keychain."

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const open = (problem = '') => {
  const listeners = {
    onKit: vi.fn(),
    onWords: vi.fn(),
    onIdentity: vi.fn(),
    onCancel: vi.fn(),
  }
  mounted.push(
    mount(BackupGateDialog, { props: { problem, ...listeners }, attachTo: document.body }),
  )
  return listeners
}

const getDialog = (): HTMLElement => {
  const found = document.body.querySelector<HTMLElement>('[role="dialog"], [role="alertdialog"]')
  if (found === null) throw new Error('no dialog')
  return found
}

const getName = (): string =>
  document.getElementById(getDialog().getAttribute('aria-labelledby') ?? '')?.textContent.trim() ??
  ''

const getButtonNames = (): string[] =>
  Array.from(getDialog().querySelectorAll('button')).map(
    (one) => one.getAttribute('aria-label') ?? one.textContent.trim(),
  )

const click = (name: string): void => {
  Array.from(getDialog().querySelectorAll('button'))
    .find((one) => (one.getAttribute('aria-label') ?? one.textContent.trim()) === name)
    ?.click()
}

describe('the dialog "Back up your identity first"', () => {
  it('names the loss and offers the recovery kit and the check of the words', () => {
    const listeners = open()

    expect(getName()).toBe('Back up your identity first')
    expect(getDialog().textContent).toContain(
      'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.',
    )
    expect(getButtonNames()).toEqual(
      expect.arrayContaining(['Cancel', 'Download recovery kit', 'Check the words']),
    )
    click('Check the words')
    click('Download recovery kit')

    expect(listeners.onWords).toHaveBeenCalledOnce()
    expect(listeners.onKit).toHaveBeenCalledOnce()
  })

  it('shows a key store that refuses and opens Identity and licenses', () => {
    const listeners = open(KEYCHAIN)

    expect(getDialog().getAttribute('role')).toBe('alertdialog')
    expect(getName()).toBe(KEYCHAIN)
    click('Open Identity and licenses')

    expect(listeners.onIdentity).toHaveBeenCalledOnce()
    expect(getButtonNames()).not.toContain('Check the words')
  })

  it('closes with nothing done on Cancel', () => {
    const listeners = open()

    click('Cancel')

    expect(listeners.onCancel).toHaveBeenCalledOnce()
    expect(listeners.onKit).not.toHaveBeenCalled()
    expect(listeners.onWords).not.toHaveBeenCalled()
  })
})
