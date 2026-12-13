/**
 * Vault rows on the welcome screen.
 *
 * The key letter is the only keyboard path to open a vault, so the letter shown
 * on a row is the key the window handles, and the list is tested both inside
 * and beyond the alphabet.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { KeyCap } from '@numen/ui'
import WelcomePage from './WelcomePage.vue'
import { VAULT_LETTERS } from '../lib/vaultLetters'
import type { CloudVaultRow, FooterEntry, VaultRow, WelcomeAction } from '../model/welcome'

enableAutoUnmount(afterEach)

const vault = (id: string): VaultRow => ({ id, name: id, path: `/vaults/${id}` })

/** An action offered below the list, with its keyboard shortcut. */
const footer: FooterEntry = {
  text: 'New vault',
  detail: 'Choose a folder',
  keys: { icons: ['control', 'shift'], letter: 'N' },
}

const draw = (vaults: readonly VaultRow[]) =>
  mount(WelcomePage, { props: { name: 'numen', vaults, heading: 'Vaults' } })

const caps = (screen: ReturnType<typeof draw>): readonly string[] =>
  screen.findAllComponents(KeyCap).map((cap) => cap.props('keys').letter)

describe('a vault on the list', () => {
  it('carries the letter it is opened by, from the top down', () => {
    expect(caps(draw([vault('physics'), vault('heat')]))).toStrictEqual(['A', 'B'])
  })

  it('carries no letter at all past the alphabet', () => {
    const many = [...VAULT_LETTERS].map((letter) => vault(letter))

    const screen = draw([...many, vault('last')])

    expect(caps(screen)).toHaveLength(VAULT_LETTERS.length)
    expect(screen.findAll('.welcome-page__row--vault')).toHaveLength(VAULT_LETTERS.length + 1)
  })

  it('carries what the window says at the end of its row, and its letter after it', () => {
    const screen = mount(WelcomePage, {
      props: { name: 'numen', vaults: [vault('physics')], heading: 'Vaults' },
      slots: { vault: '<span class="due">2</span>' },
    })

    expect(screen.find('.welcome-page__row--vault').text()).toContain('2')
    expect(caps(screen)).toStrictEqual(['A'])
  })

  it('is still opened by the hand, by the identity it was given', async () => {
    const screen = draw([vault('physics'), vault('heat')])

    await screen.findAll('.welcome-page__row--vault')[1]!.trigger('click')

    expect(screen.emitted('open')).toStrictEqual([['heat']])
  })
})

describe('a vault the window has not answered for yet', () => {
  const createWorkingVault = (id: string): VaultRow => ({ ...vault(id), isWorking: true })

  it('relies on the list under its own name', () => {
    const screen = draw([createWorkingVault('physics')])

    expect(screen.find('.welcome-page__row--vault').text()).toContain('physics')
  })

  it('is not opened by a hand', async () => {
    const screen = draw([createWorkingVault('physics'), vault('heat')])

    await screen.findAll('.welcome-page__row--vault')[0]!.trigger('click')

    expect(screen.emitted('open')).toBeUndefined()
  })

  // The letter is the whole of how a row is opened from the keyboard, so a row
  // that opens nothing carries none. The rows below it keep theirs.
  it('carries no letter, and moves no letter off the rows alongside it', () => {
    expect(caps(draw([createWorkingVault('physics'), vault('heat')]))).toStrictEqual(['B'])
  })

  it('is opened once the window has answered for it', async () => {
    const screen = draw([vault('physics')])

    await screen.findAll('.welcome-page__row--vault')[0]!.trigger('click')

    expect(screen.emitted('open')).toStrictEqual([['physics']])
  })
})

describe('the room the list will fill', () => {
  const drawEmpty = (vaults: readonly VaultRow[]) =>
    mount(WelcomePage, {
      props: { name: 'numen', vaults, heading: 'Vaults' },
      slots: { waiting: '<p class="counting">Counting</p>' },
    })

  it('holds what the window says while it has no rows to give', () => {
    const screen = drawEmpty([])

    expect(screen.find('.welcome-page__waiting').text()).toBe('Counting')
    expect(screen.find('.welcome-page__list').exists()).toBe(false)
  })

  it('holds the rows once the window has them', () => {
    const screen = drawEmpty([vault('physics')])

    expect(screen.find('.welcome-page__waiting').exists()).toBe(false)
    expect(screen.findAll('.welcome-page__row--vault')).toHaveLength(1)
  })

  it('remains empty where the window says nothing about it', () => {
    expect(draw([]).find('.welcome-page__waiting').exists()).toBe(false)
  })
})

