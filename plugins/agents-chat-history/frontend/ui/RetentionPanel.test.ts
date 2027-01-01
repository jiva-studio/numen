import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createRetentionClient, type RetentionSetup } from '../testing/retentionClient'
import RetentionPanel from './RetentionPanel.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const panel of mounted.splice(0)) panel.unmount()
})

async function openPanel(setup: RetentionSetup = {}) {
  const client = createRetentionClient(setup)
  const confirm = vi.spyOn(client, 'confirmRetention')
  const panel = mount(RetentionPanel, { props: { client }, attachTo: document.body })
  mounted.push(panel)
  await flushPromises()
  return { client, confirm, panel }
}

const getSelect = (panel: VueWrapper) =>
  panel.get<HTMLButtonElement>('button[aria-label="Keep chats"]')

const getDialog = () => document.querySelector('[role="alertdialog"]')
const getNotice = () => document.querySelector('[role="status"][aria-live="polite"]')?.textContent

async function choose(panel: VueWrapper, period: string): Promise<void> {
  await getSelect(panel).trigger('click')
  const option = [...document.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find(
    (one) => one.textContent?.trim() === period,
  )
  if (!option) throw new Error(`no period ${period}`)
  option.click()
  await flushPromises()
}

async function press(name: string): Promise<void> {
  const button = [...document.querySelectorAll('button')].find(
    (one) => one.textContent?.trim() === name,
  )
  if (!button) throw new Error(`no button ${name}`)
  button.click()
  await flushPromises()
}

describe('RetentionPanel', () => {
  it('offers four periods and keeps chats forever by default', async () => {
    const { panel } = await openPanel()
    expect(getSelect(panel).text()).toBe('Forever')

    await getSelect(panel).trigger('click')
    const options = [...document.querySelectorAll('[role="menuitemradio"]')]
    expect(options.map((one) => one.textContent?.trim())).toEqual([
      '1 month',
      '6 months',
      '1 year',
      'Forever',
    ])
  })

  it('saves a period that deletes chats after Apply', async () => {
    const { client, panel } = await openPanel()

    await choose(panel, '1 year')
    expect(getDialog()?.textContent).toContain('3 chats will be deleted from this vault.')
    expect(getSelect(panel).text()).toBe('Forever')

    await press('Apply')
    expect(getDialog()).toBeNull()
    expect(getSelect(panel).text()).toBe('1 year')
    expect(await client.getRetention()).toMatchObject({ value: { unit: 'months', count: 12 } })
  })

  it('keeps the period in force after Cancel and asks again for the same choice', async () => {
    const { confirm, panel } = await openPanel()

    await choose(panel, '6 months')
    await press('Cancel')
    expect(getDialog()).toBeNull()
    expect(getSelect(panel).text()).toBe('Forever')
    expect(confirm).not.toHaveBeenCalled()

    await choose(panel, '6 months')
    expect(getDialog()).not.toBeNull()
  })

  it('saves a period that deletes no chats without a question', async () => {
    const { panel } = await openPanel({ affectedCount: 0 })

    await choose(panel, '1 month')
    expect(getDialog()).toBeNull()
    expect(getSelect(panel).text()).toBe('1 month')
  })

  it('keeps the period in force when the chats cannot be counted', async () => {
    const { confirm, panel } = await openPanel({ countFailure: 'error.noChat' })

    await choose(panel, '1 month')
    expect(getDialog()).toBeNull()
    expect(getSelect(panel).text()).toBe('Forever')
    expect(getNotice()).toBe('Setting not saved: chat or message not found')
    expect(confirm).not.toHaveBeenCalled()
  })

  it('keeps the period in force when the new one is not saved', async () => {
    const { panel } = await openPanel({ saveFailure: 'error.chatChanged' })

    await choose(panel, '1 month')
    await press('Apply')
    expect(getSelect(panel).text()).toBe('Forever')
    expect(getNotice()).toBe('Setting not saved: chat changed')
    expect(panel.find('[role="alert"]').exists()).toBe(false)
  })

  it('keeps the last known period when both saving and reading it back fail', async () => {
    const { client, panel } = await openPanel({ saveFailure: 'error.chatChanged' })
    vi.spyOn(client, 'getRetention').mockResolvedValueOnce({
      ok: false,
      error: { code: 'unavailable', message: 'the plugin is stopped' },
    })

    await choose(panel, '1 month')
    await press('Apply')
    expect(getSelect(panel).text()).toBe('Forever')
    expect(getNotice()).toBe('Setting not saved: chat changed')
  })

  it('shows the stored period when the save fails after the period was stored', async () => {
    const { client, panel } = await openPanel()
    const { confirmRetention } = client
    client.confirmRetention = async (token) => {
      await confirmRetention(token)
      return {
        ok: false,
        error: { code: 'unavailable', message: 'error.archiveUnavailable' },
      }
    }

    await choose(panel, '1 month')
    await press('Apply')
    expect(getSelect(panel).text()).toBe('1 month')
    expect(getNotice()).toBe('Setting not saved: the chat archive could not be read or saved')
  })

  it('reads the setting again on Retry after it could not be read', async () => {
    const client = createRetentionClient()
    vi.spyOn(client, 'getRetention').mockResolvedValueOnce({
      ok: false,
      error: { code: 'unavailable', message: 'the plugin is stopped' },
    })
    const panel = mount(RetentionPanel, { props: { client }, attachTo: document.body })
    mounted.push(panel)
    await flushPromises()
    expect(getSelect(panel).element.disabled).toBe(true)
    expect(getNotice()).toBe('Setting not loaded: Numen is busy; try again')

    await press('Retry')
    expect(getNotice()).toBe('')
    expect(getSelect(panel).text()).toBe('Forever')
  })
})
