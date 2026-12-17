import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import type { HomeChat, HomeVault } from '../../lib/home'
import HomeScreen from './HomeScreen.vue'

const VAULT: HomeVault = {
  id: 'garden',
  name: 'Garden',
  initial: 'G',
  hue: 4,
  items: [
    {
      path: 'Beds/Peas.md',
      title: 'Peas',
      folder: 'Beds',
      kind: 'text',
      body: '# Peas\nSow in [[Beans]] rows.',
    },
    { path: 'Beds/Beans.md', title: 'Beans', folder: 'Beds', kind: 'text', body: '# Beans' },
    {
      path: 'Plans/catalog.pdf',
      title: 'catalog.pdf',
      folder: 'Plans',
      kind: 'document',
      isAbsent: true,
    },
  ],
}

const CHATS: readonly HomeChat[] = [
  {
    id: 'march',
    title: 'What to plant in March',
    when: 'Yesterday',
    turns: [{ isMine: true, text: 'What to plant?' }],
  },
]

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
const NO_KEYBOARD = { getInset: () => 0, watch: () => () => undefined }

const mountHome = (props: Record<string, unknown> = {}) =>
  mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: VAULT,
      vaults: [],
      chats: CHATS,
      ask: async () => ({ text: '', action: 'Added peas' }),
      timer: NO_TIMER,
      keyboard: NO_KEYBOARD,
      ...props,
    },
    slots: { plex: '<p>the plex</p>' },
  })

const isCurrent = (home: ReturnType<typeof mountHome>, name: string) =>
  home.get(`section[aria-label="${name}"]`).attributes('inert') === undefined

describe('the home screen', () => {
  it('opens on the plex, and the capsule switches to the notes', async () => {
    const home = mountHome()
    expect(isCurrent(home, 'Plex')).toBe(true)
    await home.get('button[aria-label="Notes"]').trigger('click')
    expect(isCurrent(home, 'Notes')).toBe(true)
    expect(isCurrent(home, 'Plex')).toBe(false)
  })

  it('opens a note from its row over the views, follows its links, and goes back', async () => {
    const home = mountHome()
    await home.get('button[aria-label="Notes"]').trigger('click')
    const peas = home.findAll('.list-row').find((row) => row.text().startsWith('Peas'))
    await peas!.trigger('click')
    expect(isCurrent(home, 'Page')).toBe(true)
    expect(home.get('h1.note-page__title').text()).toBe('Peas')
    expect(home.emitted('focus')).toEqual([['Beds/Peas.md']])
    await home.get('.note-page__link').trigger('click')
    expect(home.get('h1.note-page__title').text()).toBe('Beans')
    await home.get('button[aria-label="Back"]').trigger('click')
    expect(isCurrent(home, 'Views')).toBe(true)
  })

  it('opens a note another part of the app asks for', async () => {
    const home = mountHome()
    await home.setProps({ requested: { path: 'Beds/Beans.md' } })
    expect(home.get('h1.note-page__title').text()).toBe('Beans')
  })

  it('answers a message sent from the views above the bar, and the answer opens its chat', async () => {
    const home = mountHome({ message: 'Add peas' })
    await home.get('.message-field__agent').trigger('click')
    await home.get('.message-field__agent').trigger('click')
    await flushPromises()
    expect(home.get('[role="status"]').text()).toContain('Added peas')
    await home.get('[role="status"] button').trigger('click')
    expect(isCurrent(home, 'Page')).toBe(true)
    expect(home.get('.chat-page__title').text()).toBe('Add peas')
  })

  it('keeps the message field open on a chat page', async () => {
    const home = mountHome()
    await home.get('button[aria-label="Chats"]').trigger('click')
    await home.get('.chats-view__row').trigger('click')
    expect(home.get('.message-field__box').attributes('inert')).toBeUndefined()
  })
})