describe('what the screen offers below the list', () => {
  const drawWith = (one: FooterEntry) =>
    mount(WelcomePage, {
      props: { name: 'numen', vaults: [vault('physics')], heading: 'Vaults', footer: one },
    })

  it('carries the keystroke that reaches it, after the letters on the list', () => {
    expect(caps(drawWith(footer))).toStrictEqual(['A', 'N'])
  })

  it('carries none where the window binds none', () => {
    expect(caps(drawWith({ text: footer.text }))).toStrictEqual(['A'])
  })
})

/**
 * The narrow layout uses the column's own width, so the stylesheet hides what
 * does not fit. These tests check that everything hidden is marked as hidden,
 * and that its content remains reachable elsewhere.
 */
describe('the screen drawn narrow', () => {
  const drawWith = (one: FooterEntry) =>
    mount(WelcomePage, {
      props: {
        name: 'numen',
        vaults: [vault('physics')],
        heading: 'Vaults',
        footer: one,
        ways: [{ id: 'find', text: 'Search', keys: { icons: ['control'], letter: 'K' } }],
      },
    })

  it('marks every keystroke it gives up, on a way in, on a vault and on the footer', () => {
    const screen = drawWith(footer)
    expect(screen.findAllComponents(KeyCap)).toHaveLength(3)
    expect(screen.findAll('.welcome-page__keys')).toHaveLength(3)
  })

  it('leaves the row itself pressed by hand where its keystroke is given up', async () => {
    const screen = drawWith(footer)

    await screen.get('.welcome-page__row').trigger('click')

    expect(screen.emitted('run')).toStrictEqual([['find']])
  })
})

describe('a row of the list is one line', () => {
  const drawWith = (vaults: readonly VaultRow[]) =>
    mount(WelcomePage, {
      props: { name: 'numen', vaults, heading: 'Vaults', footer },
      attachTo: document.body,
    })

  const getTip = () => document.body.querySelector('[role="tooltip"]')?.textContent?.trim()

  it('shows the name and not the path', () => {
    const row = drawWith([vault('physics')]).get('.welcome-page__row--vault')

    expect(row.get('.welcome-page__what').text()).toBe('physics')
    expect(row.attributes('title')).toBeUndefined()
    expect(row.findAll('.welcome-page__what')).toHaveLength(1)
  })

  it('shows the path as a tooltip while it is pointed at', async () => {
    const row = drawWith([vault('physics')]).get('.welcome-page__row--vault')
    expect(getTip()).toBeUndefined()

    await row.trigger('mouseenter')
    expect(getTip()).toBe('/vaults/physics')

    await row.trigger('mouseleave')
    expect(getTip()).toBeUndefined()
  })

  it('keeps the path in the name the row is read out by', () => {
    const row = drawWith([vault('physics')]).get('.welcome-page__row--vault')

    expect(row.text()).toContain('physics')
    expect(row.text()).toContain('/vaults/physics')
  })

  it('draws the row below the list the same way, with its hint as the tooltip', async () => {
    const row = drawWith([vault('physics')])
      .findAll('.welcome-page__row')
      .at(-1)!

    expect(row.get('.welcome-page__what').text()).toBe('New vault')
    await row.trigger('mouseenter')
    expect(getTip()).toBe('Choose a folder')
  })

  it('shows the folder of the vaults that share a name, and of no others', () => {
    const screen = drawWith([
      { id: 'a', name: 'notes', path: '/home/rowan/Vaults/notes' },
      { id: 'b', name: 'physics', path: '/home/rowan/Vaults/physics' },
      { id: 'c', name: 'notes', path: '/home/rowan/Documents/notes' },
    ])
    const folders = screen.findAll('.welcome-page__row--vault').map((row) => {
      return row.find('.welcome-page__folder').exists()
        ? row.get('.welcome-page__folder').text()
        : null
    })

    expect(folders).toStrictEqual(['Vaults', null, 'Documents'])
  })

  it('shows what the window says of the open vault before its letter', () => {
    const screen = drawWith([{ ...vault('physics'), detail: 'Current' }])
    const row = screen.get('.welcome-page__row--vault')

    expect(row.get('.welcome-page__state').text()).toBe('Current')
    expect(caps(screen)).toStrictEqual(['A', 'N'])
  })
})

