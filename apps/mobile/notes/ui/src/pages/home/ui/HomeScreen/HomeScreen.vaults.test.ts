/**
 * The vault the home screen shows, changed from the sheet of vaults: a new one, another name, its sync and its removal.
 * The core and Numen Sync are held in memory.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { agent, createStoryPhone, type StoryTrouble } from '@/testing/home'
import { startNoteEditor } from '@/testing/noteEditor'
import HomeScreen from './HomeScreen.vue'

const plugins = await startNoteEditor()

const NAME_FIELD = 'input[placeholder="Enter a vault name"]'

async function openHome(trouble: StoryTrouble = {}) {
  const phone = createStoryPhone({ health: [], ...trouble })
  await phone.subscription.read()
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: phone.getVault(),
      notes: phone.notes,
      files: phone.files,
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
      identity: phone.identity,
      watchVault: phone.watch,
      agent,
      plugins,
      device: {
        timer: { start: () => 0, stop: () => undefined },
        keyboard: { getInset: () => 0, watch: () => () => undefined },
        storage: createMemoryStorage(),
      },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  await tap(/^Notebook, switch vault$/)
  return { home, phone }
}

const readButtonName = (button: HTMLButtonElement): string =>
  button.getAttribute('aria-label') ?? button.textContent.trim()

const listButtons = (root = '') =>
  [...document.querySelectorAll<HTMLButtonElement>(`${root} button`)].filter(
    (button) => button.closest('[inert]') === null,
  )

async function tap(name: RegExp): Promise<void> {
  const button = listButtons().find((one) => name.test(readButtonName(one)))
  if (!button) throw new Error(`no button ${String(name)}`)
  button.click()
  await flushPromises()
}

async function openMenu(): Promise<readonly string[]> {
  await tap(/^Actions for “Notebook”$/)
  return listButtons('[role="dialog"]').map(readButtonName)
}

type Home = Awaited<ReturnType<typeof openHome>>['home']

async function typeName(home: Home, name: string): Promise<void> {
  await home.get(NAME_FIELD).setValue(name)
  await flushPromises()
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the vaults of the home screen', () => {
  it('makes a vault under the name typed at the foot and opens it', async () => {
    const { home } = await openHome()

    await tap(/^New vault$/)
    expect(home.find('[data-testid="apply-vault-name"]').exists()).toBe(false)
    await typeName(home, 'Garden')
    await tap(/^Create vault “Garden”$/)

    expect(home.emitted('vault-opened')).toEqual([[{ id: 'vault-3', name: 'Garden' }]])
    expect(home.find(NAME_FIELD).exists()).toBe(false)
  })

  it('renames the open vault on Enter in the field, which starts with its name', async () => {
    const { home, phone } = await openHome()

    await openMenu()
    await tap(/^Rename$/)
    expect(home.get<HTMLInputElement>(NAME_FIELD).element.value).toBe('Notebook')
    await typeName(home, 'Work')
    await home.get(NAME_FIELD).trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(home.emitted('vault-renamed')).toEqual([[{ id: 'notebook', name: 'Work' }]])
    expect(phone.getVault().name).toBe('Work')
  })

  it('leaves the name as it is on Back, and the field is the search again', async () => {
    const { home, phone } = await openHome()
    await openMenu()
    await tap(/^Rename$/)
    await typeName(home, 'Work')

    home.get<HTMLButtonElement>('.bar-input button').element.click()
    await flushPromises()

    expect(phone.getVault().name).toBe('Notebook')
    expect(home.find(NAME_FIELD).exists()).toBe(false)
    expect(home.get<HTMLInputElement>('.bar-input input').element.value).toBe('')
  })

  it('turns the sync of the open vault off and on again', async () => {
    await openHome({ isVaultSynced: true, subscription: 'grace' })

    expect(await openMenu()).toContain('Turn off sync')
    await tap(/^Turn off sync$/)
    await tap(/^Notebook, switch vault$/)

    expect(await openMenu()).toContain('Turn on sync')
  })

  it('deletes the open vault after the sheet confirms it, and opens the other one', async () => {
    const { home, phone } = await openHome()

    await openMenu()
    await tap(/^Delete vault$/)
    expect(document.querySelector('[role="dialog"]')?.textContent).toContain(
      'They are only on this phone and cannot be restored.',
    )
    expect(home.emitted('vault-opened')).toBeUndefined()
    await tap(/^Delete vault$/)

    expect(home.emitted('vault-opened')).toEqual([[{ id: 'family', name: 'Family' }]])
    expect(await phone.vaults.listVaults()).toMatchObject({ value: [{ name: 'Family' }] })
  })
})
