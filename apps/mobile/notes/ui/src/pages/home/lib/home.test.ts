import { describe, expect, it } from 'vitest'
import type { VaultFile } from '@/entities/file'
import { findItems, findPageChat, findRecent, getAgentScreen, getItemMeta } from './home'

const ITEMS: readonly VaultFile[] = [
  {
    path: 'Plans/Seeds 2027.md',
    title: 'Seeds 2027',
    folder: 'Plans',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Beds/Compost.md',
    title: 'Compost',
    folder: 'Beds',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Plans/seed-catalog.pdf',
    title: 'seed-catalog.pdf',
    folder: 'Plans',
    kind: 'document',
    isNote: false,
    isAbsent: true,
  },
  { path: 'LICENSE', title: 'LICENSE', folder: '', kind: 'other', isNote: false, isAbsent: false },
]

const MARKS = { absent: 'not downloaded', downloading: 'downloading' }

describe('the files of a vault', () => {
  it('are listed by title and found by any part of it', () => {
    expect(findItems(ITEMS, '', new Map()).map((item) => item.title)).toEqual([
      'Compost',
      'LICENSE',
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
    expect(findItems(ITEMS, ' SEED ', new Map()).map((item) => item.title)).toEqual([
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
  })

  it('boosts an exact title above ranked text hits and leaves other title matches available', () => {
    const hits = new Map([
      ['LICENSE', 'Seed catalog license'],
      ['Plans/Seeds 2027.md', 'Planted in March'],
      ['Gone.md', 'Deleted'],
      ['Beds/Compost.md', 'Seed tray compost'],
    ])
    expect(findItems(ITEMS, 'seed', hits).map((item) => item.path)).toEqual([
      'LICENSE',
      'Plans/Seeds 2027.md',
      'Beds/Compost.md',
      'Plans/seed-catalog.pdf',
    ])
    expect(findItems(ITEMS, 'compost', hits).at(0)?.path).toBe('Beds/Compost.md')
  })

  it('found by their text are not listed when nothing was typed', () => {
    expect(
      findItems(ITEMS, ' ', new Map([['LICENSE', 'License text']])).map((item) => item.path),
    ).toEqual(['Beds/Compost.md', 'LICENSE', 'Plans/seed-catalog.pdf', 'Plans/Seeds 2027.md'])
  })

  it('carry their folder, their kind and whether they are on the phone', () => {
    expect(getItemMeta(ITEMS[0]!, MARKS, false)).toBe('Plans')
    expect(getItemMeta(ITEMS[2]!, MARKS, false)).toBe('Plans · PDF · not downloaded')
    expect(getItemMeta(ITEMS[2]!, MARKS, true)).toBe('Plans · PDF · downloading')
    expect(getItemMeta(ITEMS[3]!, MARKS, false)).toBe('')
  })

  it('are recent in the order opened, without those the vault no longer has', () => {
    expect(
      findRecent(ITEMS, ['Beds/Compost.md', 'Gone.md', 'LICENSE']).map((item) => item.path),
    ).toEqual(['Beds/Compost.md', 'LICENSE'])
  })
})

describe('the page over the views', () => {
  const CHATS = [
    { id: 'march', title: 'March', when: 'Now', turns: [] },
    { id: 'april', title: 'April', when: 'Now', turns: [] },
  ]

  it('shows the chat it names', () => {
    expect(findPageChat(CHATS, { kind: 'chat', id: 'april' })?.title).toBe('April')
  })

  it('shows no chat when it is a note or nothing is open', () => {
    expect(findPageChat(CHATS, { kind: 'note', path: 'march' })).toBeUndefined()
    expect(findPageChat(CHATS, null)).toBeUndefined()
  })
})

describe('the screen a message tells the agent', () => {
  const ORIGIN = { kind: 'note', notePath: 'Seeds.md', isPrevious: true } as const

  it.each([
    ['the note in the center of Plex', 'plex', null, { kind: 'plex', notePath: 'Home.md' }],
    ['nothing over the list of notes', 'notes', null, undefined],
    ['nothing over the list of chats', 'chats', null, undefined],
    [
      'the note open',
      'plex',
      { kind: 'note', path: 'Seeds.md' },
      { kind: 'note', notePath: 'Seeds.md' },
    ],
    [
      'the recording open',
      'notes',
      { kind: 'recording', path: 'Weekly.m4a', title: 'Weekly' },
      { kind: 'recording', filePath: 'Weekly.m4a' },
    ],
    [
      'the screen the open chat was opened from',
      'plex',
      { kind: 'chat', id: 'march', origin: ORIGIN },
      ORIGIN,
    ],
    ['nothing in a chat opened from the list', 'plex', { kind: 'chat', id: 'march' }, undefined],
    ['nothing over the settings', 'plex', { kind: 'sync', page: 'root' }, undefined],
  ] as const)('is %s', (_name, view, page, screen) => {
    expect(getAgentScreen(view, page, 'Home.md')).toStrictEqual(screen)
  })

  it('is nothing while Plex has no note', () => {
    expect(getAgentScreen('plex', null, '')).toBeUndefined()
  })
})
