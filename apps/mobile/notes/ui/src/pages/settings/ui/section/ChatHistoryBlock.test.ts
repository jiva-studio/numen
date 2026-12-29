import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { PluginRefusal } from '@/shared/testing/pluginFetch'
import { createSettingsPhone, type PhoneSetup } from '@/testing/settings/phone'
import ChatHistoryBlock from './ChatHistoryBlock.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const block of mounted.splice(0)) block.unmount()
  document.body.innerHTML = ''
})

async function openBlock(setup: PhoneSetup = {}) {
  const { apis, plugin } = createSettingsPhone(setup)
  const block = mount(ChatHistoryBlock, {
    props: { api: apis.chatSettings },
    attachTo: document.body,
  })
  mounted.push(block)
  await flushPromises()
  return { block, apis, plugin }
}

async function tap(name: string): Promise<void> {
  const button = [...document.querySelectorAll('button')]
    .reverse()
    .find((one) => one.textContent?.trim().startsWith(name))
  if (!button) throw new Error(`no button ${name}`)
  button.click()
  await flushPromises()
}

async function choose(period: string): Promise<void> {
  await tap('Keep chats')
  await tap(period)
}

const getSheet = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''

const getPeriodRow = (block: VueWrapper): string => block.get('.value-row').text()

describe('the period the phone keeps chats for', () => {
  it('offers four periods and no field, forever by default', async () => {
    const { block } = await openBlock()
    expect(getPeriodRow(block)).toContain('Forever')

    await tap('Keep chats')
    for (const period of ['1 month', '6 months', '1 year', 'Forever'])
      expect(getSheet()).toContain(period)
    expect(document.querySelector('[role="dialog"] input')).toBeNull()
  })

  it('saves a period that deletes chats after Apply', async () => {
    const { block, plugin } = await openBlock()

    await choose('1 year')
    expect(getSheet()).toContain('3 chats will be deleted across all vaults on this device.')
    expect(getPeriodRow(block)).toContain('Forever')

    await tap('Apply')
    expect(getSheet()).toBe('')
    expect(getPeriodRow(block)).toContain('1 year')
    expect(plugin.getRequests('PreviewRetention').map((one) => one.body)).toEqual([
      { unit: 'months', count: 12 },
    ])
  })

  it('keeps the period in force after Cancel', async () => {
    const { block, plugin } = await openBlock()

    await choose('6 months')
    await tap('Cancel')
    expect(getSheet()).toBe('')
    expect(getPeriodRow(block)).toContain('Forever')
    expect(plugin.getRequests('ConfirmRetention')).toHaveLength(0)
  })

  it('saves a period that deletes no chats without a question', async () => {
    const { block } = await openBlock()
    await choose('1 month')
    await tap('Apply')

    await choose('Forever')
    expect(getSheet()).toBe('')
    expect(getPeriodRow(block)).toContain('Forever')
  })

  it('keeps the period in force and reports a failure when the chats cannot be counted', async () => {
    const { block, plugin } = await openBlock({
      answers: { PreviewRetention: new PluginRefusal('not_found', 'chat or message not found') },
    })

    await choose('1 month')
    expect(getSheet()).toBe('')
    expect(getPeriodRow(block)).toContain('Forever')
    expect(plugin.getRequests('ConfirmRetention')).toHaveLength(0)
    expect(block.emitted('failure')).toEqual([
      [
        {
          title: 'Setting not saved',
          reason: 'Make sure all vaults are available',
        },
      ],
    ])
  })

  it('keeps the period in force and reports a failure when the new one is not saved', async () => {
    const { block } = await openBlock({
      answers: { ConfirmRetention: new PluginRefusal('failed_precondition', 'chat changed') },
    })

    await choose('1 month')
    await tap('Apply')
    expect(getPeriodRow(block)).toContain('Forever')
    expect(block.emitted('failure')).toEqual([
      [{ title: 'Setting not saved', reason: 'Chat changed' }],
    ])
  })

  it('says why the setting was not read and offers no period', async () => {
    const { block } = await openBlock({
      answers: { GetRetention: new PluginRefusal('unavailable', 'the core stopped') },
    })

    expect(block.emitted('failure')).toEqual([
      [{ title: 'Setting not loaded: the core stopped', reason: '' }],
    ])
    expect(block.get('.value-row').element.tagName).toBe('DIV')
  })
})

describe('the deletion of the chats of the open vault', () => {
  it('deletes them after the question that names the vault and their count', async () => {
    const { apis } = await openBlock()

    await tap('Delete data')
    expect(getSheet()).toContain('Delete 12 chats from Garden?')
    await tap('Delete')
    expect(getSheet()).toBe('')
    expect(await apis.chatSettings.countVaultChats()).toMatchObject({ value: { count: 0 } })
  })

  it('deletes nothing after Cancel', async () => {
    const { apis } = await openBlock()

    await tap('Delete data')
    await tap('Cancel')
    expect(await apis.chatSettings.countVaultChats()).toMatchObject({ value: { count: 12 } })
  })

  it('asks nothing and reports a failure when the chats cannot be counted', async () => {
    const { block } = await openBlock({
      answers: { ListChats: new PluginRefusal('unavailable', 'the vault is closed') },
    })

    await tap('Delete data')
    expect(getSheet()).toBe('')
    expect(block.emitted('failure')).toEqual([
      [{ title: 'Chats not deleted', reason: 'The vault is closed' }],
    ])
  })

  it('reports a failure when they are not deleted', async () => {
    const { block } = await openBlock({ failingActions: ['deleteChats'] })

    await tap('Delete data')
    await tap('Delete')
    expect(block.emitted('failure')).toEqual([
      [{ title: 'Chats not deleted', reason: 'Numen is not responding' }],
    ])
  })
})