describe('a vault named after an emoji', () => {
  const drawNamed = (name: string) =>
    mount(WelcomePage, {
      props: {
        name: 'numen',
        vaults: [{ id: 'one', name, path: '/vaults/one' }],
        heading: 'Vaults',
      },
    })

  it('draws the emoji as its icon and the rest of the name as its label', () => {
    const row = drawNamed('📦 Hare Krishna 2').get('.welcome-page__row--vault')

    expect(row.get('.welcome-page__emoji').text()).toBe('📦')
    expect(row.get('.welcome-page__what').text()).toBe('Hare Krishna 2')
    expect(row.find('svg').exists()).toBe(false)
  })

  it('keeps the folder icon where the name has no emoji at the start', () => {
    const row = drawNamed('Hare 📦').get('.welcome-page__row--vault')

    expect(row.find('.welcome-page__emoji').exists()).toBe(false)
    expect(row.find('svg').exists()).toBe(true)
    expect(row.get('.welcome-page__what').text()).toBe('Hare 📦')
  })

  it('shows the emoji as the label too where it is the whole name', () => {
    const row = drawNamed('📦').get('.welcome-page__row--vault')

    expect(row.get('.welcome-page__emoji').text()).toBe('📦')
    expect(row.get('.welcome-page__what').text()).toBe('📦')
  })

  it('is read out by its whole name', () => {
    const row = drawNamed('📦 Hare Krishna 2').get('.welcome-page__row--vault')

    expect(row.text()).toContain('📦')
    expect(row.text()).toContain('Hare Krishna 2')
  })

  it('is opened by the identity it was given', async () => {
    const screen = drawNamed('📦 Hare Krishna 2')

    await screen.get('.welcome-page__row--vault').trigger('click')

    expect(screen.emitted('open')).toStrictEqual([['one']])
  })
})

/**
 * Below the height of the single column, the actions and the vaults are shown
 * side by side and the emblem shrinks in steps, both done by the stylesheet.
 * These tests check that they are two separate regions, each of which can be a
 * column; that what the short layout hides is marked as hidden; and that every
 * row of both is rendered and activatable at every height.
 */
describe('the screen drawn short', () => {
  const WAYS: readonly WelcomeAction[] = [
    { id: 'find', text: 'Search the vault', keys: { icons: ['control'], letter: 'K' } },
    { id: 'commands', text: 'Show commands' },
    { id: 'note', text: 'New note' },
    { id: 'plex', text: 'Open plex' },
    { id: 'agent', text: 'New agent' },
    { id: 'settings', text: 'Settings' },
  ]

  const drawBoth = () =>
    mount(WelcomePage, {
      props: {
        name: 'numen',
        vaults: [vault('physics'), vault('heat'), vault('optics')],
        heading: 'Vaults',
        ways: WAYS,
        footer,
      },
    })

  it('holds the ways in and the vaults in regions of their own', () => {
    const screen = drawBoth()

    expect(screen.get('.welcome-page__lead').findAll('.welcome-page__row')).toHaveLength(
      WAYS.length,
    )
    expect(screen.get('.welcome-page__vaults').findAll('.welcome-page__row--vault')).toHaveLength(3)
  })

  it('keeps the glyph and the name with the ways in', () => {
    const lead = drawBoth().get('.welcome-page__lead')

    expect(lead.find('.welcome-page__glyph').exists()).toBe(true)
    expect(lead.find('.welcome-page__name').exists()).toBe(true)
  })

  it('drops no row from either region', () => {
    const screen = drawBoth()
    const rows = screen.findAll('.welcome-page__row').map((row) => row.text())

    expect(rows).toHaveLength(WAYS.length + 4)
    expect(rows[0]).toContain('Search the vault')
    expect(rows.at(-1)).toContain('New vault')
  })

  it('presses a row of each region', async () => {
    const screen = drawBoth()

    await screen.get('.welcome-page__lead').findAll('.welcome-page__row')[5]!.trigger('click')
    await screen
      .get('.welcome-page__vaults')
      .findAll('.welcome-page__row--vault')[2]!
      .trigger('click')

    expect(screen.emitted('run')).toStrictEqual([['settings']])
    expect(screen.emitted('open')).toStrictEqual([['optics']])
  })
})

describe('a vault of the cloud that is not on this device', () => {
  const cloud: readonly CloudVaultRow[] = [{ id: 'cloud:a1', name: 'Herbarium', detail: '1.9 GB' }]

  const drawWithCloud = (rows: readonly CloudVaultRow[]) =>
    mount(WelcomePage, {
      props: {
        name: 'numen',
        vaults: [vault('physics')],
        heading: 'Vaults',
        cloud: rows,
        cloudHeading: 'Cloud',
      },
    })

  it('stands under the heading of the cloud, with its size, and carries no letter', () => {
    const screen = drawWithCloud(cloud)

    expect(screen.findAll('h2').map((one) => one.text())).toStrictEqual(['Vaults', 'Cloud'])
    expect(screen.find('.welcome-page__row--cloud').text()).toContain('Herbarium')
    expect(screen.find('.welcome-page__row--cloud').text()).toContain('1.9 GB')
    expect(caps(screen)).toStrictEqual(['A'])
  })

  it('is chosen by the hand, by the identity it was given', async () => {
    const screen = drawWithCloud(cloud)

    await screen.find('.welcome-page__row--cloud').trigger('click')

    expect(screen.emitted('open')).toStrictEqual([['cloud:a1']])
  })

  it('leaves no heading of the cloud while the cloud holds none', () => {
    expect(
      drawWithCloud([])
        .findAll('h2')
        .map((one) => one.text()),
    ).toStrictEqual(['Vaults'])
  })
})
