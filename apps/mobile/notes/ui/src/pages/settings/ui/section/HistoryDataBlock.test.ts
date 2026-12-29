import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createSettingsPhone, type PhoneSetup } from '@/testing/settings/phone'
import HistoryDataBlock from './HistoryDataBlock.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const block of mounted.splice(0)) block.unmount()
  document.body.innerHTML = ''
})

async function openBlock(setup: PhoneSetup = {}) {
  const { apis, deletedHistories } = createSettingsPhone(setup)
  const block = mount(HistoryDataBlock, {
    props: { api: apis.historyData },
    attachTo: document.body,
  })
  mounted.push(block)
  await flushPromises()
  return { block, deletedHistories }
}

async function tap(name: string): Promise<void> {
  const button = [...document.querySelectorAll('button')]
    .reverse()
    .find((one) => one.textContent?.trim().startsWith(name))
  if (!button) throw new Error(`no button ${name}`)
  button.click()
  await flushPromises()
}

const getSheet = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''

describe('the deletion of the history of the open vault', () => {
  it('deletes it after the question that names the vault and says it goes everywhere', async () => {
    const { deletedHistories } = await openBlock()

    await tap('Delete data')
    expect(getSheet()).toContain('Delete the history of Garden?')
    expect(getSheet()).toContain('With sync on, it is deleted on all devices.')
    await tap('Delete')

    expect(getSheet()).toBe('')
    expect(deletedHistories).toHaveLength(1)
  })

  it('deletes nothing after Cancel', async () => {
    const { deletedHistories } = await openBlock()

    await tap('Delete data')
    await tap('Cancel')

    expect(deletedHistories).toHaveLength(0)
  })

  it('reports a failure when the history is not deleted', async () => {
    const { block } = await openBlock({ failingActions: ['deleteHistory'] })

    await tap('Delete data')
    await tap('Delete')

    expect(block.emitted('failure')).toEqual([
      [{ title: 'History not deleted', reason: 'Numen is not responding' }],
    ])
  })
})
